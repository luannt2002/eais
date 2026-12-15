package traces

import (
	"errors"
	"github.com/luannt2002/eais/core/contracts"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

func renderTurn(route contracts.RouteKind, outcome contracts.Outcome, verdict string, pass bool, action contracts.Action) Turn {
	d := Decision{
		TraceID: "t-render", Tenant: "tenant-x", Principal: "u-1", Kind: "user", Roles: []string{"director"},
		Now:         time.Date(2026, 10, 20, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600)),
		PackVersion: "pack-1", CodeVersion: "rev-1", DataVersion: "data-1", Question: "EX-03 hôm qua cấp bao nhiêu lít?",
		Normalized: []string{"date:hôm qua=2026-10-19"}, Entities: []string{"EX-03"}, Intent: "fuel_issued", Slots: []string{"entity=EX-03"},
		Route: string(route), Outcome: string(outcome), Evidence: []string{"E1"}, Verdict: verdict, Answer: "3.850 L",
	}
	plan := contracts.RoutePlan{Route: route, Template: "metric_total", Reason: "ý định số liệu có đủ khe",
		Intent: contracts.Intent{Name: "fuel_issued", Confidence: 0.9, Rule: "từ khoá: cấp + dầu"}}
	resp := contracts.AskResponse{Answer: d.Answer, Outcome: outcome, Route: route, TraceID: "t-render",
		Verdict:   contracts.Verdict{Pass: pass, Action: action},
		Citations: []contracts.Citation{{EvidenceID: "E1", Source: contracts.SourceRef{SourceType: "warehouse_slip", Name: "Phiếu R-1"}}}}
	spans := []Span{{Name: "normalize", Ms: 1}, {Name: "resolve", Ms: 2}, {Name: "execute", Ms: 3}, {Name: "validate", Ms: 1}}
	return Turn{Decision: d, Spans: spans, TotalMs: 9, UnaccountedMs: 2, Plan: plan, Response: resp}
}

func row(t *testing.T, out, stage string) string {
	t.Helper()
	re := regexp.MustCompile(`(?m)^\d+\s+` + regexp.QuoteMeta(stage) + `\s.*$`)
	m := re.FindString(out)
	if m == "" {
		t.Fatalf("không có dòng bảng cho bước %s trong:\n%s", stage, out)
	}
	return m
}

func TestFormatTableLuotThang(t *testing.T) {
	rec := NewRecord(renderTurn(contracts.RouteSQLQuery, contracts.OutcomeResolved, "true|accept", true, contracts.ActionAccept))
	out := FormatTable(rec)
	last := -1
	for i := 0; i <= 10; i++ {
		stage := "S" + string(rune('0'+i))
		if i == 10 {
			stage = "S10"
		}
		idx := strings.Index(out, "\n"+row(t, out, stage))
		if idx <= last {
			t.Errorf("bước %s không đứng sau bước trước nó trong bảng", stage)
		}
		last = idx
		if strings.Contains(row(t, out, stage), MarkDeviant) || strings.Contains(row(t, out, stage), MarkError) {
			t.Errorf("lượt thẳng mà bước %s bị đánh dấu lệch / lỗi: %s", stage, row(t, out, stage))
		}
	}
	for _, want := range []string{"VẾT t-render", "tenant tenant-x", "câu hỏi: EX-03 hôm qua", "pack pack-1 · mã rev-1 · dữ liệu data-1", "Không có bước lệch."} {
		if !strings.Contains(out, want) {
			t.Errorf("thiếu %q trong bảng vết:\n%s", want, out)
		}
	}
	if strings.Contains(out, "BƯỚC LỆCH ĐẦU TIÊN") {
		t.Errorf("lượt thẳng mà có dòng BƯỚC LỆCH ĐẦU TIÊN:\n%s", out)
	}
	if FormatTable(rec) != out {
		t.Error("FormatTable không tất định: hai lần gọi cho hai chuỗi khác nhau")
	}
}

