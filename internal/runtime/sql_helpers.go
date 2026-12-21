package runtime

import (
	"context"

	"github.com/luannt2002/eais/execution/nl2sql"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

func SQLState(err error) string {
	return pgstore.SQLState(err)
}

func IntrospectSchemaFromDSN(ctx context.Context, dsn string, allowedTables []string) (nl2sql.SchemaSnapshot, error) {
	return pgstore.IntrospectSchemaFromDSN(ctx, dsn, allowedTables)
}

func IntrospectSchemaFromEnv(ctx context.Context, envName string, allowedTables []string) (nl2sql.SchemaSnapshot, error) {
	return pgstore.IntrospectSchemaFromEnv(ctx, envName, allowedTables)
}

func TestReadOnlyDSN(ctx context.Context, dsn string) (string, string, error) {
	return pgstore.TestReadOnlyDSN(ctx, dsn)
}

func ListTablesFromDSN(ctx context.Context, dsn string) (string, string, []string, error) {
	return pgstore.ListTablesFromDSN(ctx, dsn)
}

func ExecApprovedWriteSQL(ctx context.Context, envName, rawSQL string, allowedTables []string, args ...any) (int64, error) {
	return pgstore.ExecApprovedWriteSQL(ctx, envName, rawSQL, allowedTables, args...)
}

func ExecApprovedWriteSQLFromDSN(ctx context.Context, directDSN, rawSQL string, allowedTables []string, args ...any) (int64, error) {
	return pgstore.ExecApprovedWriteSQLFromDSN(ctx, directDSN, rawSQL, allowedTables, args...)
}

func NewReadOnlySQLRunnerFromDSN(directDSN string) sqlguard.ReadOnlyRunner {
	return pgstore.ReadOnlySQLRunner{DirectDSN: directDSN}
}

func NewReadOnlySQLRunnerFromEnv(dsnEnv string) sqlguard.ReadOnlyRunner {
	return pgstore.ReadOnlySQLRunner{DSNEnv: dsnEnv}
}
