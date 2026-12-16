package sqlguard

import (
	"context"
	"strings"
	"testing"
	"time"
)

type breakdownRunner struct{}

func (r breakdownRunner) QueryReadOnly(_ context.Context, _ string) ([]string, []map[string]any, error) {
	return []string{"channel_type", "status", "cnt"}, []map[string]any{
		{"channel_type": "zalo_oa", "status": "active", "cnt": 23},
		{"channel_type": "zalo_oa", "status": "dead", "cnt": 7},
		{"channel_type": "webchat", "status": "active", "cnt": 40},
		{"channel_type": "zalo_personal", "status": "active", "cnt": 25},
		{"channel_type": "zalo_personal", "status": "expired", "cnt": 5},
	}, nil
}

func TestMultiTurnBreakdownAndFollowUpSession(t *testing.T) {
	snap := SchemaSnapshot{
		Tables: []TableSchema{{
			Name: "channels",
			Columns: []ColumnSchema{
				{Name: "id", DataType: "bigint"},
				{Name: "channel_type", DataType: "text", EnumValues: map[string]string{"zalo_oa": "Zalo OA", "webchat": "Webchat", "zalo_personal": "Zalo Personal"}},
				{Name: "status", DataType: "text", EnumValues: map[string]string{"active": "hoạt động", "dead": "chết", "expired": "hết hạn"}},
			},
		}},
	}
	spec := &BreakdownSpec{
		Table: "channels",
		Label: "kênh kết nối",
		Dimensions: []DimensionSpec{
			{Column: "channel_type", Label: "loại kênh", Values: map[string]string{"zalo_oa": "Zalo OA", "webchat": "Webchat", "zalo_personal": "Zalo Personal"}},
			{Column: "status", Label: "trạng thái", Values: map[string]string{"active": "hoạt động", "dead": "chết", "expired": "hết hạn"}},
		},
	}

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	gen := &stubSQLGen{out: `{"sql":"SELECT channel_type, status, COUNT(*) AS cnt FROM channels GROUP BY channel_type, status"}`}

	p1, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		SessionID:     "sess-1",
		Question:      "Tôi có bao nhiêu kênh?",
		AllowedTables: []string{"channels"},
		Breakdown:     spec,
		DryRun:        true,
	}, snap, gen, nil, now)
	if err != nil {
		t.Fatalf("turn 1: %v", err)
	}
	if p1.Status != "needs_clarification" || len(p1.Clarifications) == 0 || p1.Clarifications[0].Slot != "breakdown_scope" {
		t.Fatalf("expected breakdown_scope clarification, got %+v", p1)
	}

	p2, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		SessionID:           "sess-1",
		Question:            "Tìm hết cho tôi, phân nhóm theo loại kênh và trạng thái",
		AllowedTables:       []string{"channels"},
		Breakdown:           spec,
		RequireConfirmation: true,
		DryRun:              false,
	}, snap, gen, breakdownRunner{}, now)
	if err != nil {
		t.Fatalf("turn 2: %v", err)
	}
	if p2.Status != "needs_confirmation" || p2.Confirmation == nil {
		t.Fatalf("expected needs_confirmation, got %+v", p2)
	}

	p3, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		SessionID:           "sess-1",
		Question:            "Tìm hết cho tôi, phân nhóm theo loại kênh và trạng thái",
		AllowedTables:       []string{"channels"},
		Breakdown:           spec,
		RequireConfirmation: true,
		Confirm:             true,
		DryRun:              false,
	}, snap, gen, breakdownRunner{}, now)
	if err != nil {
		t.Fatalf("turn 3: %v", err)
	}
	if p3.Status != "executed" || !strings.Contains(p3.SummaryText, "Tổng: 100") || !strings.Contains(p3.SummaryText, "zalo_oa (Zalo OA)") {
		t.Fatalf("expected executed breakdown summary with Tổng: 100, got status=%s summary=%q", p3.Status, p3.SummaryText)
	}
}

