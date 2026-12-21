package pgstore

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

const schemaCacheTTL = 5 * time.Minute

type cachedSchema struct {
	snap      nl2sql.SchemaSnapshot
	expiresAt time.Time
}

type inflightSchema struct {
	done chan struct{}
	snap nl2sql.SchemaSnapshot
	err  error
}

type schemaSingleflightCache struct {
	mu       sync.Mutex
	items    map[string]cachedSchema
	inflight map[string]*inflightSchema
}

var globalSchemaCache = &schemaSingleflightCache{
	items:    map[string]cachedSchema{},
	inflight: map[string]*inflightSchema{},
}

func (c *schemaSingleflightCache) reset() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.items = map[string]cachedSchema{}
	c.inflight = map[string]*inflightSchema{}
}

func (c *schemaSingleflightCache) getOrLoad(key string, now time.Time, fn func() (nl2sql.SchemaSnapshot, error)) (nl2sql.SchemaSnapshot, error) {
	c.mu.Lock()
	if hit, ok := c.items[key]; ok && now.Before(hit.expiresAt) {
		c.mu.Unlock()
		return hit.snap, nil
	}
	if call, ok := c.inflight[key]; ok {
		c.mu.Unlock()
		<-call.done
		return call.snap, call.err
	}
	call := &inflightSchema{done: make(chan struct{})}
	c.inflight[key] = call
	c.mu.Unlock()

	snap, err := fn()

	c.mu.Lock()
	call.snap, call.err = snap, err
	if err == nil {
		if len(c.items) >= maxSchemaCacheEntries {
			nowEvict := time.Now()
			for k, v := range c.items {
				if nowEvict.After(v.expiresAt) {
					delete(c.items, k)
				}
			}
			if len(c.items) >= maxSchemaCacheEntries {
				for k := range c.items {
					delete(c.items, k)
					break
				}
			}
		}
		c.items[key] = cachedSchema{snap: snap, expiresAt: time.Now().Add(schemaCacheTTL)}
	}
	delete(c.inflight, key)
	close(call.done)
	c.mu.Unlock()

	return snap, err
}

var validDSNEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func isForbiddenPlatformEnv(name string) bool {
	up := strings.ToUpper(strings.TrimSpace(name))
	if up == "EAIS_PG_DSN" || up == "EAIS_PG_ADMIN_DSN" || up == "EAIS_SSO_SIGNING_KEY" || up == "EAIS_MASTER_KEY" || up == "EAIS_KEYVAULT_KEYS" {
		return true
	}
	return strings.HasPrefix(up, "EAIS_BYOK_KEK") || strings.HasPrefix(up, "DATABASE_URL")
}

func connectSafeReadOnly(ctx context.Context, envName string) (*pgx.Conn, error) {
	return connectSafeFromEnv(ctx, envName, true)
}

func connectSafeFromEnv(ctx context.Context, envName string, readOnly bool) (*pgx.Conn, error) {
	name := strings.TrimSpace(envName)
	if !validDSNEnvName.MatchString(name) {
		return nil, contracts.Errorf(contracts.FaultInput, "dsn_env phải là tên biến môi trường hợp lệ (chỉ gồm chữ, số, dấu gạch dưới)")
	}
	if isForbiddenPlatformEnv(name) {
		return nil, contracts.Errorf(contracts.FaultPolicy, "dsn_env không được phép trỏ vào biến nội bộ của nền tảng")
	}
	dsn := strings.TrimSpace(os.Getenv(name))
	if dsn == "" {
		return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("biến môi trường %s trống hoặc chưa được cấu hình", name))
	}
	return connectSafeDSN(ctx, dsn, "biến "+name, readOnly)
}

func connectSafeDSN(ctx context.Context, dsn, label string, readOnly bool) (*pgx.Conn, error) {
	cfg, err := pgx.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return nil, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("%s: chuỗi kết nối không đọc được (chi tiết bị che)", label))
	}
	if err := checkDSNHostPolicy(ctx, cfg.Host, label); err != nil {
		return nil, err
	}
	if readOnly {
		cfg.DefaultQueryExecMode = pgx.QueryExecModeDescribeExec
	}
	cfg.RuntimeParams["statement_timeout"] = "10000"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), fmt.Errorf("không kết nối được database (%s): %s", label, pgCode(err)))
	}
	var super, bypass bool
	if err := conn.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_catalog.pg_roles WHERE rolname = current_user").Scan(&super, &bypass); err != nil {
		_ = conn.Close(ctx)
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if super || bypass {
		_ = conn.Close(ctx)
		return nil, contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("%s: vai superuser / BYPASSRLS bị từ chối", label))
	}
	return conn, nil
}

func TestReadOnlyDSN(ctx context.Context, dsn string) (string, string, error) {
	cfg, err := pgx.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return "", "", contracts.Errorf(contracts.FaultInput, "chuỗi kết nối PostgreSQL không hợp lệ")
	}
	conn, err := connectSafeDSN(ctx, dsn, "vault_dsn", true)
	if err != nil {
		return "", "", err
	}
	defer conn.Close(ctx)
	return fmt.Sprintf("%s:%d/%s", cfg.Host, cfg.Port, cfg.Database), cfg.User, nil
}

