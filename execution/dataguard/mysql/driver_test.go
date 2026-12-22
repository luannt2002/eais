package mysql_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/mysql"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

func TestMySQLDriverValidation(t *testing.T) {
	driver := mysql.NewDriver(nil)

	if driver.Engine() != dataguard.EngineMySQL {
		t.Fatalf("expected mysql engine, got %s", driver.Engine())
	}

	res, err := driver.ValidateQuery("SELECT id, total FROM invoices", dataguard.QueryPolicy{
		DefaultLimit: 20,
		MaxLimit:     100,
	})
	if err != nil || !res.Allowed || !strings.Contains(res.NormalizedQuery, "LIMIT 21") {
		t.Fatalf("expected valid SELECT with LIMIT 21, got res=%+v err=%v", res, err)
	}

	for _, bad := range []string{
		"SELECT LOAD_FILE('/etc/passwd')",
		"SELECT SLEEP(10) FROM invoices",
		"SELECT id FROM invoices INTO OUTFILE '/tmp/x'",
	} {
		if _, err := driver.ValidateQuery(bad, dataguard.QueryPolicy{}); !errors.Is(err, mysql.ErrForbiddenMySQLOp) {
			t.Fatalf("expected ErrForbiddenMySQLOp for %q, got %v", bad, err)
		}
	}

	if _, err := driver.ValidateQuery("SELECT id FROM invoices", dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
	}); !errors.Is(err, sqlguard.ErrRowScopeViolation) {
		t.Fatalf("expected ErrRowScopeViolation, got %v", err)
	}
}

func TestMySQLDriverFailClosed(t *testing.T) {
	driver := mysql.NewDriver(nil)
	if _, err := driver.Introspect(context.Background(), nil, nil); !errors.Is(err, mysql.ErrNoMetadataAdapter) {
		t.Fatalf("expected ErrNoMetadataAdapter, got %v", err)
	}
	if _, err := driver.DryRun(context.Background(), "SELECT 1"); !errors.Is(err, mysql.ErrNoExecutor) {
		t.Fatalf("expected ErrNoExecutor, got %v", err)
	}
	if _, err := driver.ExecuteReadOnly(context.Background(), "SELECT 1", dataguard.QueryLimits{}); !errors.Is(err, mysql.ErrNoExecutor) {
		t.Fatalf("expected ErrNoExecutor, got %v", err)
	}
}

type stubMySQLAdapter struct {
	schema dataguard.LogicalSchema
	err    error
}

func (s stubMySQLAdapter) LoadSchema(_ context.Context, _ []string) (dataguard.LogicalSchema, error) {
	return s.schema, s.err
}

type stubMySQLExec struct {
	dry dataguard.DryRunResult
	res dataguard.ExecutionResult
}

func (s stubMySQLExec) Explain(_ context.Context, _ string) (dataguard.DryRunResult, error) {
	return s.dry, nil
}

func (s stubMySQLExec) QueryReadOnly(_ context.Context, _ string, _ dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	return s.res, nil
}

func TestMySQLDriverAdversarialBypassAndExecutors(t *testing.T) {
	driver := mysql.NewDriver(stubMySQLExec{
		dry: dataguard.DryRunResult{Valid: true},
		res: dataguard.ExecutionResult{RowCount: 3},
	})

	for _, bad := range []string{
		"SELECT id FROM invoices # comment",
		"SELECT /*!50000 1 */ id FROM invoices",
		"SELECT BENCHMARK(1000000, SHA1('a')) FROM invoices",
		"SELECT sys_exec('id') FROM invoices",
		"SELECT id FROM invoices INTO DUMPFILE '/tmp/x'",
	} {
		if _, err := driver.ValidateQuery(bad, dataguard.QueryPolicy{}); !errors.Is(err, mysql.ErrForbiddenMySQLOp) {
			t.Fatalf("expected ErrForbiddenMySQLOp for %q, got %v", bad, err)
		}
	}

	if _, err := driver.ValidateQuery("SELECT * FROM users", dataguard.QueryPolicy{
		SensitiveByTable: map[string][]string{"users": {"password_hash"}},
	}); err == nil {
		t.Fatal("expected SELECT * against table with sensitive columns to be blocked")
	}

	if got, err := driver.EnforceRowScope("SELECT id FROM invoices", nil); err != nil || got == "" {
		t.Fatalf("empty filters should pass through: %q %v", got, err)
	}
	if _, err := driver.EnforceRowScope("SELECT id FROM invoices WHERE tenant_id = 'acme'", []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}}); err != nil {
		t.Fatalf("valid EnforceRowScope failed: %v", err)
	}

	schema, err := driver.Introspect(context.Background(), stubMySQLAdapter{}, []string{"invoices"})
	if err != nil || schema.Engine != dataguard.EngineMySQL {
		t.Fatalf("Introspect failed: %+v err=%v", schema, err)
	}
	if _, err := driver.Introspect(context.Background(), stubMySQLAdapter{err: errors.New("boom")}, nil); err == nil {
		t.Fatal("expected adapter error propagation")
	}
	if dry, err := driver.DryRun(context.Background(), "SELECT 1"); err != nil || !dry.Valid {
		t.Fatalf("DryRun failed: %+v err=%v", dry, err)
	}
	if res, err := driver.ExecuteReadOnly(context.Background(), "SELECT 1", dataguard.QueryLimits{MaxRows: 10}); err != nil || res.RowCount != 3 {
		t.Fatalf("ExecuteReadOnly failed: %+v err=%v", res, err)
	}
}
