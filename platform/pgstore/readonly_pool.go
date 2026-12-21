package pgstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/netip"
	"os"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/safenet"
)

const (
	defaultMaxExplainTotalCost = 100000.0
	defaultMaxExplainPlanRows  = 500000.0
	maxReadOnlyPools           = 32
	maxSchemaCacheEntries      = 256
	maxReturnedReadOnlyRows    = 10000
)

type explainEnvelope struct {
	Plan explainPlanNode `json:"Plan"`
}

type explainPlanNode struct {
	NodeType  string            `json:"Node Type"`
	TotalCost float64           `json:"Total Cost"`
	PlanRows  float64           `json:"Plan Rows"`
	Plans     []explainPlanNode `json:"Plans"`
}

func ValidateExplainPlanJSON(raw []byte, maxCost, maxRows float64) error {
	if maxCost <= 0 {
		maxCost = defaultMaxExplainTotalCost
	}
	if maxRows <= 0 {
		maxRows = defaultMaxExplainPlanRows
	}
	var plans []explainEnvelope
	if err := json.Unmarshal(raw, &plans); err != nil || len(plans) == 0 {
		return contracts.Errorf(contracts.FaultPolicy, "EXPLAIN plan không đọc được JSON")
	}
	root := plans[0].Plan
	if root.TotalCost > maxCost {
		return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("query bị chặn bởi EXPLAIN cost guard (cost=%.1f > %.1f)", root.TotalCost, maxCost))
	}
	if root.PlanRows > maxRows {
		return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("query bị chặn bởi EXPLAIN row guard (plan_rows=%.0f > %.0f)", root.PlanRows, maxRows))
	}
	return nil
}

type readOnlyPoolCache struct {
	mu    sync.Mutex
	pools map[string]*pgxpool.Pool
}

var globalReadOnlyPools = &readOnlyPoolCache{pools: map[string]*pgxpool.Pool{}}

func dsnCacheKey(dsn string) string {
	sum := sha256.Sum256([]byte(strings.TrimSpace(dsn)))
	return hex.EncodeToString(sum[:])
}

func checkDSNHostPolicy(ctx context.Context, host, label string) error {
	if !strings.EqualFold(strings.TrimSpace(os.Getenv("EAIS_BLOCK_PRIVATE_DB_DSN")), "true") {
		return nil
	}
	h := strings.TrimSpace(host)
	if h == "" || strings.EqualFold(h, "localhost") {
		return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: host DB nội bộ bị chặn bởi EAIS_BLOCK_PRIVATE_DB_DSN", label))
	}
	if addr, err := netip.ParseAddr(h); err == nil {
		if safenet.IsPrivateAddr(addr.Unmap()) {
			return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: địa chỉ DB nội bộ bị chặn bởi EAIS_BLOCK_PRIVATE_DB_DSN", label))
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", h)
	if err != nil {
		return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: không phân giải được host DB", label))
	}
	for _, ip := range ips {
		if safenet.IsPrivateAddr(ip.Unmap()) {
			return contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: host DB phân giải ra IP nội bộ bị chặn", label))
		}
	}
	return nil
}

func acquireReadOnlyPool(ctx context.Context, dsn, label string) (*pgxpool.Pool, error) {
	key := dsnCacheKey(dsn)
	globalReadOnlyPools.mu.Lock()
	if p, ok := globalReadOnlyPools.pools[key]; ok {
		globalReadOnlyPools.mu.Unlock()
		return p, nil
	}
	globalReadOnlyPools.mu.Unlock()

	cfg, err := pgxpool.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return nil, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("%s: chuỗi kết nối không đọc được (chi tiết bị che)", label))
	}
	if err := checkDSNHostPolicy(ctx, cfg.ConnConfig.Host, label); err != nil {
		return nil, err
	}
	cfg.MaxConns = 4
	cfg.MinConns = 0
	cfg.MaxConnIdleTime = 2 * time.Minute
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeDescribeExec
	cfg.ConnConfig.RuntimeParams["statement_timeout"] = "10000"

	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), fmt.Errorf("không tạo được pool database (%s): %s", label, pgCode(err)))
	}
	var super, bypass bool
	if err := pool.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_catalog.pg_roles WHERE rolname = current_user").Scan(&super, &bypass); err != nil {
		pool.Close()
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if super || bypass {
		pool.Close()
		return nil, contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: vai superuser / BYPASSRLS bị từ chối", label))
	}

	var evicted *pgxpool.Pool
	globalReadOnlyPools.mu.Lock()
	if existing, ok := globalReadOnlyPools.pools[key]; ok {
		globalReadOnlyPools.mu.Unlock()
		pool.Close()
		return existing, nil
	}
	if len(globalReadOnlyPools.pools) >= maxReadOnlyPools {
		for k, old := range globalReadOnlyPools.pools {
			evicted = old
			delete(globalReadOnlyPools.pools, k)
			break
		}
	}
	globalReadOnlyPools.pools[key] = pool
	globalReadOnlyPools.mu.Unlock()
	if evicted != nil {
		go evicted.Close()
	}
	return pool, nil
}

