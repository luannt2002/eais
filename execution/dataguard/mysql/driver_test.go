package mysql_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/mysql"
	"github.com/luannt2002/eais/execution/sqlguard"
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
