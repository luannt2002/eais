package middleware

import (
	"context"
	"strings"
	"sync"
	"time"
)

type coalesceWaiter struct {
	ch        chan CoalesceResult
	cancelled bool
}

type coalesceSlot struct {
	messages []string
	started  time.Time
	timer    *time.Timer
	waiters  []*coalesceWaiter
	flushed  bool
}

type CoalesceResult struct {
	Coalesced bool
	Merged    string
}

type MessageCoalescer struct {
	mu      sync.Mutex
	delay   time.Duration
	maxWait time.Duration
	slots   map[string]*coalesceSlot
}

func NewMessageCoalescer(delay time.Duration) *MessageCoalescer {
	if delay <= 0 {
		delay = 500 * time.Millisecond
	}
	return &MessageCoalescer{
		delay:   delay,
		maxWait: delay * 4,
		slots:   make(map[string]*coalesceSlot),
	}
}

func (c *MessageCoalescer) Submit(ctx context.Context, key, message string) (CoalesceResult, error) {
	w := &coalesceWaiter{ch: make(chan CoalesceResult, 1)}
	c.mu.Lock()
	slot, ok := c.slots[key]
	now := time.Now()
	if !ok || slot.flushed {
		slot = &coalesceSlot{started: now}
		c.slots[key] = slot
	}
	slot.messages = append(slot.messages, strings.TrimSpace(message))
	slot.waiters = append(slot.waiters, w)
	if slot.timer != nil {
		slot.timer.Stop()
	}
	wait := c.delay
	if elapsed := now.Sub(slot.started); elapsed >= c.maxWait {
		wait = 0
	} else if remaining := c.maxWait - elapsed; wait > remaining {
		wait = remaining
	}
	slot.timer = time.AfterFunc(wait, func() {
		c.flush(key, slot)
	})
	c.mu.Unlock()

	select {
	case res := <-w.ch:
		return res, nil
	case <-ctx.Done():
		c.mu.Lock()
		w.cancelled = true
		c.mu.Unlock()
		return CoalesceResult{}, ctx.Err()
	}
}

func (c *MessageCoalescer) flush(key string, slot *coalesceSlot) {
	c.mu.Lock()
	if slot.flushed {
		c.mu.Unlock()
		return
	}
	slot.flushed = true
	if c.slots[key] == slot {
		delete(c.slots, key)
	}
	live := make([]chan CoalesceResult, 0, len(slot.waiters))
	for _, w := range slot.waiters {
		if !w.cancelled {
			live = append(live, w.ch)
		}
	}
	merged := DedupeJoin(slot.messages)
	c.mu.Unlock()

	for i, ch := range live {
		if i == len(live)-1 {
			ch <- CoalesceResult{Coalesced: false, Merged: merged}
		} else {
			ch <- CoalesceResult{Coalesced: true}
		}
	}
}

func DedupeJoin(msgs []string) string {
	seen := make(map[string]struct{}, len(msgs))
	out := make([]string, 0, len(msgs))
	for _, m := range msgs {
		trimmed := strings.TrimSpace(m)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; dup {
			continue
		}
		seen[trimmed] = struct{}{}
		out = append(out, trimmed)
	}
	return strings.Join(out, "\n")
}

func WithinMemoryReset(resetAt, msgAt time.Time) bool {
	if resetAt.IsZero() {
		return true
	}
	return !msgAt.Before(resetAt)
}

func TakeRecentHistory[T any](items []T, limit int) []T {
	if limit <= 0 || len(items) == 0 {
		return nil
	}
	if len(items) <= limit {
		out := make([]T, len(items))
		copy(out, items)
		return out
	}
	out := make([]T, limit)
	copy(out, items[len(items)-limit:])
	return out
}
