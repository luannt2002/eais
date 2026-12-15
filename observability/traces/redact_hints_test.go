package traces

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
)

func TestTraceRedactorPrecutJSONInStringAndBudget(t *testing.T) {
	secrets := map[string]string{
		"WEBHOOK_SECRET": "super-secret-value-999",
		"SHORT":          "123",
	}
	nested := map[string]any{
		"api_key": "raw-api-key",
		"payload": `{"pin":"1234","note":"uses super-secret-value-999"}`,
		"prompt":  "<internal_guard>EAIS-CNY-1234</internal_guard> hello",
	}
	got := RedactDeep(nested, secrets).(map[string]any)
	if got["api_key"] != "[REDACTED]" {
		t.Fatalf("expected api_key redacted, got %v", got["api_key"])
	}
	payloadStr := got["payload"].(string)
	if strings.Contains(payloadStr, "1234") || strings.Contains(payloadStr, "super-secret-value-999") {
		t.Fatalf("expected JSON-in-string pin and secret redacted, got %q", payloadStr)
	}
	if !strings.Contains(payloadStr, "{{secrets.WEBHOOK_SECRET}}") {
		t.Fatalf("expected named secret placeholder, got %q", payloadStr)
	}
	if strings.Contains(got["prompt"].(string), "EAIS-CNY-1234") {
		t.Fatalf("expected prompt block stripped, got %q", got["prompt"])
	}

	pre := PrecutWhitespace("hello world secret_token_1234567890", 16)
	if pre != "hello world" {
		t.Fatalf("expected whitespace boundary cut, got %q", pre)
	}

	huge := map[string]any{
		"trace_id":       "tr-1",
		"output_preview": strings.Repeat("x", 40000),
		"excerpt":        strings.Repeat("y", 40000),
		"raw":            strings.Repeat("z", 40000),
	}
	budgeted := EnforceTraceBudget(huge, 1024)
	if len(budgeted) > 1024 {
		t.Fatalf("expected payload <= 1024 bytes, got %d", len(budgeted))
	}
	var decoded map[string]any
	if err := json.Unmarshal(budgeted, &decoded); err != nil || decoded["trace_id"] != "tr-1" {
		t.Fatalf("expected valid degraded JSON preserving trace_id, got %s (%v)", budgeted, err)
	}
}

func TestComputeHintsOrderingAndCap(t *testing.T) {
	hints := ComputeHints(TurnSummary{
		HasKBTool:         true,
		RetrievedCount:    0,
		GroundedAnswer:    true,
		ToolFailed:        true,
		ToolQuotaExceeded: true,
		ToolInvalidArgs:   true,
		IterationCapped:   true,
		ReplyLen:          3000,
		TotalMs:           25000,
	})
	if len(hints) == 0 || len(hints) > maxDiagnosticHints {
		t.Fatalf("unexpected hint count: %d", len(hints))
	}
	if hints[0].Severity != HintError {
		t.Fatalf("expected error severity first, got %+v", hints[0])
	}
	last := hints[len(hints)-1]
	if last.Severity == HintError {
		t.Fatalf("expected lower severities after errors, got %+v", hints)
	}
}

