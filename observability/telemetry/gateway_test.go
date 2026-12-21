package telemetry

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
)

type stubGateway struct {
	draft contracts.Draft
	err   error
}

func (s stubGateway) Generate(context.Context, models.Request) (contracts.Draft, error) {
	return s.draft, s.err
}

func TestGatewayRecordsProviderUsageAndTaskTag(t *testing.T) {
	rec := New("r", "m", "h", func(s string) string { return s })
	g := Gateway{Inner: stubGateway{draft: contracts.Draft{Text: "ok", Usage: contracts.Usage{InputTokens: 100, OutputTokens: 20, CacheRead: 30}}}, Rec: rec}
	if _, err := g.Generate(WithTask(context.Background(), "T1"), models.Request{Question: "q"}); err != nil {
		t.Fatal(err)
	}
	raw, _ := rec.Export()
	var l Log
	if err := json.Unmarshal(raw, &l); err != nil {
		t.Fatal(err)
	}
	c := l.Tasks[0].Calls[0]
	if l.Tasks[0].TaskID != "T1" || c.InputTokens != 100 || c.OutputTokens != 20 || c.CachedInputTokens != 30 || c.UsageSource != UsageProvider {
		t.Fatalf("%+v", l.Tasks[0])
	}
}

func TestGatewayMarksEstimatedAndRecordsErrors(t *testing.T) {
	rec := New("r", "m", "h", func(s string) string { return s })
	g := Gateway{Inner: stubGateway{err: errors.New("boom")}, Rec: rec}
	if _, err := g.Generate(context.Background(), models.Request{Question: strings.Repeat("a", 40)}); err == nil {
		t.Fatal("lỗi phải được trả lại nguyên")
	}
	raw, _ := rec.Export()
	var l Log
	json.Unmarshal(raw, &l)
	c := l.Tasks[0].Calls[0]
	if l.Tasks[0].TaskID != UntaggedTask || c.UsageSource != UsageEstimated || c.InputTokens != 10 {
		t.Fatalf("lần gọi lỗi vẫn phải ghi và đánh dấu estimated: %+v", l.Tasks[0])
	}
}

func TestGatewayConcurrentTasksDoNotMix(t *testing.T) {
	rec := New("r", "m", "h", func(s string) string { return s })
	g := Gateway{Inner: stubGateway{draft: contracts.Draft{Usage: contracts.Usage{InputTokens: 1, OutputTokens: 1}}}, Rec: rec}
	var wg sync.WaitGroup
	for i := 0; i < 40; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			id := "T1"
			if i%2 == 0 {
				id = "T2"
			}
			g.Generate(WithTask(context.Background(), id), models.Request{Question: "q"})
		}(i)
	}
	wg.Wait()
	raw, _ := rec.Export()
	var l Log
	json.Unmarshal(raw, &l)
	for _, tk := range l.Tasks {
		if tk.Totals.Calls != 20 {
			t.Fatalf("task %s có %d call, want 20", tk.TaskID, tk.Totals.Calls)
		}
	}
}
