package nl2sql

import (
	"errors"
	"testing"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

func TestSQLPackValidateInvariants(t *testing.T) {
	valid := SQLPack{
		Tenant:        "t1",
		AllowedTables: []string{"orders", "customers"},
		Relationships: []JoinRelation{{FromTable: "orders", FromColumn: "customer_id", ToTable: "customers", ToColumn: "id"}},
		RowScopeRules: []RowScopeRule{{Claim: "branch_id", Column: "orders.branch_id"}},
		SQLTemplates: []SQLReportTemplate{
			{
				ID:          "cnt_orders",
				SQLTemplate: "SELECT COUNT(*) FROM orders WHERE created_at >= {{from_ts}}",
				Parameters:  []sqlguard.SQLTemplateParam{{Name: "from_ts", Type: "date", Required: false}},
			},
		},
	}
	if err := valid.Validate(); err != nil {
		t.Fatalf("expected valid SQLPack to pass, got %v", err)
	}

	emptyTables := valid
	emptyTables.AllowedTables = nil
	if err := emptyTables.Validate(); !errors.Is(err, sqlguard.ErrEmptyAllowedTable) {
		t.Fatalf("expected ErrEmptyAllowedTable, got %v", err)
	}

	badRel := valid
	badRel.Relationships = []JoinRelation{{FromTable: "orders", ToTable: "audit_logs"}}
	if err := badRel.Validate(); !errors.Is(err, sqlguard.ErrTableNotAllowed) {
		t.Fatalf("expected ErrTableNotAllowed for relationship, got %v", err)
	}

	badScope := valid
	badScope.RowScopeRules = []RowScopeRule{{Claim: "branch_id", Column: "secret_tbl.branch_id"}}
	if err := badScope.Validate(); !errors.Is(err, sqlguard.ErrTableNotAllowed) {
		t.Fatalf("expected ErrTableNotAllowed for row_scope_rule, got %v", err)
	}

	badTpl := valid
	badTpl.SQLTemplates = []SQLReportTemplate{{ID: "leak", SQLTemplate: "SELECT password_hash FROM orders"}}
	if err := badTpl.Validate(); !errors.Is(err, sqlguard.ErrSensitiveColumn) {
		t.Fatalf("expected ErrSensitiveColumn in template, got %v", err)
	}

	if ScopeKey("innocom", "workgpt") == ScopeKey("innocom", "crm") {
		t.Fatal("expected distinct scope keys for different workspaces")
	}
	if ScopeKey("innocom", "") != "innocom:default" {
		t.Fatalf("unexpected default scope key: %s", ScopeKey("innocom", ""))
	}
}
