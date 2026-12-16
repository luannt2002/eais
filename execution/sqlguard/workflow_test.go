package sqlguard

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"
)

func TestResolveDateRangeDeterministic(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 30, 0, 0, time.FixedZone("ICT", 7*3600))
	dr7, ok := ResolveDateRange("Đếm user mới 7 ngày gần nhất", now)
	if !ok || !strings.HasPrefix(dr7.From, "2026-12-09") || !strings.HasPrefix(dr7.To, "2026-12-16") {
		t.Fatalf("unexpected 7-day range: ok=%v %+v", ok, dr7)
	}
	drPrev, ok := ResolveDateRange("tháng trước", now)
	if !ok || !strings.HasPrefix(drPrev.From, "2026-11-01") || !strings.HasPrefix(drPrev.To, "2026-11-30") {
		t.Fatalf("unexpected last-month range: ok=%v %+v", ok, drPrev)
	}
}

func TestSelectRelevantTablesFromLargeCatalog(t *testing.T) {
	var tables []TableSchema
	for i := 0; i < 30; i++ {
		tables = append(tables, TableSchema{
			Name:    fmt.Sprintf("aux_log_%02d", i),
			Columns: []ColumnSchema{{Name: "id", DataType: "uuid"}},
		})
	}
	tables = append(tables,
		TableSchema{Name: "users", Description: "Customer users", Columns: []ColumnSchema{{Name: "id", DataType: "uuid"}, {Name: "created_at", DataType: "timestamptz"}}},
		TableSchema{Name: "bots", Description: "Chatbots", Columns: []ColumnSchema{{Name: "id", DataType: "uuid"}, {Name: "name", DataType: "text"}}},
	)
	snap := SchemaSnapshot{
		Tables: tables,
		Relationships: []JoinRelation{
			{FromTable: "users", FromColumn: "bot_id", ToTable: "bots", ToColumn: "id"},
		},
	}
	linked := SelectRelevantTables(snap, "Đếm user mới của bot", 5)
	if len(linked.Tables) > 7 {
		t.Fatalf("expected compact linked tables, got %d", len(linked.Tables))
	}
	names := strings.Join(tableNamesOf(linked), ",")
	if !strings.Contains(names, "users") || !strings.Contains(names, "bots") {
		t.Fatalf("expected users and bots in linked tables, got %s", names)
	}
}

type multiStepRunner struct {
	lookupRows []map[string]any
	execRows   []map[string]any
}

func (r *multiStepRunner) QueryReadOnly(_ context.Context, sql string) ([]string, []map[string]any, error) {
	if strings.Contains(sql, "ILIKE") || strings.Contains(sql, "LIKE") {
		return []string{"id", "name", "phone"}, r.lookupRows, nil
	}
	return []string{"new_users"}, r.execRows, nil
}