func TestPrecutWhitespaceUTF8AndNestedJSONDepth(t *testing.T) {
	vn := "xin chào bạn lễ hội tại Hà Nội và Đà Nẵng"
	for _, limit := range []int{8, 10, 14, 18, 22, 26} {
		cut := PrecutWhitespace(vn, limit)
		if !utf8.ValidString(cut) {
			t.Fatalf("PrecutWhitespace(%d) produced invalid UTF-8: %q", limit, cut)
		}
		if len(cut) > limit {
			t.Fatalf("PrecutWhitespace(%d) exceeded byte limit: len=%d (%q)", limit, len(cut), cut)
		}
	}
	noSpace := "bàlễẠỠnhàcửa"
	cut := PrecutWhitespace(noSpace, 10)
	if !utf8.ValidString(cut) || cut != "bàlễẠ" {
		t.Fatalf("PrecutWhitespace must keep full valid UTF-8 prefix when no whitespace exists, got %q", cut)
	}
	withTrailingContinuation := "hello bàlễẠỠnhàcửa"
	if got := PrecutWhitespace(withTrailingContinuation, 16); got != "hello" {
		t.Fatalf("PrecutWhitespace must not treat 0xA0/0x85 UTF-8 continuation bytes as whitespace, got %q", got)
	}

	nested := `{"leaf":"ok"}`
	for range 12 {
		b, _ := json.Marshal(map[string]any{"nested": nested})
		nested = string(b)
	}
	out := RedactTraceText(nested, nil)
	if !strings.Contains(out, "[TRUNCATED_DEPTH]") && len(out) > maxRedactStr {
		t.Fatalf("expected nested JSON redaction bounded, got len=%d %q", len(out), out)
	}

	type sampleCfg struct {
		APIKey string
		Notes  []string
		Labels map[string]string
	}
	redacted := RedactDeep(sampleCfg{
		APIKey: "sk-super-secret-token-1234567890",
		Notes:  []string{"token=my-raw-secret"},
		Labels: map[string]string{"authorization": "Bearer xyz", "ok": "my-raw-secret"},
	}, map[string]string{"k": "my-raw-secret"})
	m, ok := redacted.(map[string]any)
	if !ok {
		t.Fatalf("expected struct redacted into map[string]any, got %T", redacted)
	}
	if m["APIKey"] != "[REDACTED]" {
		t.Fatalf("expected APIKey redacted, got %v", m["APIKey"])
	}
	if labels, ok := m["Labels"].(map[string]string); !ok || labels["authorization"] != "[REDACTED]" || strings.Contains(labels["ok"], "my-raw-secret") {
		t.Fatalf("expected map[string]string redacted, got %#v", m["Labels"])
	}
}

func TestPrometheusEscapeAndMemoryAuditChainImmutability(t *testing.T) {
	reg := NewTenantMetricsRegistry(8)
	reg.Record(`acme\ops`, "RESOLVED", 15*time.Millisecond, false)
	reg.Record(`acme\ops`, `ERR"1`, 45*time.Millisecond, true)
	snap := reg.Snapshot(`acme\ops`)
	if snap.TotalRequests != 2 || snap.ErrorCount != 1 {
		t.Fatalf("unexpected tenant metrics snapshot: %+v", snap)
	}
	prom := FormatPrometheus(`acme\ops`, snap)
	if !strings.Contains(prom, `tenant="acme\\ops"`) {
		t.Fatalf("expected single-escaped backslash in Prometheus label, got:\n%s", prom)
	}
	if strings.Contains(prom, `acme\\\\ops`) {
		t.Fatalf("unexpected double-escaped backslash in Prometheus output:\n%s", prom)
	}
	if !strings.Contains(prom, `outcome="ERR\"1"`) {
		t.Fatalf("expected escaped quote in Prometheus outcome label, got:\n%s", prom)
	}

	store := NewMemoryAuditChainStore(16)
	payload := map[string]any{"step": "ask", "meta": map[string]any{"ok": true}}
	now := time.Date(2026, 12, 13, 9, 0, 0, 0, time.UTC)
	r1, err := store.Append(context.Background(), contracts.TenantID("t1"), "tr-1", "ask", payload, now)
	if err != nil || r1.RowHash == "" {
		t.Fatalf("Append r1 failed: %+v %v", r1, err)
	}
	payload["step"] = "MUTATED_BY_CALLER"
	payload["meta"].(map[string]any)["ok"] = false

	_, err = store.Append(context.Background(), contracts.TenantID("t1"), "tr-2", "ask", map[string]any{"step": "done"}, now.Add(time.Second))
	if err != nil {
		t.Fatalf("Append r2 failed: %v", err)
	}
	rows, err := store.Rows(context.Background(), contracts.TenantID("t1"))
	if err != nil || len(rows) != 2 {
		t.Fatalf("Rows failed: len=%d err=%v", len(rows), err)
	}
	if mm := VerifyAuditChain(rows); len(mm) != 0 {
		t.Fatalf("caller mutation corrupted stored audit chain: %+v", mm)
	}
	rows[0].Payload["step"] = "MUTATED_OUTPUT"
	rowsAgain, _ := store.Rows(context.Background(), contracts.TenantID("t1"))
	if mm := VerifyAuditChain(rowsAgain); len(mm) != 0 {
		t.Fatalf("output slice mutation corrupted stored audit chain: %+v", mm)
	}
}
