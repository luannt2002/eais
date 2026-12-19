package quota

import (
	"context"
	"sync"
	"testing"
	"time"
)

func TestMeterQuotaOverageAndRollback(t *testing.T) {
	m := NewMeter()
	m.SetWalletBalance("t1", 500)
	cfg := QuotaConfig{MonthlyQuota: 2, OveragePrice: 300}

	if d := m.Consume("t1", "2026-12", 2, cfg); !d.Allowed || d.OverageCharged != 0 {
		t.Fatalf("expected within quota, got %+v", d)
	}
	if d := m.Consume("t1", "2026-12", 1, cfg); !d.Allowed || d.OverageCharged != 300 || d.RemainingWall != 200 {
		t.Fatalf("expected overage charged from wallet, got %+v", d)
	}
	if d := m.Consume("t1", "2026-12", 1, cfg); d.Allowed || d.Used != 3 || m.BlockedCount("t1", "2026-12") != 1 {
		t.Fatalf("expected blocked with rolled-back usage when wallet insufficient, got %+v", d)
	}
}

func TestMessageCoalescerAndHistoryHelpers(t *testing.T) {
	c := NewMessageCoalescer(20 * time.Millisecond)
	var wg sync.WaitGroup
	results := make([]CoalesceResult, 3)
	msgs := []string{"hello", "hello", "need price"}
	for i, msg := range msgs {
		wg.Add(1)
		go func(idx int, text string) {
			defer wg.Done()
			res, err := c.Submit(context.Background(), "t1:u1", text)
			if err != nil {
				t.Errorf("Submit %d: %v", idx, err)
				return
			}
			results[idx] = res
		}(i, msg)
		time.Sleep(3 * time.Millisecond)
	}
	wg.Wait()

	nonCoalesced := 0
	var merged string
	for _, r := range results {
		if !r.Coalesced {
			nonCoalesced++
			merged = r.Merged
		}
	}
	if nonCoalesced != 1 || merged != "hello\nneed price" {
		t.Fatalf("expected 1 winner with deduped merged text, got winners=%d merged=%q", nonCoalesced, merged)
	}

	if got := TakeRecentHistory([]int{1, 2, 3}, 0); len(got) != 0 {
		t.Fatalf("TakeRecentHistory(limit=0) must return empty, got %v", got)
	}
	if got := TakeRecentHistory([]int{1, 2, 3}, 2); len(got) != 2 || got[0] != 2 || got[1] != 3 {
		t.Fatalf("unexpected recent history: %v", got)
	}
	reset := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	if WithinMemoryReset(reset, reset.Add(-time.Second)) || !WithinMemoryReset(reset, reset) {
		t.Fatal("unexpected WithinMemoryReset behavior")
	}
}

func TestQuotaHardeningCoalescerCancellationAndConcurrency(t *testing.T) {
	c := NewMessageCoalescer(30 * time.Millisecond)

	ctx1, cancel1 := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel1()
	ctx2, cancel2 := context.WithCancel(context.Background())

	var wg sync.WaitGroup
	var res1 CoalesceResult
	var err1 error
	wg.Add(1)
	go func() {
		defer wg.Done()
		res1, err1 = c.Submit(ctx1, "conv-1", "hello")
	}()

	time.Sleep(10 * time.Millisecond)
	var err2 error
	wg.Add(1)
	go func() {
		defer wg.Done()
		_, err2 = c.Submit(ctx2, "conv-1", "world")
	}()

	time.Sleep(5 * time.Millisecond)
	cancel2()
	wg.Wait()

	if err2 == nil {
		t.Fatal("expected canceled second waiter to return context error")
	}
	if err1 != nil || res1.Coalesced || res1.Merged != "hello\nworld" {
		t.Fatalf("first live waiter must receive merged message when last waiter cancels, got res=%+v err=%v", res1, err1)
	}

	m := NewMeter()
	m.SetWalletBalance("t1", 100)
	var mwg sync.WaitGroup
	for i := 0; i < 10; i++ {
		mwg.Add(1)
		go func() {
			defer mwg.Done()
			_ = m.Consume("t1", "2026-12", 2, QuotaConfig{MonthlyQuota: 5, OveragePrice: 10})
		}()
	}
	mwg.Wait()
	if m.BlockedCount("t1", "2026-12") == 0 {
		t.Fatal("expected some overage requests to be blocked once wallet is exhausted")
	}

	if got := TakeRecentHistory([]int{1, 2, 3, 4}, 2); len(got) != 2 || got[0] != 3 || got[1] != 4 {
		t.Fatalf("TakeRecentHistory unexpected: %v", got)
	}
	if got := TakeRecentHistory([]int{1, 2}, 0); got != nil {
		t.Fatalf("TakeRecentHistory(0) should be nil, got %v", got)
	}
}

func TestMeterConsumePreventsInt64OverflowBypass(t *testing.T) {
	m := NewMeter()
	m.SetWalletBalance("t1", 100)
	dec := m.Consume("t1", "2026-12", 1<<62, QuotaConfig{MonthlyQuota: 10, OveragePrice: 1 << 40})
	if dec.Allowed {
		t.Fatalf("expected overflow overage cost to be denied, got %+v", dec)
	}
	if dec.RemainingWall != 100 {
		t.Fatalf("wallet balance must remain 100 after denied overflow, got %d", dec.RemainingWall)
	}
	if got := m.BlockedCount("t1", "2026-12"); got != 1 {
		t.Fatalf("expected blocked count 1, got %d", got)
	}
}