func TestPlanSQLWorkflowClarifyDisambiguateAndDualView(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 30, 0, 0, time.FixedZone("ICT", 7*3600))
	snap := SchemaSnapshot{
		Tables: []TableSchema{
			{Name: "users", Columns: []ColumnSchema{{Name: "id", DataType: "uuid"}, {Name: "bot_id", DataType: "int"}, {Name: "created_at", DataType: "timestamptz"}}},
			{Name: "bots", Columns: []ColumnSchema{{Name: "id", DataType: "int"}, {Name: "name", DataType: "text"}, {Name: "phone", DataType: "text"}}},
		},
		BusinessRules: []string{"deleted_at IS NULL"},
	}
	gen := &stubSQLGen{out: `{"sql":"SELECT COUNT(*) AS new_users FROM users WHERE bot_id = 101"}`}

	p1, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Đếm user mới",
		AllowedTables: []string{"users", "bots"},
		RequiredSlots: []string{"entity", "time_range"},
		DryRun:        true,
	}, snap, gen, nil, now)
	if err != nil || p1.Status != "needs_clarification" || len(p1.Clarifications) != 2 {
		t.Fatalf("expected clarification for 2 missing slots, got err=%v plan=%+v", err, p1)
	}

	ambigRunner := &multiStepRunner{
		lookupRows: []map[string]any{
			{"id": 101, "name": "Bot A - CSKH", "phone": "0901000111"},
			{"id": 102, "name": "Bot A - Sale", "phone": "0902000222"},
		},
	}
	p2, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Đếm user mới 7 ngày gần nhất",
		AllowedTables: []string{"users", "bots"},
		RequiredSlots: []string{"entity", "time_range"},
		EntityQuery:   "Bot A",
		EntityLookup:  &EntityLookupSpec{Table: "bots", IDColumn: "id", NameColumn: "name", MetaColumns: []string{"phone"}},
		DryRun:        true,
	}, snap, gen, ambigRunner, now)
	if err != nil || p2.Status != "needs_disambiguation" || len(p2.Candidates) != 2 {
		t.Fatalf("expected disambiguation with 2 candidates, got err=%v plan=%+v", err, p2)
	}

	execRunner := &multiStepRunner{execRows: []map[string]any{{"new_users": 42}}}
	p3, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Đếm user mới 7 ngày gần nhất",
		AllowedTables: []string{"users", "bots"},
		RequiredSlots: []string{"entity", "time_range"},
		EntityID:      "101",
		EntityQuery:   "Bot A - CSKH",
		DryRun:        false,
	}, snap, gen, execRunner, now)
	if err != nil || p3.Status != "executed" || p3.RowCount != 1 {
		t.Fatalf("expected executed plan with 1 row, got err=%v plan=%+v", err, p3)
	}
	if !strings.Contains(p3.HumanLogic, "2026-12-09") || !strings.Contains(p3.SQL, "SELECT COUNT(*)") {
		t.Fatalf("expected dual-view HumanLogic + SQL, got logic=%q sql=%q", p3.HumanLogic, p3.SQL)
	}
}

func TestReusableSQLReportTemplateSafetyAndReuse(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 30, 0, 0, time.FixedZone("ICT", 7*3600))
	reg := NewSQLTemplateRegistry()
	tpl := SQLReportTemplate{
		ID:                 "count_new_users_by_bot",
		Name:               "Count new users by bot",
		HumanLogicTemplate: "Đếm user mới bot {{bot_id}} từ {{from_date}} đến {{to_date}}",
		SQLTemplate:        "SELECT COUNT(*) AS new_users FROM users WHERE bot_id = {{bot_id}} AND created_at >= '{{from_date}}' AND created_at <= '{{to_date}}'",
		AllowedTables:      []string{"users"},
		Parameters: []SQLTemplateParam{
			{Name: "bot_id", Type: "int", Required: true},
			{Name: "from_date", Type: "date", Required: true},
			{Name: "to_date", Type: "date", Required: true},
		},
	}
	if err := reg.Save("tenant-a", tpl); err != nil {
		t.Fatalf("Save template: %v", err)
	}
	got, ok := reg.Get("tenant-a", "count_new_users_by_bot")
	if !ok {
		t.Fatalf("expected saved template")
	}

	sqlStr, logicStr, err := RenderTemplateSQL(got, map[string]string{
		"bot_id":    "202",
		"time_text": "30 ngày gần nhất",
	}, now)
	if err != nil {
		t.Fatalf("RenderTemplateSQL: %v", err)
	}
	if !strings.Contains(sqlStr, "bot_id = 202") || !strings.Contains(logicStr, "2026-11-16") {
		t.Fatalf("unexpected rendered template: sql=%s logic=%s", sqlStr, logicStr)
	}

	if _, _, err := RenderTemplateSQL(got, map[string]string{
		"bot_id":    "202; DROP TABLE users",
		"from_date": "2026-12-01",
		"to_date":   "2026-12-16",
	}, now); !errors.Is(err, ErrUnsafeTemplateValue) {
		t.Fatalf("expected ErrUnsafeTemplateValue on SQLi attempt, got %v", err)
	}
}

func TestEstimateSQLRequestCostUSDExactBigRat(t *testing.T) {
	cost, ok := EstimateSQLRequestCostUSD(1200, 150, "0.15", "0.60")
	if !ok {
		t.Fatal("expected exact big.Rat cost calculation to succeed")
	}
	if cost != "0.000270" {
		t.Fatalf("expected 0.000270, got %s", cost)
	}
	if !WithinUnitCostCeiling(cost) {
		t.Fatalf("expected %s to be under %s ceiling", cost, UnitCostCeilingUSD)
	}
	if WithinUnitCostCeiling("0.002500") {
		t.Fatal("expected 0.002500 to exceed ceiling")
	}
}
