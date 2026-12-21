package telemetry

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func scrubKey(s string) string { return strings.ReplaceAll(s, "sk-or-v1-SECRET", "[SECRET ĐÃ CHE]") }

func TestRecordAndTotals(t *testing.T) {
	r := New("run1", "m", "api.example.com", scrubKey)
	t0 := time.Now()
	r.SetTask("T1", t0)
	c1 := r.RecordCall(1, "planner", "S1", "plan", Usage{Reported: true, InputTokens: 640, CachedInputTokens: 100, OutputTokens: 180}, "", "", nil, time.Second)
	r.RecordCall(1, "planner", "S1", "plan", Usage{}, strings.Repeat("a", 40), strings.Repeat("b", 8), &c1, time.Second)
	r.Finish("T1", t0.Add(8*time.Second))
	raw, err := r.Export()
	if err != nil {
		t.Fatal(err)
	}
	var l Log
	if err := json.Unmarshal(raw, &l); err != nil {
		t.Fatal(err)
	}
	tk := l.Tasks[0]
	if tk.Totals.Calls != 2 || tk.Totals.InputTokens != 650 || tk.Totals.OutputTokens != 182 || tk.Totals.TotalTokens != 832 {
		t.Fatalf("totals sai: %+v", tk.Totals)
	}
	if tk.Calls[0].UsageSource != UsageProvider || tk.Calls[1].UsageSource != UsageEstimated {
		t.Fatal("usage_source sai")
	}
	if tk.Calls[1].RetryOf == nil || *tk.Calls[1].RetryOf != "c1" {
		t.Fatal("retry_of phải ghi lại")
	}
	if tk.DurationMS != 8000 {
		t.Fatalf("duration %d", tk.DurationMS)
	}

	for _, f := range []string{`"call_id"`, `"cached_input_tokens"`, `"usage_source"`, `"retry_of"`, `"latency_ms"`, `"provider_host"`, `"total_tokens"`} {
		if !strings.Contains(string(raw), f) {
			t.Errorf("thiếu trường %s", f)
		}
	}
}

func TestExportScrubsSecrets(t *testing.T) {
	r := New("run", "m", "api.example.com", scrubKey)
	r.SetTask("T1", time.Now())
	r.RecordCall(1, "a", "S1", "leak sk-or-v1-SECRET", Usage{Reported: true}, "", "", nil, 0)
	raw, err := r.Export()
	if err != nil || strings.Contains(string(raw), "sk-or-v1-SECRET") {
		t.Fatalf("lộ secret: %s %v", raw, err)
	}
}

func TestExportRefusesWithoutScrubber(t *testing.T) {
	if _, err := New("r", "m", "h", nil).Export(); err != ErrNoScrubber {
		t.Fatal("phải từ chối khi thiếu scrubber")
	}
}
