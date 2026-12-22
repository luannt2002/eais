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

type stubMongoAdapter struct {
	schema dataguard.LogicalSchema
	err    error
}

func (s stubMongoAdapter) LoadSchema(_ context.Context, _ []string) (dataguard.LogicalSchema, error) {
	return s.schema, s.err
}

type stubMongoExec struct {
	dry dataguard.DryRunResult
	res dataguard.ExecutionResult
	err error
}

func (s stubMongoExec) Explain(_ context.Context, _ string) (dataguard.DryRunResult, error) {
	return s.dry, s.err
}

func (s stubMongoExec) QueryReadOnly(_ context.Context, _ string, _ dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	return s.res, s.err
}

func TestMongoDBDriverAdversarialPipelinesAndExecutors(t *testing.T) {
	driver := mongodb.NewDriver(stubMongoExec{
		dry: dataguard.DryRunResult{Valid: true},
		res: dataguard.ExecutionResult{RowCount: 2},
	})

	cases := []struct {
		name    string
		pipe    string
		policy  dataguard.QueryPolicy
		wantErr error
	}{
		{"empty array", `[]`, dataguard.QueryPolicy{}, mongodb.ErrInvalidPipeline},
		{"not json", `not-json`, dataguard.QueryPolicy{}, mongodb.ErrInvalidPipeline},
		{"multi-key stage object", `[{"$match":{"a":1},"$limit":5}]`, dataguard.QueryPolicy{}, mongodb.ErrInvalidPipeline},
		{"nested $function in array", `[{"$match":{"$expr":{"$and":[{"$function":{"body":"return 1"}}]}}}]`, dataguard.QueryPolicy{}, mongodb.ErrForbiddenOperator},
		{"nested $accumulator in $group", `[{"$group":{"_id":"$a","x":{"$accumulator":{"init":"function(){}"}}}}]`, dataguard.QueryPolicy{}, mongodb.ErrForbiddenOperator},
		{"$lookup forbidden under row scope", `[{"$match":{"tenant_id":"acme"}},{"$lookup":{"from":"secrets","localField":"x","foreignField":"y","as":"s"}}]`, dataguard.QueryPolicy{
			MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
		}, mongodb.ErrRowScopeViolation},
		{"wrong row scope value", `[{"$match":{"tenant_id":"evil"}}]`, dataguard.QueryPolicy{
			MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
		}, mongodb.ErrRowScopeViolation},
		{"non-object $match body", `[{"$match":"invalid"}]`, dataguard.QueryPolicy{
			MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}},
		}, mongodb.ErrRowScopeViolation},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := driver.ValidateQuery(tc.pipe, tc.policy); !errors.Is(err, tc.wantErr) {
				t.Fatalf("got err=%v, want %v", err, tc.wantErr)
			}
		})
	}

	if got, err := driver.EnforceRowScope(`[{"$match":{"tenant_id":"acme"}}]`, nil); err != nil || got == "" {
		t.Fatalf("empty filters should pass through: got=%q err=%v", got, err)
	}
	if _, err := driver.EnforceRowScope(`[{"$match":{"tenant_id":"acme"}}]`, []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}}); err != nil {
		t.Fatalf("valid EnforceRowScope failed: %v", err)
	}
	if _, err := driver.EnforceRowScope(`not-json`, []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}}); !errors.Is(err, mongodb.ErrInvalidPipeline) {
		t.Fatalf("expected ErrInvalidPipeline, got %v", err)
	}
	if _, err := driver.EnforceRowScope(`[{"$match":{"tenant_id":"other"}}]`, []dataguard.ScopeFilter{{Column: "tenant_id", Value: "acme"}}); !errors.Is(err, mongodb.ErrRowScopeViolation) {
		t.Fatalf("expected ErrRowScopeViolation, got %v", err)
	}

	schema, err := driver.Introspect(context.Background(), stubMongoAdapter{schema: dataguard.LogicalSchema{}}, []string{"orders"})
	if err != nil || schema.Engine != dataguard.EngineMongoDB {
		t.Fatalf("Introspect failed: schema=%+v err=%v", schema, err)
	}
	if _, err := driver.Introspect(context.Background(), stubMongoAdapter{err: errors.New("boom")}, nil); err == nil {
		t.Fatal("expected adapter error propagation")
	}
	if dry, err := driver.DryRun(context.Background(), `[{"$match":{}}]`); err != nil || !dry.Valid {
		t.Fatalf("DryRun failed: %+v err=%v", dry, err)
	}
	if res, err := driver.ExecuteReadOnly(context.Background(), `[{"$match":{}}]`, dataguard.QueryLimits{MaxRows: 10}); err != nil || res.RowCount != 2 {
		t.Fatalf("ExecuteReadOnly failed: %+v err=%v", res, err)
	}
}
