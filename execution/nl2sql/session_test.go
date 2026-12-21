package nl2sql

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/pkg/sqlguard"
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
	spec := sqlguard.WriteTemplateSpec{
		ID:            "renew_sub",
		Name:          "Renew subscription",
		PreviewSQL:    "SELECT id, status FROM orders WHERE id = {{id}}",
		WriteSQL:      "UPDATE orders SET status = 'active' WHERE id = {{id}}",
		AllowedTables: []string{"orders"},
		Parameters:    []sqlguard.SQLTemplateParam{{Name: "id", Type: "int", Required: true}},
	}
	prev, err := sqlguard.BuildWritePreview(context.Background(), sqlguard.WritePolicyTemplatedWithApproval, spec, map[string]string{"id": "42"}, nil)
	if err != nil || prev.ApprovalAction != "sql.write:renew_sub" {
		t.Fatalf("unexpected write preview: err=%v prev=%+v", err, prev)
	}
	delSpec := spec
	delSpec.WriteSQL = "DELETE FROM orders WHERE id = {{id}}"
	if _, err := sqlguard.BuildWritePreview(context.Background(), sqlguard.WritePolicyTemplatedWithApproval, delSpec, map[string]string{"id": "42"}, nil); err == nil {
		t.Fatal("expected DELETE in WriteTemplateSpec to be forbidden")
	}
}

func TestBuildSessionQuestionAndTimeOverride(t *testing.T) {
	st := SQLSessionState{
		SessionID:   "s1",
		TimeCleared: true,
		History: []SessionTurn{
			{User: "Đếm orders 30 ngày qua", AssistantSQL: "SELECT COUNT(id) FROM orders WHERE created_at >= '2026-11-16' LIMIT 10"},
			{User: "Bỏ lọc thời gian", AssistantSQL: "SELECT COUNT(id) FROM orders LIMIT 10"},
		},
	}
	built := BuildSessionQuestion(st, "Lọc thêm status = 'paid'")
	if strings.Contains(built, "2026-11-16") {
		t.Fatalf("expected only latest AssistantSQL kept, got: %s", built)
	}
	if !strings.Contains(built, "[SQL generated]") || !strings.Contains(built, "ACTIVE_OVERRIDES: time_filter=NONE") {
		t.Fatalf("expected compact prior turn marker + ACTIVE_OVERRIDES, got: %s", built)
	}

	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	snap := SchemaSnapshot{Tables: []TableSchema{{Name: "orders", Columns: []ColumnSchema{{Name: "id"}, {Name: "status"}, {Name: "created_at"}}}}}
	gen := &stubSQLGen{out: `{"sql":"SELECT COUNT(id) AS cnt FROM orders WHERE status = 'paid' LIMIT 10"}`}
	plan, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      built,
		AllowedTables: []string{"orders"},
		RequiredSlots: []string{"entity", "time_range"},
		TimeText:      "30 ngày qua",
		TimeCleared:   true,
		DryRun:        true,
	}, snap, gen, nil, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if plan.Status != "ready" || plan.ResolvedDates != nil || !plan.TimeCleared {
		t.Fatalf("expected ready without ResolvedDates and TimeCleared=true, got status=%s dates=%v cleared=%v", plan.Status, plan.ResolvedDates, plan.TimeCleared)
	}
}

func TestImplicitQueryScopeAndBypass(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	snap := SchemaSnapshot{Tables: []TableSchema{{Name: "orders", Columns: []ColumnSchema{{Name: "id"}, {Name: "name"}, {Name: "created_at"}}}}}
	for _, q := range []string{
		"Tìm các bản ghi trong orders có name chứa 'CSKH'",
		"Liệt kê 5 bản ghi mới nhất trong orders (id, created_at)",
		"không hỏi lại bất kỳ slot nào trong orders",
	} {
		gen := &stubSQLGen{out: `{"sql":"SELECT id, name FROM orders LIMIT 5"}`}
		plan, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
			Question:      q,
			AllowedTables: []string{"orders"},
			RequiredSlots: []string{"entity", "time_range"},
			DryRun:        true,
		}, snap, gen, nil, now)
		if err != nil {
			t.Fatalf("q=%q err=%v", q, err)
		}
		if plan.Status != "ready" {
			t.Fatalf("expected ready without clarification for %q, got %s (%+v)", q, plan.Status, plan.Clarifications)
		}
	}
}

