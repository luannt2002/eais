package postgres_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/postgres"
	"github.com/luannt2002/eais/execution/sqlguard"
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
