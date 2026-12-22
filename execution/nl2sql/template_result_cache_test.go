package nl2sql

import (
	"fmt"
	"sync"
	"testing"
	"time"
)

func TestTemplateResultCacheHitIsolationTTLAndInvalidation(t *testing.T) {
	c := NewTemplateResultCache(0)
	base := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	kHN := TemplateResultKey{
		TenantID:    "t1",
		WorkspaceID: "ws1",
		RowScope:    map[string]string{"orders.branch_id": "HN"},
		TemplateID:  "tpl_revenue",
		Params:      map[string]string{"time_text": "Doanh thu hôm nay"},
	}
	c.Set(kHN, "Doanh thu HN: 100tr", base)

	kHNNorm := TemplateResultKey{
		TenantID:    "t1",
		WorkspaceID: "ws1",
		RowScope:    map[string]string{"orders.branch_id": "HN"},
		TemplateID:  "tpl_revenue",
		Params:      map[string]string{"time_text": "  doanh   thu  hôm nay "},
	}
	if got, ok := c.Get(kHNNorm, base.Add(30*time.Second)); !ok || got != "Doanh thu HN: 100tr" {
		t.Fatalf("expected cache hit with normalized params, got ok=%v val=%q", ok, got)
	}

	kHCM := TemplateResultKey{
		TenantID:    "t1",
		WorkspaceID: "ws1",
		RowScope:    map[string]string{"orders.branch_id": "HCM"},
		TemplateID:  "tpl_revenue",
		Params:      map[string]string{"time_text": "Doanh thu hôm nay"},
	}
	if _, ok := c.Get(kHCM, base.Add(10*time.Second)); ok {
		t.Fatal("must never share cache across different row_scope values")
	}

	kOtherWS := TemplateResultKey{
		TenantID:    "t1",
		WorkspaceID: "ws2",
		RowScope:    map[string]string{"orders.branch_id": "HN"},
		TemplateID:  "tpl_revenue",
		Params:      map[string]string{"time_text": "Doanh thu hôm nay"},
	}
	if _, ok := c.Get(kOtherWS, base.Add(10*time.Second)); ok {
		t.Fatal("must never share cache across different workspaces")
	}

	if _, ok := c.Get(kHN, base.Add(DefaultTemplateResultTTL+time.Second)); ok {
		t.Fatal("expected cache entry to expire after default 60s TTL")
	}

	c.Set(kHN, "Doanh thu HN: 120tr", base)
	c.Set(kOtherWS, "Doanh thu WS2: 50tr", base)
	c.InvalidateScope(ScopeKey("t1", "ws1"))
	if _, ok := c.Get(kHN, base.Add(time.Second)); ok {
		t.Fatal("expected ws1 entry evicted after InvalidateScope")
	}
	if _, ok := c.Get(kOtherWS, base.Add(time.Second)); !ok {
		t.Fatal("expected ws2 entry preserved after ws1 InvalidateScope")
	}

	c.InvalidateTenant("t1")
	if _, ok := c.Get(kOtherWS, base.Add(time.Second)); ok {
		t.Fatal("expected all t1 entries evicted after InvalidateTenant")
	}
}

func TestTemplateResultCacheConcurrentAccess(t *testing.T) {
	c := NewTemplateResultCache(time.Minute)
	base := time.Now()
	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			k := TemplateResultKey{
				TenantID:    "t1",
				WorkspaceID: "ws1",
				RowScope:    map[string]string{"branch_id": fmt.Sprintf("B%d", id%4)},
				TemplateID:  "tpl_orders",
				Params:      map[string]string{"time_text": "hôm nay"},
			}
			for j := 0; j < 50; j++ {
				c.Set(k, fmt.Sprintf("ans-%d-%d", id, j), base)
				_, _ = c.Get(k, base.Add(time.Second))
				if j%15 == 0 {
					c.InvalidateTenant("t1")
				}
			}
		}(i)
	}
	wg.Wait()
}
