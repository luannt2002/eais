package ingress

import (
	"strings"
	"sync"
	"time"
)

type burstItem struct {
	texts     []string
	updatedAt time.Time
}

type BurstBuffer struct {
	mu     sync.Mutex
	window time.Duration
	items  map[string]*burstItem
}

func NewBurstBuffer(window time.Duration) *BurstBuffer {
	if window <= 0 {
		window = 1500 * time.Millisecond
	}
	return &BurstBuffer{window: window, items: make(map[string]*burstItem)}
}

func (b *BurstBuffer) Add(key, text string, now time.Time) (int, bool) {
	if b == nil || strings.TrimSpace(key) == "" {
		return 1, true
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sweepLocked(key, now)
	cur, ok := b.items[key]
	if !ok {
		b.items[key] = &burstItem{texts: []string{strings.TrimSpace(text)}, updatedAt: now}
		return 1, true
	}
	cur.texts = append(cur.texts, strings.TrimSpace(text))
	cur.updatedAt = now
	return len(cur.texts), false
}

func (b *BurstBuffer) FlushReady(key string, now time.Time) (string, bool) {
	if b == nil || strings.TrimSpace(key) == "" {
		return "", false
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	b.sweepLocked(key, now)
	cur, ok := b.items[key]
	if !ok || now.Sub(cur.updatedAt) < b.window {
		return "", false
	}
	delete(b.items, key)
	return strings.Join(cur.texts, "\n"), true
}

func (b *BurstBuffer) Drop(key string) {
	if b == nil || strings.TrimSpace(key) == "" {
		return
	}
	b.mu.Lock()
	delete(b.items, key)
	b.mu.Unlock()
}

func (b *BurstBuffer) Len() int {
	if b == nil {
		return 0
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	return len(b.items)
}

func (b *BurstBuffer) sweepLocked(keepKey string, now time.Time) {
	for k, item := range b.items {
		if k != keepKey && now.Sub(item.updatedAt) > b.window*4 {
			delete(b.items, k)
		}
	}
}