func TestGenericSlotSpecsRowScopeAndExtraRedaction(t *testing.T) {
	snap := SchemaSnapshot{
		Tables: []TableSchema{{Name: "orders", Columns: []ColumnSchema{{Name: "id", DataType: "bigint"}, {Name: "branch_id", DataType: "text"}}}},
	}
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	gen := &stubSQLGen{out: `{"sql":"SELECT id, branch_id FROM orders WHERE branch_id = 'HN'"}`}

	pClarify, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Xem đơn hàng",
		AllowedTables: []string{"orders"},
		RequiredSlots: []string{"branch_id"},
		SlotSpecs: []SlotSpec{{
			Slot:     "branch_id",
			Question: "Bạn muốn xem cho chi nhánh nào?",
			Options:  []string{"HN", "HCM"},
		}},
		DryRun: true,
	}, snap, gen, nil, now)
	if err != nil {
		t.Fatalf("slot clarify: %v", err)
	}
	if pClarify.Status != "needs_clarification" || len(pClarify.Clarifications) != 1 || pClarify.Clarifications[0].Slot != "branch_id" {
		t.Fatalf("expected custom branch_id clarification, got %+v", pClarify)
	}

	pScoped, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:         "Xem đơn hàng",
		AllowedTables:    []string{"orders"},
		RequiredSlots:    []string{"branch_id"},
		SlotSpecs:        []SlotSpec{{Slot: "branch_id", Question: "Chi nhánh?"}},
		Filters:          map[string]string{"branch_id": "HN"},
		RowScopeFilters:  map[string]string{"orders.branch_id": "HN"},
		SensitiveColumns: []string{"zalo_sdt"},
		DryRun:           false,
	}, snap, gen, &stubRunner{rows: []map[string]any{{"id": "1", "branch_id": "HN", "zalo_sdt": "0909"}}}, now)
	if err != nil {
		t.Fatalf("scoped run: %v", err)
	}
	if !strings.Contains(gen.seenPrompt, "MANDATORY_ROW_SCOPE: orders.branch_id = 'HN'") {
		t.Fatalf("expected MANDATORY_ROW_SCOPE in prompt, got: %s", gen.seenPrompt)
	}
	if _, leaked := pScoped.Rows[0]["zalo_sdt"]; leaked {
		t.Fatalf("expected custom sensitive column zalo_sdt stripped, got: %+v", pScoped.Rows[0])
	}
}

func TestSQLPlanCacheTeencodeAndWritePreview(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	if dr, ok := ResolveDateRange("dem don hnay", now); !ok || dr.Label != "hôm nay" {
		t.Fatalf("expected teencode hnay resolved, got ok=%v dr=%+v", ok, dr)
	}
	cache := NewSQLPlanCache(time.Minute)
	cache.Set("t1:ws1", "  Dem   User  ", SQLWorkflowPlan{Status: "ready", SQL: "SELECT 1"}, now)
	if got, ok := cache.Get("t1:ws1", "dem user", now.Add(10*time.Second)); !ok || got.SQL != "SELECT 1" {
		t.Fatalf("expected cache hit, got ok=%v plan=%+v", ok, got)
	}
	spec := WriteTemplateSpec{
		ID:            "renew_sub",
		Name:          "Renew subscription",
		PreviewSQL:    "SELECT id, status FROM orders WHERE id = {{id}}",
		WriteSQL:      "UPDATE orders SET status = 'active' WHERE id = {{id}}",
		AllowedTables: []string{"orders"},
		Parameters:    []SQLTemplateParam{{Name: "id", Type: "int", Required: true}},
	}
	prev, err := BuildWritePreview(context.Background(), WritePolicyTemplatedWithApproval, spec, map[string]string{"id": "42"}, nil)
	if err != nil || prev.ApprovalAction != "sql.write:renew_sub" {
		t.Fatalf("unexpected write preview: err=%v prev=%+v", err, prev)
	}
	delSpec := spec
	delSpec.WriteSQL = "DELETE FROM orders WHERE id = {{id}}"
	if _, err := BuildWritePreview(context.Background(), WritePolicyTemplatedWithApproval, delSpec, map[string]string{"id": "42"}, nil); err == nil {
		t.Fatal("expected DELETE in WriteTemplateSpec to be forbidden")
	}
}