type ReadOnlySQLRunner struct {
	DSNEnv    string
	DirectDSN string
}

func (r ReadOnlySQLRunner) resolveDSN() (string, string, error) {
	if dsn := strings.TrimSpace(r.DirectDSN); dsn != "" {
		return dsn, "vault_dsn", nil
	}
	name := strings.TrimSpace(r.DSNEnv)
	if !validDSNEnvName.MatchString(name) {
		return "", "", contracts.Errorf(contracts.FaultInput, "dsn_env phải là tên biến môi trường hợp lệ (chỉ gồm chữ, số, dấu gạch dưới)")
	}
	if isForbiddenPlatformEnv(name) {
		return "", "", contracts.Errorf(contracts.FaultPolicy, "dsn_env không được phép trỏ vào biến nội bộ của nền tảng")
	}
	dsn := strings.TrimSpace(os.Getenv(name))
	if dsn == "" {
		return "", "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("biến môi trường %s trống hoặc chưa được cấu hình", name))
	}
	return dsn, "biến " + name, nil
}

func (r ReadOnlySQLRunner) ExplainReadOnly(ctx context.Context, sql string) error {
	dsn, label, err := r.resolveDSN()
	if err != nil {
		return err
	}
	pool, err := acquireReadOnlyPool(ctx, dsn, label)
	if err != nil {
		return err
	}
	return pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		var rawPlan []byte
		if err := tx.QueryRow(ctx, "EXPLAIN (FORMAT JSON) "+sql).Scan(&rawPlan); err != nil {
			return err
		}
		return ValidateExplainPlanJSON(rawPlan, 0, 0)
	})
}

func (r ReadOnlySQLRunner) QueryReadOnly(ctx context.Context, sql string) ([]string, []map[string]any, error) {
	return r.QueryReadOnlyArgs(ctx, sql)
}

func (r ReadOnlySQLRunner) QueryReadOnlyArgs(ctx context.Context, sql string, args ...any) ([]string, []map[string]any, error) {
	dsn, label, err := r.resolveDSN()
	if err != nil {
		return nil, nil, err
	}
	pool, err := acquireReadOnlyPool(ctx, dsn, label)
	if err != nil {
		return nil, nil, err
	}

	var cols []string
	var outRows []map[string]any
	err = pgx.BeginTxFunc(ctx, pool, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql, args...)
		if err != nil {
			return err
		}
		defer rows.Close()

		fields := rows.FieldDescriptions()
		cols = make([]string, len(fields))
		for i, f := range fields {
			cols[i] = f.Name
		}
		for rows.Next() {
			if len(outRows) >= maxReturnedReadOnlyRows {
				break
			}
			vals, err := rows.Values()
			if err != nil {
				return err
			}
			rec := make(map[string]any, len(cols))
			for i, col := range cols {
				if i < len(vals) {
					if b, ok := vals[i].([]byte); ok {
						rec[col] = string(b)
					} else {
						rec[col] = vals[i]
					}
				}
			}
			outRows = append(outRows, rec)
		}
		return rows.Err()
	})
	if err != nil {
		return nil, nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	return cols, outRows, nil
}
