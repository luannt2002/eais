package sqlguard

import (
	"context"
	"errors"
	"strings"
	"testing"
)

type stubRunnerNoExplain struct{}

func (stubRunnerNoExplain) QueryReadOnly(_ context.Context, _ string) ([]string, []map[string]any, error) {
	return nil, nil, nil
}

type stubRunnerWithExplain struct {
	err error
}

func (stubRunnerWithExplain) QueryReadOnly(_ context.Context, _ string) ([]string, []map[string]any, error) {
	return nil, nil, nil
}

func (s stubRunnerWithExplain) ExplainReadOnly(_ context.Context, _ string) error {
	return s.err
}

func TestExtractGeneratedPlanRepairHintAndExplain(t *testing.T) {
	sql1, logic1 := ExtractGeneratedPlan("```json\n{\"sql\":\"SELECT id FROM orders\",\"logic\":\"list orders\"}\n```")
	if sql1 != "SELECT id FROM orders" || logic1 != "list orders" {
		t.Fatalf("unexpected fenced json plan: sql=%q logic=%q", sql1, logic1)
	}
	if got := ExtractGeneratedSQL("Here is your query: SELECT count(*) FROM orders"); got != "SELECT count(*) FROM orders" {
		t.Fatalf("unexpected prose-prefixed SQL: %q", got)
	}
	if got := ExtractGeneratedSQL("```sql\nWITH x AS (SELECT 1) SELECT * FROM x\n```"); got != "WITH x AS (SELECT 1) SELECT * FROM x" {
		t.Fatalf("unexpected fenced sql: %q", got)
	}

	for _, err := range []error{
		ErrRawPlaceholder, ErrSensitiveColumn, ErrStarSelectForbidden, ErrChainedFilter,
		ErrMissingCountDistinct, ErrUnknownColumn, ErrMissingSoftDelete, ErrMissingTimezone,
		errors.New("other"),
	} {
		if hint := RepairHint(err); strings.TrimSpace(hint) == "" {
			t.Errorf("empty repair hint for %v", err)
		}
	}

	if err := ExplainIfSupported(context.Background(), nil, "SELECT 1"); err != nil {
		t.Fatalf("nil runner should return nil, got %v", err)
	}
	if err := ExplainIfSupported(context.Background(), stubRunnerNoExplain{}, "SELECT 1"); err != nil {
		t.Fatalf("non-explainer runner should return nil, got %v", err)
	}
	boom := errors.New("explain syntax error")
	if err := ExplainIfSupported(context.Background(), stubRunnerWithExplain{err: boom}, "SELECT 1"); !errors.Is(err, boom) {
		t.Fatalf("expected explain error propagated, got %v", err)
	}
}

func TestChainedFilterSensitiveRowStripAndParamValidation(t *testing.T) {
	if !HasChainedFilter("SELECT COUNT(*) FILTER (WHERE a=1) FILTER (WHERE b=2) FROM orders") {
		t.Fatal("expected chained FILTER detected")
	}
	if HasChainedFilter("SELECT COUNT(*) FILTER (WHERE a=1 AND b=2) FROM orders") {
		t.Fatal("single FILTER must not be flagged as chained")
	}

	row := map[string]any{"id": 1, "password_hash": "secret", "internal_margin": 42, "status": "ok"}
	stripped := StripSensitiveRowWithExtra(row, []string{"internal_margin"})
	if _, ok := stripped["password_hash"]; ok {
		t.Fatal("default sensitive column must be stripped")
	}
	if _, ok := stripped["internal_margin"]; ok {
		t.Fatal("extra sensitive column must be stripped")
	}
	if stripped["status"] != "ok" {
		t.Fatalf("non-sensitive column lost: %+v", stripped)
	}
	if got := StripSensitiveRowWithExtra(row, nil); got["internal_margin"] != 42 {
		t.Fatalf("without extra cols, non-default col should stay: %+v", got)
	}

	collected := CollectSensitiveColumns(map[string][]string{
		" Users ": {"id", "password_hash", "email"},
		"orders":  {"id", "total"},
	})
	if len(collected["users"]) == 0 || len(collected["orders"]) != 0 {
		t.Fatalf("unexpected CollectSensitiveColumns: %+v", collected)
	}

	for _, valid := range [][2]string{
		{"int", "42"},
		{"integer", "-10"},
		{"date", "2026-12-22"},
		{"timestamp", "2026-12-22T10:00:00Z"},
		{"timestamp", "2026-12-22 10:00:00+07:00"},
		{"timestamp", "2026-12-22 10:00:00"},
		{"text", "active"},
	} {
		if err := ValidateParamValue(valid[0], valid[1]); err != nil {
			t.Errorf("ValidateParamValue(%q, %q) unexpected err: %v", valid[0], valid[1], err)
		}
	}
	for _, bad := range [][2]string{
		{"text", "a' OR '1'='1"},
		{"text", "ok -- comment"},
		{"text", "ok /* c */"},
		{"text", "$$dollar$$"},
		{"int", "not-a-number"},
		{"date", "not-a-date"},
	} {
		if err := ValidateParamValue(bad[0], bad[1]); err == nil {
			t.Errorf("ValidateParamValue(%q, %q) must fail", bad[0], bad[1])
		}
	}
}
