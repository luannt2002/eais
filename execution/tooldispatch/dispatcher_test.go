package tooldispatch

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
)

func TestParallelToolDispatcherAndSelfCorrectionFeedback(t *testing.T) {
	d := NewParallelToolDispatcher(2)
	d.Register("lookup", RegisteredTool{
		Validate: func(args map[string]any) error {
			if _, ok := args["sku"]; !ok {
				return errors.New("missing required field sku")
			}
			return nil
		},
		Handler: func(_ context.Context, args map[string]any) (any, error) {
			return "price:" + args["sku"].(string), nil
		},
	})

	res := d.Dispatch(context.Background(), []ToolCallRequest{
		{CallID: "c1", ToolName: "lookup", Arguments: `{“sku”: “WB1”,}`},
		{CallID: "c2", ToolName: "lookup", Arguments: `{}`},
		{CallID: "c3", ToolName: "unknown", Arguments: `{}`},
	}, 0)

	if len(res) != 3 || res[0].Err != nil || res[0].Output != "price:WB1" {
		t.Fatalf("expected c1 repaired & succeeded, got %+v", res[0])
	}
	if !res[1].Retriable || res[1].CorrectionFeedback == "" {
		t.Fatalf("expected c2 retriable correction feedback, got %+v", res[1])
	}
	if !res[2].Retriable || res[2].CorrectionFeedback == "" {
		t.Fatalf("expected c3 unknown tool feedback, got %+v", res[2])
	}
}

func TestDispatcherSingleCallAndCanceledContext(t *testing.T) {
	d := NewParallelToolDispatcher(1)
	called := false
	d.Register("ping", RegisteredTool{
		Handler: func(_ context.Context, _ map[string]any) (any, error) {
			called = true
			return "pong", nil
		},
	})

	if got := d.Dispatch(context.Background(), nil, 0); got != nil {
		t.Fatalf("expected nil for empty calls, got %+v", got)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res := d.Dispatch(ctx, []ToolCallRequest{{CallID: "c1", ToolName: "ping", Arguments: `{}`}}, 0)
	if len(res) != 1 || !errors.Is(res[0].Err, context.Canceled) || called {
		t.Fatalf("expected canceled error without calling handler, got %+v (called=%v)", res, called)
	}
}

func TestDispatcherPanicRecoveryAndConcurrency(t *testing.T) {
	disp := NewParallelToolDispatcher(-1)
	disp.Register("boom", RegisteredTool{
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			panic("unexpected nil deref")
		},
	})
	disp.Register("ok", RegisteredTool{
		Handler: func(ctx context.Context, args map[string]any) (any, error) {
			return "done", nil
		},
	})

	results := disp.Dispatch(context.Background(), []ToolCallRequest{
		{CallID: "c1", ToolName: "boom", Arguments: `{}`},
		{CallID: "c2", ToolName: "ok", Arguments: `{}`},
		{CallID: "c3", ToolName: "missing", Arguments: `{}`},
	}, 0)

	if results[0].Err == nil || !strings.Contains(results[0].Err.Error(), "tool panic") || results[0].Retriable {
		t.Fatalf("expected recovered panic error on c1, got %+v", results[0])
	}
	if results[1].Err != nil || results[1].Output != "done" {
		t.Fatalf("expected ok tool to succeed despite sibling panic, got %+v", results[1])
	}
	if results[2].Err == nil {
		t.Fatalf("expected unknown tool error on c3, got %+v", results[2])
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			disp.Register("ok", RegisteredTool{
				Handler: func(ctx context.Context, args map[string]any) (any, error) { return "ok", nil },
			})
			_ = disp.Dispatch(context.Background(), []ToolCallRequest{{CallID: "x", ToolName: "ok", Arguments: `{}`}}, 0)
		}()
	}
	wg.Wait()
}