func IntrospectSchemaFromDSN(ctx context.Context, dsn string, allowedTables []string) (nl2sql.SchemaSnapshot, error) {
	lowerTables := normalizeAllowedTables(allowedTables)
	if len(lowerTables) == 0 {
		return nl2sql.SchemaSnapshot{}, sqlguard.ErrEmptyAllowedTable
	}
	conn, err := connectSafeDSN(ctx, dsn, "vault_dsn", true)
	if err != nil {
		return nl2sql.SchemaSnapshot{}, err
	}
	defer conn.Close(ctx)
	return introspectSchemaWithConn(ctx, conn, lowerTables)
}

func normalizeAllowedTables(allowedTables []string) []string {
	lowerTables := make([]string, 0, len(allowedTables))
	seen := make(map[string]struct{}, len(allowedTables))
	for _, t := range allowedTables {
		if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
			if _, ok := seen[k]; !ok {
				seen[k] = struct{}{}
				lowerTables = append(lowerTables, k)
			}
		}
	}
	return lowerTables
}

func IntrospectSchemaFromEnv(ctx context.Context, envName string, allowedTables []string) (nl2sql.SchemaSnapshot, error) {
	lowerTables := normalizeAllowedTables(allowedTables)
	if len(lowerTables) == 0 {
		return nl2sql.SchemaSnapshot{}, sqlguard.ErrEmptyAllowedTable
	}
	sorted := slices.Clone(lowerTables)
	slices.Sort(sorted)
	cacheKey := strings.TrimSpace(envName) + "|" + strings.Join(sorted, ",")
	return globalSchemaCache.getOrLoad(cacheKey, time.Now(), func() (nl2sql.SchemaSnapshot, error) {
		loadCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 15*time.Second)
		defer cancel()
		conn, err := connectSafeReadOnly(loadCtx, envName)
		if err != nil {
			return nl2sql.SchemaSnapshot{}, err
		}
		defer conn.Close(loadCtx)
		return introspectSchemaWithConn(loadCtx, conn, lowerTables)
	})
}

func introspectSchemaWithConn(ctx context.Context, conn *pgx.Conn, lowerTables []string) (nl2sql.SchemaSnapshot, error) {

	var snap nl2sql.SchemaSnapshot
	err := pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		const colSQL = `
			SELECT table_name, column_name, data_type
			FROM information_schema.columns
			WHERE table_schema = current_schema()
			  AND lower(table_name) = ANY($1)
			ORDER BY table_name, ordinal_position`
		rows, err := tx.Query(ctx, colSQL, lowerTables)
		if err != nil {
			return err
		}
		defer rows.Close()

		byTable := make(map[string]*nl2sql.TableSchema)
		var order []string
		for rows.Next() {
			var tbl, col, dtype string
			if err := rows.Scan(&tbl, &col, &dtype); err != nil {
				return err
			}
			if sqlguard.IsSensitiveColumn(col) {
				continue
			}
			ts, ok := byTable[tbl]
			if !ok {
				ts = &nl2sql.TableSchema{Name: tbl}
				byTable[tbl] = ts
				order = append(order, tbl)
			}
			ts.Columns = append(ts.Columns, nl2sql.ColumnSchema{Name: col, DataType: dtype})
		}
		if err := rows.Err(); err != nil {
			return err
		}
		for _, name := range order {
			snap.Tables = append(snap.Tables, *byTable[name])
		}

		const fkSQL = `
			SELECT kcu.table_name, kcu.column_name, ccu.table_name, ccu.column_name
			FROM information_schema.table_constraints tc
			JOIN information_schema.key_column_usage kcu
			  ON tc.constraint_name = kcu.constraint_name AND tc.table_schema = kcu.table_schema
			JOIN information_schema.constraint_column_usage ccu
			  ON tc.constraint_name = ccu.constraint_name AND tc.table_schema = ccu.table_schema
			WHERE tc.constraint_type = 'FOREIGN KEY'
			  AND tc.table_schema = current_schema()
			  AND lower(kcu.table_name) = ANY($1)
			  AND lower(ccu.table_name) = ANY($1)
			ORDER BY kcu.table_name, kcu.column_name`
		fkRows, err := tx.Query(ctx, fkSQL, lowerTables)
		if err != nil {
			return err
		}
		defer fkRows.Close()
		for fkRows.Next() {
			var ft, fc, tt, tc string
			if err := fkRows.Scan(&ft, &fc, &tt, &tc); err != nil {
				return err
			}
			if sqlguard.IsSensitiveColumn(fc) || sqlguard.IsSensitiveColumn(tc) {
				continue
			}
			snap.Relationships = append(snap.Relationships, nl2sql.JoinRelation{
				FromTable:  ft,
				FromColumn: fc,
				ToTable:    tt,
				ToColumn:   tc,
				Kind:       "FOREIGN_KEY",
			})
		}
		return fkRows.Err()
	})
	if err != nil {
		return nl2sql.SchemaSnapshot{}, contracts.Label(contracts.Infra("postgres"), err)
	}
	return snap, nil
}
