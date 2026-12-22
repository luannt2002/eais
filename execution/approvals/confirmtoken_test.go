package approvals

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

var bg = context.Background()

var secret = []byte(strings.Repeat("s", 32))

func req(slot string) ConfirmBinding {
	return ConfirmBinding{Tenant: "t1", User: "u1", Action: "book_viewing", Params: map[string]any{"listing": "L1", "slot": slot, "msg": "chào"}}
}

func newSvc(t *testing.T, now func() time.Time, ev *[]string) *ConfirmService {
	s, err := NewConfirmService(secret, 5*time.Minute, now, func(e ConfirmEvent) {
		if ev != nil {
			*ev = append(*ev, e.Kind)
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHappyPathOnceOnly(t *testing.T) {
	var ev []string
	s := newSvc(t, nil, &ev)
	tok, _, _ := s.Issue(bg, req("09:00"))
	if err := s.Redeem(bg, tok, req("09:00")); err != nil {
		t.Fatal(err)
	}
	if err := s.Redeem(bg, tok, req("09:00")); err != ErrUnknown {
		t.Fatalf("replay phải bị chặn: %v", err)
	}
	if strings.Join(ev, ",") != "issued,redeemed,rejected_replay" {
		t.Fatalf("audit: %v", ev)
	}
}

func TestEditedParamsInvalidatesToken(t *testing.T) {
	s := newSvc(t, nil, nil)
	tok, _, _ := s.Issue(bg, req("09:00"))
	if err := s.Redeem(bg, tok, req("15:00")); err != ErrParamsChanged {
		t.Fatalf("sửa tham số phải ErrParamsChanged: %v", err)
	}

	if err := s.Redeem(bg, tok, req("09:00")); err != ErrUnknown {
		t.Fatalf("token phải đã bị hủy: %v", err)
	}
}

func TestContextBindingAndExpiry(t *testing.T) {
	cur := time.Now()
	s := newSvc(t, func() time.Time { return cur }, nil)
	tok, _, _ := s.Issue(bg, req("09:00"))
	other := req("09:00")
	other.User = "attacker"
	if err := s.Redeem(bg, tok, other); err != ErrContext {
		t.Fatalf("khác user: %v", err)
	}
	tok2, _, _ := s.Issue(bg, req("09:00"))
	cur = cur.Add(10 * time.Minute)
	if err := s.Redeem(bg, tok2, req("09:00")); err != ErrExpired {
		t.Fatalf("hết hạn: %v", err)
	}
}

func TestForgedAndMalformed(t *testing.T) {
	s := newSvc(t, nil, nil)
	tok, _, _ := s.Issue(bg, req("09:00"))
	parts := strings.Split(tok, ".")
	forged := parts[0] + "." + parts[1] + "." + strings.Repeat("0", 64)
	if err := s.Redeem(bg, forged, req("09:00")); err != ErrParamsChanged {
		t.Fatalf("chữ ký giả: %v", err)
	}
	for _, bad := range []string{"", "a.b", "a.b.c.d", "x.notnum.sig"} {
		if err := s.Redeem(bg, bad, req("09:00")); err == nil {
			t.Errorf("%q phải lỗi", bad)
		}
	}
	if _, err := NewConfirmService([]byte("short"), time.Minute, nil, nil); err != ErrWeakSecret {
		t.Fatal("secret yếu phải bị từ chối")
	}
}

func TestConcurrentRedeemExactlyOnce(t *testing.T) {
	s := newSvc(t, nil, nil)
	tok, _, _ := s.Issue(bg, req("09:00"))
	var ok int32
	var wg sync.WaitGroup
	for i := 0; i < 50; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if s.Redeem(bg, tok, req("09:00")) == nil {
				atomic.AddInt32(&ok, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("đúng 1 lần thành công, got %d", ok)
	}
}

func TestConfirmAndExecuteBlocksSideEffectOnInvalidOrReplayedToken(t *testing.T) {
	s := newSvc(t, nil, nil)
	tok, _, err := s.Issue(bg, req("09:00"))
	if err != nil {
		t.Fatal(err)
	}
	runs := 0
	fn := func(context.Context) error {
		runs++
		return nil
	}
	if err := s.ConfirmAndExecute(bg, tok, req("15:00"), fn); err != ErrParamsChanged {
		t.Fatalf("expected ErrParamsChanged, got %v", err)
	}
	if runs != 0 {
		t.Fatalf("side effect must not run when params changed, ran %d times", runs)
	}
	tok2, _, err := s.Issue(bg, req("09:00"))
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ConfirmAndExecute(bg, tok2, req("09:00"), fn); err != nil {
		t.Fatalf("valid token should execute, got %v", err)
	}
	if err := s.ConfirmAndExecute(bg, tok2, req("09:00"), fn); err != ErrUnknown {
		t.Fatalf("replay should return ErrUnknown, got %v", err)
	}
	if runs != 1 {
		t.Fatalf("expected exactly 1 execution, got %d", runs)
	}
}

func TestConfirmAndExecuteConcurrent20GoroutinesExactlyOnce(t *testing.T) {
	s := newSvc(t, nil, nil)
	tok, _, err := s.Issue(bg, req("09:00"))
	if err != nil {
		t.Fatal(err)
	}
	var okCount int32
	var execCount int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			err := s.ConfirmAndExecute(bg, tok, req("09:00"), func(context.Context) error {
				atomic.AddInt32(&execCount, 1)
				return nil
			})
			if err == nil {
				atomic.AddInt32(&okCount, 1)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 || execCount != 1 {
		t.Fatalf("expected exactly 1 success and 1 execution across 20 goroutines, got ok=%d exec=%d", okCount, execCount)
	}
}

func TestConfirmTokenCrossTenantActionMismatchAndMemoryPruning(t *testing.T) {
	cur := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	s := newSvc(t, func() time.Time { return cur }, nil)

	tok, _, err := s.Issue(bg, req("09:00"))
	if err != nil {
		t.Fatal(err)
	}
	otherTenant := req("09:00")
	otherTenant.Tenant = "t2"
	if err := s.Redeem(bg, tok, otherTenant); err != ErrUnknown {
		t.Fatalf("cross-tenant redeem must not reveal token existence (want ErrUnknown), got %v", err)
	}

	tok2, _, err := s.Issue(bg, req("09:00"))
	if err != nil {
		t.Fatal(err)
	}
	otherAction := req("09:00")
	otherAction.Action = "delete_all"
	if err := s.Redeem(bg, tok2, otherAction); err != ErrContext {
		t.Fatalf("action mismatch must return ErrContext, got %v", err)
	}

	tok3, _, err := s.Issue(bg, ConfirmBinding{
		Tenant: "t1",
		User:   "u1",
		Action: "book_viewing",
		Params: map[string]any{"b": 2, "a": 1},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.Redeem(bg, tok3, ConfirmBinding{
		Tenant: "t1",
		User:   "u1",
		Action: "book_viewing",
		Params: map[string]any{"a": 1, "b": 2},
	}); err != nil {
		t.Fatalf("reordered map keys with identical values must verify cleanly, got %v", err)
	}

	for i := 0; i < 270; i++ {
		if _, _, err := s.Issue(bg, req("09:00")); err != nil {
			t.Fatalf("issue %d: %v", i, err)
		}
	}
	cur = cur.Add(10 * time.Minute)
	if _, _, err := s.Issue(bg, req("10:00")); err != nil {
		t.Fatalf("post-expiry issue failed: %v", err)
	}
	mem := s.store.(*TokenMemoryStore)
	mem.mu.Lock()
	remaining := len(mem.m)
	mem.mu.Unlock()
	if remaining != 1 {
		t.Fatalf("expected expired entries pruned on Put >= 256, remaining=%d", remaining)
	}
}
