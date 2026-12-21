package nl2sql

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

type stubSQLGen struct {
	out        string
	seenPrompt string
}

func (g *stubSQLGen) GenerateSQL(_ context.Context, _, userPrompt string) (string, error) {
	g.seenPrompt = userPrompt
	return g.out, nil
}

type stubRunner struct {
	called int
	rows   []map[string]any
}

func (r *stubRunner) QueryReadOnly(_ context.Context, _ string) ([]string, []map[string]any, error) {
	r.called++
	return []string{"id", "total_amount", "api_key"}, r.rows, nil
}

func TestFilterSchemaStripsSensitiveColumnsAndUnlistedTables(t *testing.T) {
	snap := SchemaSnapshot{Tables: []TableSchema{
		{Name: "orders", Columns: []ColumnSchema{
			{Name: "id", DataType: "uuid"},
			{Name: "total_amount", DataType: "numeric"},
			{Name: "password_hash", DataType: "text"},
			{Name: "api_key", DataType: "text"},
		}},
		{Name: "payroll", Columns: []ColumnSchema{{Name: "salary", DataType: "numeric"}}},
	}}
	filtered := FilterSchema(snap, []string{"orders"})
	if len(filtered.Tables) != 1 || filtered.Tables[0].Name != "orders" {
		t.Fatalf("expected only orders table, got %+v", filtered.Tables)
	}
	if len(filtered.Tables[0].Columns) != 2 {
		t.Fatalf("expected sensitive columns stripped, got %+v", filtered.Tables[0].Columns)
	}
}

func TestGenerateAndValidateSQLHappyPathAndRowScrub(t *testing.T) {
	snap := SchemaSnapshot{Tables: []TableSchema{
		{Name: "orders", Columns: []ColumnSchema{
			{Name: "id", DataType: "uuid"},
			{Name: "status", DataType: "text"},
			{Name: "total_amount", DataType: "numeric"},
			{Name: "secret_token", DataType: "text"},
		}},
	}}
	gen := &stubSQLGen{out: "```json\n{\"sql\":\"SELECT id, total_amount FROM orders WHERE status = 'paid'\"}\n```"}
	runner := &stubRunner{rows: []map[string]any{{"id": "1", "total_amount": "1500000", "api_key": "leaked-secret"}}}

	res, err := GenerateAndValidateSQL(context.Background(), NL2SQLRequest{
		Question:      "Tổng đơn đã thanh toán?",
		AllowedTables: []string{"orders"},
		MaxLimit:      50,
		DryRun:        false,
	}, snap, gen, runner)
	if err != nil {
		t.Fatalf("GenerateAndValidateSQL: %v", err)
	}
	if strings.Contains(gen.seenPrompt, "secret_token") {
		t.Fatalf("sensitive column leaked into LLM prompt: %s", gen.seenPrompt)
	}
	if runner.called != 1 || res.RowCount != 1 {
		t.Fatalf("expected 1 read-only execution and 1 row, got calls=%d rows=%d", runner.called, res.RowCount)
	}
	if _, leaked := res.Rows[0]["api_key"]; leaked {
		t.Fatalf("sensitive column api_key survived StripSensitiveRow: %+v", res.Rows[0])
	}
	if !strings.Contains(res.SQL, "LIMIT 51") {
		t.Fatalf("expected wrapped LIMIT 51 (limit+1 pagination sentinel), got %s", res.SQL)
	}
}

func TestGenerateAndValidateSQLBlocksAdversarialLLMOutput(t *testing.T) {
	snap := SchemaSnapshot{Tables: []TableSchema{
		{Name: "orders", Columns: []ColumnSchema{{Name: "id", DataType: "uuid"}}},
	}}
	badOutputs := []string{
		`{"sql":"DROP TABLE orders;"}`,
		`{"sql":"DELETE FROM orders WHERE 1=1"}`,
		`{"sql":"SELECT * FROM pg_catalog.pg_roles"}`,
		`{"sql":"SELECT * FROM payroll"}`,
	}
	for _, out := range badOutputs {
		gen := &stubSQLGen{out: out}
		runner := &stubRunner{}
		_, err := GenerateAndValidateSQL(context.Background(), NL2SQLRequest{
			Question:      "Xem dữ liệu",
			AllowedTables: []string{"orders"},
			DryRun:        false,
		}, snap, gen, runner)
		if err == nil {
			t.Fatalf("expected adversarial SQL %s to be blocked", out)
		}
		if runner.called != 0 {
			t.Fatalf("runner MUST NOT execute on blocked SQL %s", out)
		}
	}

	gen := &stubSQLGen{out: `{"sql":"SELECT id FROM orders"}`}
	runner := &stubRunner{}
	res, err := GenerateAndValidateSQL(context.Background(), NL2SQLRequest{
		Question:      "Xem đơn hàng",
		AllowedTables: []string{"orders"},
		DryRun:        true,
	}, snap, gen, runner)
	if err != nil || !res.DryRun || runner.called != 0 {
		t.Fatalf("expected dry_run with 0 executions, got err=%v res=%+v calls=%d", err, res, runner.called)
	}

	if _, err := GenerateAndValidateSQL(context.Background(), NL2SQLRequest{Question: "x"}, snap, gen, runner); !errors.Is(err, sqlguard.ErrEmptyAllowedTable) {
		t.Fatalf("expected ErrEmptyAllowedTable, got %v", err)
	}
}