func TestFormatTableStepLech(t *testing.T) {
	tu := renderTurn(contracts.RouteClarification, contracts.OutcomeClarificationRequired, "true|clarify", true, contracts.ActionClarify)
	rec := NewRecord(tu)
	out := FormatTable(rec)
	if !strings.Contains(row(t, out, "S5"), MarkDeviant) {
		t.Errorf("S5 hỏi lại mà không có dấu %s: %s", MarkDeviant, row(t, out, "S5"))
	}
	if strings.Contains(row(t, out, "S2"), MarkDeviant) {
		t.Errorf("S2 thẳng mà có dấu %s: %s", MarkDeviant, row(t, out, "S2"))
	}
	if !strings.Contains(out, "BƯỚC LỆCH ĐẦU TIÊN: S5 route") {
		t.Errorf("dòng chốt không chỉ S5:\n%s", out)
	}
}

func TestFormatTablePhanQuyetHong(t *testing.T) {
	tu := renderTurn(contracts.RouteSQLQuery, contracts.OutcomeSystemFailure, "false|fallback|NUMBER_UNSUPPORTED", false, contracts.ActionFallback)
	tu.Response.Verdict.Violations = []contracts.Violation{{Validator: "bound", Code: "NUMBER_UNSUPPORTED", Severity: "high", Detail: "số 4000 không có bằng chứng"}}
	out := FormatTable(NewRecord(tu))
	if !strings.Contains(row(t, out, "S9"), MarkBadVerdict) {
		t.Errorf("S9 kiểm trượt mà thiếu dấu %q: %s", MarkBadVerdict, row(t, out, "S9"))
	}
	if strings.Contains(row(t, out, "S8"), MarkBadVerdict) || strings.Contains(row(t, out, "S10"), MarkBadVerdict) {
		t.Error("dấu PHÁN QUYẾT HỎNG lan sang bước khác S9")
	}
	if !strings.Contains(out, "BƯỚC LỆCH ĐẦU TIÊN: S9 validate") {
		t.Errorf("dòng chốt không chỉ S9:\n%s", out)
	}
	if !strings.Contains(out, "NUMBER_UNSUPPORTED") {
		t.Error("lý do kiểm trượt (mã vi phạm) không hiện trong chi tiết")
	}
}

func TestFormatTableLuotLoi(t *testing.T) {
	pr := contracts.Principal{ID: "u-1", TenantID: "tenant-x", Kind: contracts.PrincipalUser, Roles: []string{"director"}}
	rec := NewErrorRecord("t-loi", pr, "câu hỏi", time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC), Versions{Pack: "p", Code: "c", Data: "d"},
		contracts.Errorf(contracts.FaultInput, "text rỗng"))
	out := FormatTable(rec)
	if !strings.Contains(row(t, out, "S?"), MarkError) {
		t.Errorf("bước S? của lượt lỗi thiếu dấu %s: %s", MarkError, row(t, out, "S?"))
	}
	for _, want := range []string{MarkError + ": input: text rỗng", "BƯỚC LỆCH ĐẦU TIÊN: S? fault"} {
		if !strings.Contains(out, want) {
			t.Errorf("thiếu %q:\n%s", want, out)
		}
	}

	rec2 := NewErrorRecord("t-loi2", pr, "q", time.Now(), Versions{}, errors.New("dial postgres://u:hunter2pw@db:5432/x thất bại"))
	if out2 := FormatTable(rec2); strings.Contains(out2, "hunter2pw") || !strings.Contains(out2, "code") {
		t.Errorf("lỗi không nhãn: muốn nhãn code và mật khẩu bị che:\n%s", out2)
	}
}

func TestFormatTableWhitespace(t *testing.T) {
	out := FormatTable(NewRecord(renderTurn(contracts.RouteSQLQuery, contracts.OutcomeResolved, "true|accept", true, contracts.ActionAccept)))
	if !strings.Contains(row(t, out, "S2"), MarkGap) {
		t.Errorf("S2 chưa xuất lý do mà thiếu dấu %s: %s", MarkGap, row(t, out, "S2"))
	}
	if strings.Contains(row(t, out, "S0"), MarkGap) {
		t.Errorf("S0 có lý do thật mà bị gắn %s: %s", MarkGap, row(t, out, "S0"))
	}
	if !strings.Contains(out, NotRecorded) {
		t.Errorf("chi tiết không in rõ chỗ trống %q", NotRecorded)
	}
}

