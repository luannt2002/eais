package telemetry

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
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

type stubTelemetryGateway struct {
	draft contracts.Draft
}

func (s stubTelemetryGateway) Generate(_ context.Context, _ models.Request) (contracts.Draft, error) {
	return s.draft, nil
}

func TestSetPlanSubtasksAndGatewayEvidenceRecording(t *testing.T) {
	r := New("run2", "m", "api.example.com", scrubKey)
	r.SetTask("T2", time.Now())
	r.SetPlan([]byte(`{"step":"sql"}`))
	r.SetPlan([]byte(`{invalid-json`))
	r.SetSubtasks([]Subtask{{ID: "s1", Status: "done"}})

	gw := Gateway{
		Inner: stubTelemetryGateway{
			draft: contracts.Draft{
				Text:  "answer text",
				Usage: contracts.Usage{InputTokens: 120, OutputTokens: 30, CacheRead: 20},
			},
		},
		Rec: r,
	}
	ctx := WithTask(context.Background(), "T2")
	d, err := gw.Generate(ctx, models.Request{
		Question: "what is total?",
		Evidence: []contracts.Evidence{{Text: "row1"}, {Text: "row2"}},
	})
	if err != nil || d.Text != "answer text" {
		t.Fatalf("Gateway.Generate failed: d=%+v err=%v", d, err)
	}
	if TaskFrom(context.Background()) != UntaggedTask {
		t.Fatalf("expected UntaggedTask for empty context")
	}

	raw, err := r.Export()
	if err != nil {
		t.Fatalf("Export: %v", err)
	}
	var l Log
	if err := json.Unmarshal(raw, &l); err != nil {
		t.Fatalf("Unmarshal: %v", err)
	}
	if len(l.Tasks) != 1 || string(l.Tasks[0].Plan) != `{"step":"sql"}` || len(l.Tasks[0].Subtasks) != 1 || len(l.Tasks[0].Calls) != 1 {
		t.Fatalf("unexpected exported task: %+v", l.Tasks)
	}
	if l.Tasks[0].Calls[0].Agent != "answer" || l.Tasks[0].Calls[0].CachedInputTokens != 20 {
		t.Fatalf("unexpected call record: %+v", l.Tasks[0].Calls[0])
	}
}
