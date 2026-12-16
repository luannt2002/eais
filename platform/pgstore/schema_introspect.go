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
	"github.com/luannt2002/eais/execution/sqlguard"
)

const schemaCacheTTL = 5 * time.Minute

type cachedSchema struct {
	snap      sqlguard.SchemaSnapshot
	expiresAt time.Time
}

type inflightSchema struct {
	done chan struct{}
	snap sqlguard.SchemaSnapshot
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

func (c *schemaSingleflightCache) getOrLoad(key string, now time.Time, fn func() (sqlguard.SchemaSnapshot, error)) (sqlguard.SchemaSnapshot, error) {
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
		c.items[key] = cachedSchema{snap: snap, expiresAt: time.Now().Add(schemaCacheTTL)}
	}
	delete(c.inflight, key)
	close(call.done)
	c.mu.Unlock()

	return snap, err
}

var validDSNEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func connectSafeReadOnly(ctx context.Context, envName string) (*pgx.Conn, error) {
	return connectSafeFromEnv(ctx, envName, true)
}

func connectSafeFromEnv(ctx context.Context, envName string, readOnly bool) (*pgx.Conn, error) {
	name := strings.TrimSpace(envName)
	if !validDSNEnvName.MatchString(name) {
		return nil, contracts.Errorf(contracts.FaultInput, "dsn_env phải là tên biến môi trường hợp lệ (chỉ gồm chữ, số, dấu gạch dưới)")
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
	if super || (readOnly && bypass) {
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

func IntrospectSchemaFromDSN(ctx context.Context, dsn string, allowedTables []string) (sqlguard.SchemaSnapshot, error) {
	lowerTables := normalizeAllowedTables(allowedTables)
	if len(lowerTables) == 0 {
		return sqlguard.SchemaSnapshot{}, sqlguard.ErrEmptyAllowedTable
	}
	conn, err := connectSafeDSN(ctx, dsn, "vault_dsn", true)
	if err != nil {
		return sqlguard.SchemaSnapshot{}, err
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

func IntrospectSchemaFromEnv(ctx context.Context, envName string, allowedTables []string) (sqlguard.SchemaSnapshot, error) {
	lowerTables := normalizeAllowedTables(allowedTables)
	if len(lowerTables) == 0 {
		return sqlguard.SchemaSnapshot{}, sqlguard.ErrEmptyAllowedTable
	}
	sorted := slices.Clone(lowerTables)
	slices.Sort(sorted)
	cacheKey := strings.TrimSpace(envName) + "|" + strings.Join(sorted, ",")
	return globalSchemaCache.getOrLoad(cacheKey, time.Now(), func() (sqlguard.SchemaSnapshot, error) {
		conn, err := connectSafeReadOnly(ctx, envName)
		if err != nil {
			return sqlguard.SchemaSnapshot{}, err
		}
		defer conn.Close(ctx)
		return introspectSchemaWithConn(ctx, conn, lowerTables)
	})
}

func introspectSchemaWithConn(ctx context.Context, conn *pgx.Conn, lowerTables []string) (sqlguard.SchemaSnapshot, error) {

	var snap sqlguard.SchemaSnapshot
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

		byTable := make(map[string]*sqlguard.TableSchema)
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
				ts = &sqlguard.TableSchema{Name: tbl}
				byTable[tbl] = ts
				order = append(order, tbl)
			}
			ts.Columns = append(ts.Columns, sqlguard.ColumnSchema{Name: col, DataType: dtype})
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
			snap.Relationships = append(snap.Relationships, sqlguard.JoinRelation{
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
		return sqlguard.SchemaSnapshot{}, contracts.Label(contracts.Infra("postgres"), err)
	}
	return snap, nil
}

type ReadOnlySQLRunner struct {
	DSNEnv    string
	DirectDSN string
}

func (r ReadOnlySQLRunner) connect(ctx context.Context) (*pgx.Conn, error) {
	if strings.TrimSpace(r.DirectDSN) != "" {
		return connectSafeDSN(ctx, r.DirectDSN, "vault_dsn", true)
	}
	return connectSafeReadOnly(ctx, r.DSNEnv)
}

func (r ReadOnlySQLRunner) ExplainReadOnly(ctx context.Context, sql string) error {
	conn, err := r.connect(ctx)
	if err != nil {
		return err
	}
	defer conn.Close(ctx)
	return pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, "EXPLAIN (FORMAT JSON) "+sql)
		return err
	})
}

func (r ReadOnlySQLRunner) QueryReadOnly(ctx context.Context, sql string) ([]string, []map[string]any, error) {
	return r.QueryReadOnlyArgs(ctx, sql)
}

func (r ReadOnlySQLRunner) QueryReadOnlyArgs(ctx context.Context, sql string, args ...any) ([]string, []map[string]any, error) {
	conn, err := r.connect(ctx)
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close(ctx)

	var cols []string
	var outRows []map[string]any
	err = pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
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