type seqSQLGen struct {
	outs    []string
	systems []string
	prompts []string
}

func (g *seqSQLGen) GenerateSQL(_ context.Context, systemPrompt, userPrompt string) (string, error) {
	g.systems = append(g.systems, systemPrompt)
	g.prompts = append(g.prompts, userPrompt)
	idx := len(g.prompts) - 1
	if idx >= len(g.outs) {
		return g.outs[len(g.outs)-1], nil
	}
	return g.outs[idx], nil
}

func TestNL2SQLSemanticPromptAndOneStepRepair(t *testing.T) {
	snap := SchemaSnapshot{
		CatalogName: "Retail ERP",
		Tables: []TableSchema{
			{
				Name:        "orders",
				Description: "Customer purchase orders",
				Columns: []ColumnSchema{
					{Name: "id", DataType: "uuid"},
					{Name: "status", DataType: "int", EnumValues: map[string]string{"1": "draft", "3": "paid"}},
					{Name: "total_amount", DataType: "numeric", Unit: "VND", Description: "Net total after discount"},
				},
			},
			{Name: "branches", Columns: []ColumnSchema{{Name: "id", DataType: "uuid"}, {Name: "name", DataType: "text"}}},
		},
		Relationships: []JoinRelation{
			{FromTable: "orders", FromColumn: "branch_id", ToTable: "branches", ToColumn: "id", Kind: "MANY_TO_ONE"},
			{FromTable: "orders", FromColumn: "user_id", ToTable: "payroll", ToColumn: "id"},
		},
		BusinessRules: []string{"Revenue counts ONLY orders where status = 3 (paid)"},
		VerifiedExamples: []VerifiedSQLExample{
			{Question: "Tổng doanh thu", SQL: "SELECT SUM(total_amount) FROM orders WHERE status = 3"},
		},
	}

	gen := &seqSQLGen{outs: []string{
		`{"sql":"SELECT * FROM payroll"}`,
		`{"sql":"SELECT SUM(total_amount) FROM orders WHERE status = 3"}`,
	}}
	res, err := GenerateAndValidateSQL(context.Background(), NL2SQLRequest{
		Question:      "Tổng doanh thu đã thanh toán?",
		AllowedTables: []string{"orders", "branches"},
		DryRun:        true,
	}, snap, gen, nil)
	if err != nil {
		t.Fatalf("expected 1-step repair to succeed, got %v", err)
	}
	if res.Attempts != 2 {
		t.Fatalf("expected 2 attempts (1 repair), got %d", res.Attempts)
	}
	if !strings.Contains(gen.systems[0], "CATALOG: Retail ERP") ||
		!strings.Contains(gen.systems[0], "enum:1=draft|3=paid") ||
		!strings.Contains(gen.systems[0], "orders.branch_id=branches.id") ||
		strings.Contains(gen.systems[0], "payroll") {
		t.Fatalf("unexpected semantic system prompt: %s", gen.systems[0])
	}
	if !strings.Contains(gen.prompts[1], "PREVIOUS_SQL_REJECTED:") {
		t.Fatalf("expected repair error feedback in 2nd prompt: %s", gen.prompts[1])
	}
}

func TestNL2SQLBlocksSelectStarOnSensitiveTable(t *testing.T) {
	snap := SchemaSnapshot{Tables: []TableSchema{
		{Name: "orders", Columns: []ColumnSchema{
			{Name: "id", DataType: "uuid"},
			{Name: "secret_token", DataType: "text"},
		}},
	}}
	gen := &stubSQLGen{out: `{"sql":"SELECT * FROM orders"}`}
	runner := &stubRunner{}
	_, err := GenerateAndValidateSQL(context.Background(), NL2SQLRequest{
		Question:      "Xem đơn hàng",
		AllowedTables: []string{"orders"},
		DryRun:        false,
	}, snap, gen, runner)
	if !errors.Is(err, sqlguard.ErrSensitiveColumn) {
		t.Fatalf("expected ErrSensitiveColumn for SELECT * on table with sensitive column, got %v", err)
	}
	if runner.called != 0 {
		t.Fatalf("runner MUST NOT execute when SELECT * is blocked")
	}
}
