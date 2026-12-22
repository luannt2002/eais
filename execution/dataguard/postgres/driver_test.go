package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/postgres"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

func TestPostgresDriverValidateQuery(t *testing.T) {
	driver := postgres.NewDriver(nil)

	res, err := driver.ValidateQuery("SELECT id, name FROM orders", dataguard.QueryPolicy{
		DefaultLimit: 50,
		MaxLimit:     200,
	})
	if err != nil || !res.Allowed {
		t.Fatalf("expected valid SELECT to pass, got res=%+v err=%v", res, err)
	}
	if !strings.Contains(res.NormalizedQuery, "LIMIT 51") {
		t.Fatalf("expected limit+1 truncation probe wrapping, got %q", res.NormalizedQuery)
	}

	if _, err := driver.ValidateQuery("DELETE FROM orders", dataguard.QueryPolicy{}); !errors.Is(err, sqlguard.ErrNonReadOnly) {
		t.Fatalf("expected ErrNonReadOnly, got %v", err)
	}

	if _, err := driver.ValidateQuery("SELECT id FROM orders; DROP TABLE orders", dataguard.QueryPolicy{}); !errors.Is(err, sqlguard.ErrMultipleStmt) {
		t.Fatalf("expected ErrMultipleStmt, got %v", err)
	}

	if _, err := driver.ValidateQuery("SELECT id FROM orders", dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
	}); !errors.Is(err, sqlguard.ErrRowScopeViolation) {
		t.Fatalf("expected ErrRowScopeViolation, got %v", err)
	}

	scoped, err := driver.ValidateQuery("SELECT id FROM orders WHERE tenant_id = 'acme'", dataguard.QueryPolicy{
		DefaultLimit:       25,
		MaxLimit:           100,
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
	})
	if err != nil || !scoped.Allowed {
		t.Fatalf("expected scoped SELECT to pass, got res=%+v err=%v", scoped, err)
	}
}

func TestPostgresDriverFailClosedWithoutDependencies(t *testing.T) {
	driver := postgres.NewDriver(nil)

	if _, err := driver.Introspect(context.Background(), nil, nil); !errors.Is(err, postgres.ErrNoMetadataAdapter) {
		t.Fatalf("expected ErrNoMetadataAdapter, got %v", err)
	}
	if _, err := driver.DryRun(context.Background(), "SELECT 1"); !errors.Is(err, postgres.ErrNoExecutor) {
		t.Fatalf("expected ErrNoExecutor, got %v", err)
	}
	if _, err := driver.ExecuteReadOnly(context.Background(), "SELECT 1", dataguard.QueryLimits{}); !errors.Is(err, postgres.ErrNoExecutor) {
		t.Fatalf("expected ErrNoExecutor, got %v", err)
	}
}

type stubPGAdapter struct {
	schema dataguard.LogicalSchema
	err    error
}

func (s stubPGAdapter) LoadSchema(_ context.Context, _ []string) (dataguard.LogicalSchema, error) {
	return s.schema, s.err
}

type stubPGExec struct {
	dry dataguard.DryRunResult
	res dataguard.ExecutionResult
}

func (s stubPGExec) Explain(_ context.Context, _ string) (dataguard.DryRunResult, error) {
	return s.dry, nil
}

func (s stubPGExec) QueryReadOnly(_ context.Context, _ string, _ dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	return s.res, nil
}

func TestPostgresDriverAdversarialAndExecutors(t *testing.T) {
	driver := postgres.NewDriver(stubPGExec{
		dry: dataguard.DryRunResult{Valid: true},
		res: dataguard.ExecutionResult{RowCount: 4},
	})
	if driver.Engine() != dataguard.EnginePostgres {
		t.Fatalf("expected postgres engine, got %s", driver.Engine())
	}

	if _, err := driver.ValidateQuery("SELECT * FROM users", dataguard.QueryPolicy{
		SensitiveByTable: map[string][]string{"users": {"ssn"}},
	}); err == nil {
		t.Fatal("expected SELECT * against sensitive table to fail")
	}

	if _, err := driver.ValidateQuery("SELECT id FROM orders WHERE tenant_id = 'acme' OR 1=1", dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
	}); !errors.Is(err, sqlguard.ErrRowScopeViolation) {
		t.Fatalf("expected OR 1=1 tautology to fail ErrRowScopeViolation, got %v", err)
	}

	if got, err := driver.EnforceRowScope("SELECT id FROM orders", nil); err != nil || got == "" {
		t.Fatalf("empty filters should pass through: %q %v", got, err)
	}
	schema, err := driver.Introspect(context.Background(), stubPGAdapter{}, []string{"orders"})
	if err != nil || schema.Engine != dataguard.EnginePostgres {
		t.Fatalf("Introspect failed: %+v err=%v", schema, err)
	}
	if _, err := driver.Introspect(context.Background(), stubPGAdapter{err: errors.New("boom")}, nil); err == nil {
		t.Fatal("expected adapter error")
	}
	if dry, err := driver.DryRun(context.Background(), "SELECT 1"); err != nil || !dry.Valid {
		t.Fatalf("DryRun failed: %+v err=%v", dry, err)
	}
	if res, err := driver.ExecuteReadOnly(context.Background(), "SELECT 1", dataguard.QueryLimits{MaxRows: 10}); err != nil || res.RowCount != 4 {
		t.Fatalf("ExecuteReadOnly failed: %+v err=%v", res, err)
	}
}
