package chatbridge

import (
	"context"
	"io"
	"log/slog"
	"sync"
	"testing"
	"time"
)

type recordingAnswerer struct {
	mu        sync.Mutex
	questions []string
}

func (a *recordingAnswerer) ask(_ context.Context, in inbound) (string, string, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.questions = append(a.questions, in.Question)
	return "ok", "tr-burst", nil
}

func (a *recordingAnswerer) delivered(_ inbound, _ string) {}

func TestBurstBufferMergesRapidMessages(t *testing.T) {
	b := NewBurstBuffer(1500 * time.Millisecond)
	t0 := time.Date(2026, 12, 16, 10, 0, 0, 0, time.UTC)

	if n, first := b.Add("conv1:u1", "Anh oi", t0); n != 1 || !first {
		t.Fatalf("expected first message, got n=%d first=%v", n, first)
	}
	if n, first := b.Add("conv1:u1", "dem giup em bot hnay", t0.Add(400*time.Millisecond)); n != 2 || first {
		t.Fatalf("expected second buffered message, got n=%d first=%v", n, first)
	}
	if _, ready := b.FlushReady("conv1:u1", t0.Add(1000*time.Millisecond)); ready {
		t.Fatal("should not flush before debounce window elapses")
	}
	merged, ready := b.FlushReady("conv1:u1", t0.Add(2000*time.Millisecond))
	if !ready || merged != "Anh oi\ndem giup em bot hnay" {
		t.Fatalf("unexpected flushed burst: ready=%v merged=%q", ready, merged)
	}
}

func TestBridgeBurstDebounceMergesThreeMessages(t *testing.T) {
	cfg := config{
		BurstDebounce: 40 * time.Millisecond,
		QueueSize:     10,
		MaxInflight:   4,
	}
	b := newBridge(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	defer b.stop()
	ans := &recordingAnswerer{}
	b.ans = ans

	msgs := []string{"Anh oi", "cho em xem", "so bot thang nay"}
	for i, q := range msgs {
		b.wg.Add(1)
		go func(idx int, text string) {
			b.process(inbound{
				RequestID:       "req-" + string(rune('1'+idx)),
				ConversationID:  "42",
				MessageID:       "m-" + string(rune('1'+idx)),
				SenderContactID: "u1",
				Question:        text,
				SentAt:          time.Now(),
				ExpiresAt:       time.Now().Add(5 * time.Second),
			})
		}(i, q)
		time.Sleep(5 * time.Millisecond)
	}
	b.wg.Wait()

	ans.mu.Lock()
	defer ans.mu.Unlock()
	if len(ans.questions) != 1 {
		t.Fatalf("expected 1 merged answerer call, got %d (%v)", len(ans.questions), ans.questions)
	}
	want := "Anh oi\ncho em xem\nso bot thang nay"
	if ans.questions[0] != want {
		t.Fatalf("expected merged question %q, got %q", want, ans.questions[0])
	}
}

func TestBridgeBurstCleansUpOnContextCancel(t *testing.T) {
	cfg := config{
		BurstDebounce: 200 * time.Millisecond,
		QueueSize:     10,
		MaxInflight:   2,
	}
	b := newBridge(cfg, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ans := &recordingAnswerer{}
	b.ans = ans

	b.wg.Add(1)
	go func() {
		b.process(inbound{
			RequestID:       "req-cancel",
			ConversationID:  "99",
			MessageID:       "m-cancel",
			SenderContactID: "u9",
			Question:        "tin nhan bi huy",
			SentAt:          time.Now(),
			ExpiresAt:       time.Now().Add(5 * time.Second),
		})
	}()
	time.Sleep(15 * time.Millisecond)
	b.stop()
	b.wg.Wait()

	if got := b.burst.Len(); got != 0 {
		t.Fatalf("expected burst buffer to be empty after context cancel, got %d", got)
	}
}
