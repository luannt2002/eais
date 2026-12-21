package rewrite

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
)

func TestMemoryHistoryLRUZeroValueAndShrinking(t *testing.T) {
	ctx := context.Background()

	var zero MemoryHistory
	if err := zero.Append(ctx, "t1", "u1", "c1", Turn{Question: "q1", Answer: "a1"}); err != nil {
		t.Fatalf("zero-value Append: %v", err)
	}
	if got, _ := zero.Recent(ctx, "t1", "u1", "c1", 5); len(got) != 1 || got[0].Question != "q1" {
		t.Fatalf("zero-value Recent = %+v, want 1 turn", got)
	}
	if zero.Len() != 1 {
		t.Fatalf("zero-value Len = %d, want 1", zero.Len())
	}

	h := NewMemoryHistory(2)
	h.SetMaxConversations(3)
	for i := 1; i <= 3; i++ {
		_ = h.Append(ctx, "t1", "u1", fmt.Sprintf("c%d", i), Turn{Question: fmt.Sprintf("q%d", i)})
	}
	if h.Len() != 3 {
		t.Fatalf("Len = %d, want 3", h.Len())
	}
	h.SetMaxConversations(1)
	if h.Len() != 1 {
		t.Fatalf("Len after shrink = %d, want 1", h.Len())
	}
	if got, _ := h.Recent(ctx, "t1", "u1", "c3", 2); len(got) != 1 {
		t.Fatalf("most recent c3 should remain after shrink, got %+v", got)
	}
	if got, _ := h.Recent(ctx, "t1", "u1", "c1", 2); len(got) != 0 {
		t.Fatalf("oldest c1 should be evicted after shrink, got %+v", got)
	}

	h.SetMaxConversations(0)
	_ = h.Append(ctx, "t1", "u1", "c4", Turn{Question: "q4"})
	if h.Len() != 1 {
		t.Fatalf("SetMaxConversations(0) must clamp to 1, Len = %d", h.Len())
	}
	if got, _ := h.Recent(ctx, "t1", "u1", "c4", 0); got != nil {
		t.Fatalf("Recent with n=0 must return nil, got %+v", got)
	}
}

func TestMemoryHistoryTurnCapTenantIsolationAndConcurrency(t *testing.T) {
	ctx := context.Background()
	h := NewMemoryHistory(2)
	_ = h.Append(ctx, "t1", "u1", "c1", Turn{Question: "q1", Answer: "a1"})
	_ = h.Append(ctx, "t1", "u1", "c1", Turn{Question: "q2", Answer: "a2"})
	_ = h.Append(ctx, "t1", "u1", "c1", Turn{Question: "q3", Answer: "a3"})

	got, err := h.Recent(ctx, "t1", "u1", "c1", 5)
	if err != nil {
		t.Fatalf("Recent: %v", err)
	}
	want := []Turn{{Question: "q2", Answer: "a2"}, {Question: "q3", Answer: "a3"}}
	if !slices.Equal(got, want) {
		t.Fatalf("Recent = %+v, want %+v", got, want)
	}
	if other, _ := h.Recent(ctx, "t2", "u1", "c1", 5); len(other) != 0 {
		t.Fatalf("cross-tenant leak: got %+v", other)
	}
	if other, _ := h.Recent(ctx, "t1", "u2", "c1", 5); len(other) != 0 {
		t.Fatalf("cross-principal leak: got %+v", other)
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			c := fmt.Sprintf("conv-%d", id%4)
			_ = h.Append(ctx, "t1", "u1", c, Turn{Question: "q", Answer: "a"})
			_, _ = h.Recent(ctx, "t1", "u1", c, 2)
		}(i)
	}
	wg.Wait()
}

func TestClipAndMinusWords(t *testing.T) {
	short := "ngắn gọn"
	if got := Clip(short); got != short {
		t.Fatalf("Clip(short) = %q, want %q", got, short)
	}
	long := strings.Repeat("ă", MaxStoredRunes+25)
	if got := Clip(long); len([]rune(got)) != MaxStoredRunes {
		t.Fatalf("Clip(long) runes = %d, want %d", len([]rune(got)), MaxStoredRunes)
	}

	got := MinusWords([]string{"nghi", "phep", "luong", "thuong"}, []string{"nghỉ phép"})
	if !slices.Equal(got, []string{"luong", "thuong"}) {
		t.Fatalf("MinusWords = %v, want [luong thuong]", got)
	}
}
