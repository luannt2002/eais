package nl2sql

import (
	"testing"
	"time"
)

func TestSQLPackStoreSessionStoreTemplatesAndSemanticMerge(t *testing.T) {
	var nilPackStore *SQLPackStore
	nilPackStore.Save("s1", SQLPack{Tenant: "t1"})
	if _, ok := nilPackStore.Get("s1"); ok {
		t.Fatal("nil SQLPackStore.Get must return false")
	}

	ps := NewSQLPackStore()
	pack := SQLPack{
		Tenant:        "t1",
		AllowedTables: []string{"orders"},
		TablesSemantic: []TableSchema{
			{Name: "orders", Description: "Customer orders", Columns: []ColumnSchema{{Name: "id", Description: "PK"}}},
		},
		Relationships:    []JoinRelation{{FromTable: "orders", FromColumn: "user_id", ToTable: "users", ToColumn: "id"}},
		BusinessRules:    []string{"Exclude cancelled"},
		VerifiedExamples: []VerifiedSQLExample{{Question: "count orders", SQL: "SELECT COUNT(*) FROM orders"}},
		RowScopeRules: []RowScopeRule{
			{Column: "branch_id", Claim: "branch_id"},
			{Column: "region", Claim: "region"},
		},
	}
	ps.Save("t1:ws1", pack)
	gotPack, ok := ps.Get("t1:ws1")
	if !ok || len(gotPack.SchemaSnapshot().Tables) != 1 {
		t.Fatalf("SQLPackStore roundtrip failed: ok=%v pack=%+v", ok, gotPack)
	}

	scopeFilters := ExtractRowScopeFilters(pack.RowScopeRules, map[string]string{"branch_id": "HN", "region": "  "})
	if len(scopeFilters) != 1 || scopeFilters["branch_id"] != "HN" {
		t.Fatalf("ExtractRowScopeFilters mismatch: %+v", scopeFilters)
	}

	live := SchemaSnapshot{
		CatalogName: "prod",
		Tables: []TableSchema{
			{Name: "orders", Columns: []ColumnSchema{{Name: "id", DataType: "bigint"}, {Name: "total", DataType: "numeric"}}},
		},
	}
	merged := MergeSchemaSemantic(live, pack.SchemaSnapshot())
	if merged.Tables[0].Description != "Customer orders" || merged.Tables[0].Columns[0].Description != "PK" || len(merged.BusinessRules) != 1 {
		t.Fatalf("MergeSchemaSemantic mismatch: %+v", merged)
	}

	var nilSess *SQLSessionStore
	nilSess.Save("t1:ws1", SQLSessionState{SessionID: "1"})
	nilSess.Delete("t1:ws1", "1")
	if _, ok := nilSess.Get("t1:ws1", "1"); ok {
		t.Fatal("nil SQLSessionStore.Get must return false")
	}

	ss := NewSQLSessionStore()
	now := time.Now().UTC()
	st := NextSessionState(SQLSessionState{}, "t1:ws1", "sess-1", "doanh thu tháng này", SQLWorkflowRequest{
		Question:    "doanh thu tháng này",
		EntityID:    "ent-1",
		EntityQuery: "chi nhánh HN",
		TimeText:    "tháng này",
	}, SQLWorkflowPlan{Status: "executed", SQL: "SELECT 1", HumanLogic: "sum"}, now)
	ss.Save("t1:ws1", st)
	loaded, ok := ss.Get("t1:ws1", "sess-1")
	if !ok || loaded.EntityID != "ent-1" || loaded.TimeText != "tháng này" {
		t.Fatalf("SQLSessionStore roundtrip failed: ok=%v st=%+v", ok, loaded)
	}
	req := SQLWorkflowRequest{Question: "theo chi nhánh"}
	ApplySessionToRequest(loaded, &req)
	if req.EntityID != "ent-1" || req.TimeText != "tháng này" || !req.HasSessionHistory {
		t.Fatalf("ApplySessionToRequest did not carry state: %+v", req)
	}
	if q := MergeSessionQuestion("doanh thu tháng này", "theo chi nhánh"); q == "" {
		t.Fatal("MergeSessionQuestion returned empty")
	}
	ss.Delete("t1:ws1", "sess-1")
	if _, ok := ss.Get("t1:ws1", "sess-1"); ok {
		t.Fatal("deleted session must not be returned")
	}

	ts := NewSQLTemplateRegistry()
	if err := ts.Save("t1:ws1", SQLReportTemplate{
		ID:            "tpl-1",
		Name:          "dem don hang",
		AllowedTables: []string{"orders"},
		SQLTemplate:   "SELECT COUNT(*) FROM orders",
	}); err != nil {
		t.Fatalf("Save template failed: %v", err)
	}
	list := ts.List("t1:ws1")
	if len(list) != 1 {
		t.Fatalf("expected 1 template, got %d", len(list))
	}
	if tpl, matched := MatchTemplateForQuestion(list, "dem don hang"); !matched || tpl.ID != "tpl-1" {
		t.Fatalf("expected MatchTemplateForQuestion hit, got matched=%v tpl=%+v", matched, tpl)
	}
	if _, matched := MatchTemplateForQuestion(list, "unrelated question"); matched {
		t.Fatal("unrelated question must not match template")
	}
}
