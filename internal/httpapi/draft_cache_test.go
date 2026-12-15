package httpapi

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/runtime"
)

func TestMergeDraftPackFilesInheritsLiveWhenPartial(t *testing.T) {
	temp := 0.2
	draft := overlay.ConfigBundle{
		Instructions: "new prompt",
		Temperature:  &temp,
	}
	livePacks := map[string]string{"pack.yaml": "tenant: demo"}
	merged := mergeDraftPackFiles(draft, livePacks)
	if merged.Instructions != "new prompt" {
		t.Fatalf("expected draft instructions preserved, got %q", merged.Instructions)
	}
	if merged.Temperature == nil || *merged.Temperature != 0.2 {
		t.Fatalf("expected draft temperature preserved, got %v", merged.Temperature)
	}
	if merged.PackFiles["pack.yaml"] != "tenant: demo" {
		t.Fatalf("expected live pack_files inherited, got %v", merged.PackFiles)
	}
	merged.PackFiles["pack.yaml"] = "mutated"
	if livePacks["pack.yaml"] != "tenant: demo" {
		t.Fatalf("expected live pack_files map to remain unmutated")
	}
}

func TestDraftAppCacheCoalescesAndInvalidates(t *testing.T) {
	c := newDraftAppCache()
	tid := contracts.TenantID("t-opt")
	ts1 := time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

	var compiles atomic.Int32
	stub1 := &runtime.App{}
	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			got, err := c.GetOrCompile(tid, ts1, func() (*runtime.App, error) {
				compiles.Add(1)
				time.Sleep(15 * time.Millisecond)
				return stub1, nil
			})
			if err != nil || got != stub1 {
				t.Errorf("unexpected compile result: got=%v err=%v", got, err)
			}
		}()
	}
	wg.Wait()
	if compiles.Load() != 1 {
		t.Fatalf("expected singleflight to compile once, got %d", compiles.Load())
	}

	got, err := c.GetOrCompile(tid, ts1, func() (*runtime.App, error) {
		compiles.Add(1)
		return &runtime.App{}, nil
	})
	if err != nil || got != stub1 || compiles.Load() != 1 {
		t.Fatalf("expected warm cache hit without recompile, compiles=%d", compiles.Load())
	}

	c.Invalidate(tid)
	stub2 := &runtime.App{}
	got, err = c.GetOrCompile(tid, ts1, func() (*runtime.App, error) {
		compiles.Add(1)
		return stub2, nil
	})
	if err != nil || got != stub2 || compiles.Load() != 2 {
		t.Fatalf("expected recompile after invalidate, compiles=%d", compiles.Load())
	}
}