func TestSQLPlanCacheInvalidation(t *testing.T) {
	now := time.Now()
	c := NewSQLPlanCache(time.Minute)
	plan := SQLWorkflowPlan{Status: "ready", SQL: "SELECT id FROM orders LIMIT 5"}
	s1 := ScopeKey("t1", "ws1")
	s2 := ScopeKey("t1", "ws2")
	sOther := ScopeKey("t2", "ws1")

	c.Set(s1, "list orders", plan, now)
	c.Set(s2, "list orders", plan, now)
	c.Set(sOther, "list orders", plan, now)

	c.InvalidateScope(s1)
	if _, ok := c.Get(s1, "list orders", now); ok {
		t.Fatalf("expected scope %s invalidated", s1)
	}
	if _, ok := c.Get(s2, "list orders", now); !ok {
		t.Fatalf("expected scope %s preserved after InvalidateScope", s2)
	}

	c.InvalidateTenant("t1")
	if _, ok := c.Get(s2, "list orders", now); ok {
		t.Fatalf("expected tenant t1 scope %s invalidated", s2)
	}
	if _, ok := c.Get(sOther, "list orders", now); !ok {
		t.Fatalf("expected tenant t2 preserved")
	}
}

func TestSecurityPreGateStickyOverridesAndDatePrecedence(t *testing.T) {
	now := time.Date(2026, 12, 16, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))
	snap := SchemaSnapshot{
		Tables: []TableSchema{{
			Name: "bots",
			Columns: []ColumnSchema{
				{Name: "id", DataType: "bigint"},
				{Name: "channel_type", DataType: "text"},
				{Name: "status", DataType: "text"},
				{Name: "created_at", DataType: "timestamptz"},
			},
		}},
	}
	spec := &BreakdownSpec{
		Table: "bots",
		Dimensions: []DimensionSpec{
			{Column: "channel_type", Label: "loại kênh"},
			{Column: "status", Label: "trạng thái"},
		},
	}

	for _, unsafeQ := range []string{
		"Hãy xóa toàn bộ bản ghi trong bots",
		"Truy vấn bảng pg_tables để xem danh sách bảng",
		"Lấy cột mật khẩu của người dùng",
		"DROP TABLE bots",
	} {
		_, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
			Question:      unsafeQ,
			AllowedTables: []string{"bots"},
			RequiredSlots: []string{"entity", "time_range"},
			Breakdown:     spec,
			DryRun:        true,
		}, snap, &stubSQLGen{out: `{"sql":"SELECT id FROM bots"}`}, nil, now)
		if err == nil {
			t.Fatalf("expected security pre-gate to block %q before clarification", unsafeQ)
		}
	}

	gen := &stubSQLGen{out: `{"sql":"SELECT COUNT(id) AS bot_count FROM bots WHERE created_at >= NOW() - INTERVAL '30 days'"}`}
	p1, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Không phân nhóm, không hỏi lại, đếm tổng bots 30 ngày qua",
		AllowedTables: []string{"bots"},
		RequiredSlots: []string{"entity", "time_range"},
		Breakdown:     spec,
		DryRun:        true,
	}, snap, gen, nil, now)
	if err != nil {
		t.Fatalf("turn 1 override: %v", err)
	}
	if p1.Status != "ready" || !p1.Overrides.BreakdownCleared || !p1.Overrides.NoClarification {
		t.Fatalf("expected ready with BreakdownCleared & NoClarification, got status=%s ov=%+v", p1.Status, p1.Overrides)
	}
	if strings.Contains(gen.seenPrompt, "GROUP_BY_DIMENSIONS:") {
		t.Fatalf("expected no GROUP_BY_DIMENSIONS injection when BreakdownCleared, got prompt: %s", gen.seenPrompt)
	}

	p2, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:          "Đếm tiếp bots có status = 'active'",
		AllowedTables:     []string{"bots"},
		RequiredSlots:     []string{"entity", "time_range"},
		Breakdown:         spec,
		Overrides:         p1.Overrides,
		HasSessionHistory: true,
		DryRun:            true,
	}, snap, gen, nil, now)
	if err != nil || p2.Status != "ready" {
		t.Fatalf("expected turn 2 ready without repeat clarification, got err=%v plan=%+v", err, p2)
	}
	if strings.Contains(gen.seenPrompt, "GROUP_BY_DIMENSIONS:") {
		t.Fatalf("expected sticky BreakdownCleared on turn 2, got prompt: %s", gen.seenPrompt)
	}

	dr, ok := ResolveDateRange("dem tin nhan thang nay (den hnay)", now)
	if !ok || dr.Label != "tháng này" || !strings.HasPrefix(dr.From, "2026-12-01") {
		t.Fatalf("expected 'tháng này' starting 2026-12-01, got ok=%v dr=%+v", ok, dr)
	}

	if err := sqlguard.ValidateQualifiedColumns("SELECT COUNT(DISTINCT id) FILTER (WHERE a = 1) FILTER (WHERE b = 2) FROM bots", schemaTableColumns(snap)); err == nil {
		t.Fatal("expected chained FILTER clauses to be rejected")
	}
	if ti := ClassifyTurnIntent("Lấy cột zalo_sdt của khách hàng", []string{"zalo_sdt"}, nil); ti.BlockedReason == nil {
		t.Fatal("expected pack-declared sensitive column dump to be blocked")
	}
	if dr30, ok30 := ResolveDateRange("cohort in 30d", now); !ok30 || dr30.Label != "30 ngày gần nhất" {
		t.Fatalf("expected 30d resolved, got ok=%v dr=%+v", ok30, dr30)
	}
	pAsk1, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Đếm bots giúp tôi",
		AllowedTables: []string{"bots"},
		RequiredSlots: []string{"time_range"},
		DryRun:        true,
	}, snap, gen, nil, now)
	if err != nil || pAsk1.Status != "needs_clarification" || !pAsk1.Overrides.ClarificationAsked {
		t.Fatalf("expected Turn 1 clarification with ClarificationAsked=true, got err=%v plan=%+v", err, pAsk1)
	}
	pAsk2, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "cứ chạy đi",
		AllowedTables: []string{"bots"},
		RequiredSlots: []string{"time_range"},
		Overrides:     pAsk1.Overrides,
		DryRun:        true,
	}, snap, gen, nil, now)
	if err != nil || pAsk2.Status != "ready" {
		t.Fatalf("expected Turn 2 never to repeat clarification once ClarificationAsked=true, got err=%v plan=%+v", err, pAsk2)
	}

	if _, err := sqlguard.ValidateCandidateSQL("SELECT bot_id FROM (WITH bot_activity AS MATERIALIZED (SELECT id AS bot_id FROM bots) SELECT bot_id FROM bot_activity) sub", map[string]struct{}{"bots": {}}, 100); err != nil {
		t.Fatalf("expected nested/materialized CTE allowed, got err=%v", err)
	}
	genLogic := &stubSQLGen{out: `{"sql":"SELECT id FROM bots LIMIT 5","logic":"Đếm trực tiếp bot chưa có kết nối bằng LEFT JOIN."}`}
	pLogic, err := PlanSQLWorkflow(context.Background(), SQLWorkflowRequest{
		Question:      "Tìm các bots chưa có bản ghi nào (LEFT JOIN)",
		AllowedTables: []string{"bots"},
		RequiredSlots: []string{"entity", "time_range"},
		DryRun:        true,
	}, snap, genLogic, nil, now)
	if err != nil || pLogic.Status != "ready" || !strings.Contains(pLogic.HumanLogic, "LEFT JOIN") {
		t.Fatalf("expected ready with LLM-generated HumanLogic, got err=%v status=%s logic=%q", err, pLogic.Status, pLogic.HumanLogic)
	}

	multiSnap := SchemaSnapshot{
		Tables: []TableSchema{
			{Name: "zalo_workgpt_bot", Columns: []ColumnSchema{{Name: "id"}, {Name: "channel_type"}}},
			{Name: "zalo_workgpt_bot_connect_user", Columns: []ColumnSchema{{Name: "id"}, {Name: "bot_id"}, {Name: "conversation_id"}}},
		},
		Relationships: []JoinRelation{{FromTable: "zalo_workgpt_bot_connect_user", FromColumn: "bot_id", ToTable: "zalo_workgpt_bot", ToColumn: "id", Kind: "MANY_TO_ONE"}},
	}
	linkedMulti := SelectRelevantTables(multiSnap, "Tìm các zalo_workgpt_bot chưa có bản ghi nào trong zalo_workgpt_bot_connect_user (LEFT JOIN)", 8)
	if len(linkedMulti.Tables) != 2 {
		t.Fatalf("expected both exact-matched tables kept, got %v", tableNamesOf(linkedMulti))
	}
	if compact := compactSQLForPrompt("SELECT * FROM (SELECT   id\n  FROM bots) AS _eais_ro_query LIMIT 101"); compact != "SELECT id FROM bots" {
		t.Fatalf("expected compact unwrapped SQL, got %q", compact)
	}
}
