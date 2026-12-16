package pgstore

import (
	"context"
	"fmt"
	"os"
	"regexp"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
)

var validDSNEnvName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

func connectSafeReadOnly(ctx context.Context, envName string) (*pgx.Conn, error) {
	name := strings.TrimSpace(envName)
	if !validDSNEnvName.MatchString(name) {
		return nil, contracts.Errorf(contracts.FaultInput, "dsn_env phải là tên biến môi trường hợp lệ (chỉ gồm chữ, số, dấu gạch dưới)")
	}
	dsn := strings.TrimSpace(os.Getenv(name))
	if dsn == "" {
		return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("biến môi trường %s trống hoặc chưa được cấu hình", name))
	}
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("biến %s: chuỗi kết nối không đọc được (chi tiết bị che)", name))
	}
	cfg.DefaultQueryExecMode = pgx.QueryExecModeDescribeExec
	cfg.RuntimeParams["statement_timeout"] = "10000"
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return nil, contracts.Label(contracts.Infra("postgres"), fmt.Errorf("không kết nối được database (%s): %s", name, pgCode(err)))
	}
	var super, bypass bool
	if err := conn.QueryRow(ctx, "SELECT rolsuper, rolbypassrls FROM pg_catalog.pg_roles WHERE rolname = current_user").Scan(&super, &bypass); err != nil {
		_ = conn.Close(ctx)
		return nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	if super || bypass {
		_ = conn.Close(ctx)
		return nil, contracts.Errorf(contracts.FaultPolicy, fmt.Sprintf("biến %s: vai superuser / BYPASSRLS bị từ chối — dùng vai chỉ có quyền SELECT", name))
	}
	return conn, nil
}

func IntrospectSchemaFromEnv(ctx context.Context, envName string, allowedTables []string) (sqlguard.SchemaSnapshot, error) {
	if len(allowedTables) == 0 {
		return sqlguard.SchemaSnapshot{}, sqlguard.ErrEmptyAllowedTable
	}
	lowerTables := make([]string, 0, len(allowedTables))
	allowedSet := make(map[string]struct{}, len(allowedTables))
	for _, t := range allowedTables {
		if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
			if _, ok := allowedSet[k]; !ok {
				allowedSet[k] = struct{}{}
				lowerTables = append(lowerTables, k)
			}
		}
	}
	if len(lowerTables) == 0 {
		return sqlguard.SchemaSnapshot{}, sqlguard.ErrEmptyAllowedTable
	}

	conn, err := connectSafeReadOnly(ctx, envName)
	if err != nil {
		return sqlguard.SchemaSnapshot{}, err
	}
	defer conn.Close(ctx)

	var snap sqlguard.SchemaSnapshot
	err = pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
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
	DSNEnv string
}

func (r ReadOnlySQLRunner) QueryReadOnly(ctx context.Context, sql string) ([]string, []map[string]any, error) {
	conn, err := connectSafeReadOnly(ctx, r.DSNEnv)
	if err != nil {
		return nil, nil, err
	}
	defer conn.Close(ctx)

	var cols []string
	var outRows []map[string]any
	err = pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, sql)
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