func TestAuditHashChainAndNonCascadingVerifier(t *testing.T) {
	t0 := time.Date(2026, 12, 11, 13, 0, 0, 0, time.UTC)
	r1 := AuditChainRow{ID: "1", TenantID: "t1", Action: "ask", Payload: map[string]any{"q": "a"}, CreatedAt: t0}
	r1.RowHash = ComputeAuditRowHash(r1)
	r2 := AuditChainRow{ID: "2", TenantID: "t1", Action: "ask", Payload: map[string]any{"q": "b"}, CreatedAt: t0.Add(time.Second), PrevHash: r1.RowHash}
	r2.RowHash = ComputeAuditRowHash(r2)
	r3 := AuditChainRow{ID: "3", TenantID: "t1", Action: "ask", Payload: map[string]any{"q": "c"}, CreatedAt: t0.Add(2 * time.Second), PrevHash: r2.RowHash}
	r3.RowHash = ComputeAuditRowHash(r3)

	if mm := VerifyAuditChain([]AuditChainRow{r1, r2, r3}); len(mm) != 0 {
		t.Fatalf("expected intact chain, got %+v", mm)
	}

	tampered := r2
	tampered.Payload = map[string]any{"q": "TAMPERED"}
	mm := VerifyAuditChain([]AuditChainRow{r1, tampered, r3})
	if len(mm) != 1 || mm[0].RowID != "2" || mm[0].Reason != "row_hash_mismatch" {
		t.Fatalf("expected single non-cascading mismatch on row 2, got %+v", mm)
	}
}

func TestMetricsAggregatorPercentilesAndErrorRate(t *testing.T) {
	agg := NewMetricsAggregator(10)
	for i := 1; i <= 10; i++ {
		agg.Record("RESOLVED", time.Duration(i*10)*time.Millisecond, i == 10)
	}
	snap := agg.Snapshot()
	if snap.TotalRequests != 10 || snap.ErrorCount != 1 {
		t.Fatalf("unexpected totals: %+v", snap)
	}
	if snap.ErrorRate < 0.099 || snap.ErrorRate > 0.101 {
		t.Fatalf("expected error_rate=0.1, got %.4f", snap.ErrorRate)
	}
	if snap.P50LatencyMs != 50 || snap.P95LatencyMs != 100 {
		t.Fatalf("expected P50=50ms P95=100ms, got P50=%.1f P95=%.1f", snap.P50LatencyMs, snap.P95LatencyMs)
	}
	if snap.ByOutcome["RESOLVED"] != 10 {
		t.Fatalf("expected RESOLVED=10, got %+v", snap.ByOutcome)
	}
}

func TestMetricsAggregatorRingBufferAndConcurrency(t *testing.T) {
	agg := NewMetricsAggregator(4)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				agg.Record("OUT_OF_SCOPE", 25*time.Millisecond, false)
			}
		}()
	}
	wg.Wait()
	snap := agg.Snapshot()
	if snap.TotalRequests != 160 || snap.P50LatencyMs != 25 || snap.P95LatencyMs != 25 {
		t.Fatalf("unexpected concurrent snapshot: %+v", snap)
	}
}

func TestTracesHardeningRedactLongPromptBlockAndAuditChain(t *testing.T) {
	longText := strings.Repeat("x", 3990) + "<internal_guard>CANARY-SECRET-XYZ</internal_guard> tail"
	redacted := RedactTraceText(longText, nil)
	if strings.Contains(redacted, "CANARY-SECRET-XYZ") || strings.Contains(redacted, "<internal_guard>") {
		t.Fatalf("RedactTraceText must strip <internal_guard> before truncation, got %q", redacted)
	}

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	r1 := AuditChainRow{ID: "1", TenantID: "t1", Action: "ask", Payload: map[string]any{"ok": true}, CreatedAt: now, PrevHash: ""}
	r1.RowHash = ComputeAuditRowHash(r1)
	r2 := AuditChainRow{ID: "2", TenantID: "t1", Action: "ask", Payload: map[string]any{"ok": true}, CreatedAt: now.Add(time.Second), PrevHash: r1.RowHash}
	r2.RowHash = ComputeAuditRowHash(r2)

	if mismatches := VerifyAuditChain([]AuditChainRow{r1, r2}); len(mismatches) != 0 {
		t.Fatalf("valid audit chain reported mismatches: %+v", mismatches)
	}
	r2Tampered := r2
	r2Tampered.Action = "tampered"
	if mismatches := VerifyAuditChain([]AuditChainRow{r1, r2Tampered}); len(mismatches) == 0 {
		t.Fatal("tampered audit chain must be detected")
	}
}
