package mongodb_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/mongodb"
)

func TestMongoDBDriverValidation(t *testing.T) {
	driver := mongodb.NewDriver(nil)

	if driver.Engine() != dataguard.EngineMongoDB {
		t.Fatalf("expected mongodb engine, got %s", driver.Engine())
	}

	okPipe := `[{"$match":{"tenant_id":"acme","status":"paid"}},{"$group":{"_id":"$currency","total":{"$sum":"$amount"}}}]`
	res, err := driver.ValidateQuery(okPipe, dataguard.QueryPolicy{
		DefaultLimit:       30,
		MaxLimit:           100,
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
	})
	if err != nil || !res.Allowed {
		t.Fatalf("expected valid pipeline to pass, got res=%+v err=%v", res, err)
	}
	if !strings.Contains(res.NormalizedQuery, `"$limit":31`) {
		t.Fatalf("expected $limit truncation probe 31, got %s", res.NormalizedQuery)
	}

	if _, err := driver.ValidateQuery(`[{"$out":"hacked"}]`, dataguard.QueryPolicy{}); !errors.Is(err, mongodb.ErrForbiddenStage) {
		t.Fatalf("expected ErrForbiddenStage, got %v", err)
	}
	if _, err := driver.ValidateQuery(`[{"$match":{"$where":"function(){return true}"}}]`, dataguard.QueryPolicy{}); !errors.Is(err, mongodb.ErrForbiddenOperator) {
		t.Fatalf("expected ErrForbiddenOperator, got %v", err)
	}
	if _, err := driver.ValidateQuery(`[{"$group":{"_id":"$status"}}]`, dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
	}); !errors.Is(err, mongodb.ErrRowScopeViolation) {
		t.Fatalf("expected ErrRowScopeViolation, got %v", err)
	}
}

func TestMongoDBDriverFailClosed(t *testing.T) {
	driver := mongodb.NewDriver(nil)
	if _, err := driver.Introspect(context.Background(), nil, nil); !errors.Is(err, mongodb.ErrNoMetadataAdapter) {
		t.Fatalf("expected ErrNoMetadataAdapter, got %v", err)
	}
	if _, err := driver.DryRun(context.Background(), "[]"); !errors.Is(err, mongodb.ErrNoExecutor) {
		t.Fatalf("expected ErrNoExecutor, got %v", err)
	}
	if _, err := driver.ExecuteReadOnly(context.Background(), "[]", dataguard.QueryLimits{}); !errors.Is(err, mongodb.ErrNoExecutor) {
		t.Fatalf("expected ErrNoExecutor, got %v", err)
	}
}
