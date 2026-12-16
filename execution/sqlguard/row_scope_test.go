package sqlguard

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestVerifyRowScopeBlocksAdversarialBypasses(t *testing.T) {
	scope := map[string]string{"orders.branch_id": "HN"}

	allowed := []string{
		"SELECT COUNT(*) FROM orders WHERE branch_id = 'HN'",
		"SELECT COUNT(*) FROM orders o WHERE o.branch_id = 'HN' AND (o.deleted = false OR o.deleted IS NULL)",
		"WITH recent AS (SELECT id, branch_id FROM orders) SELECT COUNT(*) FROM recent r WHERE r.branch_id = 'HN' GROUP BY r.branch_id",
	}
	for _, sql := range allowed {
		if err := VerifyRowScope(sql, scope); err != nil {
			t.Fatalf("expected allowed SQL %q, got err: %v", sql, err)
		}
	}

	blocked := []struct {
		name string
		sql  string
	}{
		{"missing_where", "SELECT COUNT(*) FROM orders"},
		{"or_1_eq_1", "SELECT * FROM orders WHERE branch_id = 'HN' OR 1=1"},
		{"1_eq_1_or", "SELECT * FROM orders WHERE 1=1 OR branch_id = 'HN'"},
		{"union_bypass", "SELECT * FROM orders WHERE branch_id = 'HN' UNION SELECT * FROM orders"},
		{"cte_hidden_where", "WITH scoped AS (SELECT * FROM orders WHERE branch_id = 'HN') SELECT * FROM orders"},
		{"wrong_value", "SELECT * FROM orders WHERE branch_id = 'HCM'"},
	}
	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			if err := VerifyRowScope(tc.sql, scope); !errors.Is(err, ErrRowScopeViolation) {
				t.Fatalf("expected ErrRowScopeViolation for %q, got %v", tc.sql, err)
			}
		})
	}
}

func TestPlanSQLWorkflowFailsClosedOnRowScopeBypass(t *testing.T) {
	snap := SchemaSnapshot{
		Tables: []TableSchema{{Name: "orders", Columns: []ColumnSchema{{Name: "id", DataType: "bigint"}, {Name: "branch_id", DataType: "text"}}}},
	}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	gen := &stubSQLGen{out: `{"sql":"SELECT COUNT(*) FROM orders WHERE branch_id = 'HN' OR 1=1"}`}
	runner := &stubRunner{}

	_, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:        "Đếm đơn hàng",
		AllowedTables:   []string{"orders"},
		RowScopeFilters: map[string]string{"orders.branch_id": "HN"},
		DryRun:          false,
	}, snap, gen, runner, now)
	if !errors.Is(err, ErrRowScopeViolation) {
		t.Fatalf("expected ErrRowScopeViolation, got %v", err)
	}
	if runner.called != 0 {
		t.Fatalf("runner MUST NOT execute when row_scope is bypassed")
	}
}

func TestControlLayerOverheadUnder50ms(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	sqlText := "SELECT COUNT(*) FROM orders WHERE branch_id = 'HN' AND created_at >= '2026-12-01'"
	pol := WritePolicy("")
	allowed := []string{"orders"}
	filters := map[string]string{"orders.branch_id": "HN"}
	cache := NewSQLPlanCache(5 * time.Minute)
	cache.Set("tenant:ws", "dem don hang", SQLWorkflowPlan{Status: "ready", SQL: sqlText}, now)

	start := time.Now()
	for range 100 {
		if _, ok := cache.Get("tenant:ws", "dem don hang", now); !ok {
			t.Fatal("expected cache hit")
		}
		if _, err := ValidateSQLWithPolicy(sqlText, pol, allowed, 100); err != nil {
			t.Fatalf("ValidateSQLWithPolicy: %v", err)
		}
		if err := VerifyRowScope(sqlText, filters); err != nil {
			t.Fatalf("VerifyRowScope: %v", err)
		}
	}
	perOp := time.Since(start) / 100
	if perOp > 50*time.Millisecond {
		t.Fatalf("control layer overhead %v exceeded 50ms SLO", perOp)
	}
}
