package sqlguard

import (
	"errors"
	"testing"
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
