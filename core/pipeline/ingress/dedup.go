package ingress

import (
	"strings"
	"sync"
	"time"
)

type MessageDeduper struct {
	mu      sync.Mutex
	maxSeen int
	ttl     time.Duration
	seen    map[string]time.Time
}

func NewMessageDeduper(maxSeen int, ttl time.Duration) *MessageDeduper {
	if maxSeen <= 0 {
		maxSeen = 10000
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &MessageDeduper{
		maxSeen: maxSeen,
		ttl:     ttl,
		seen:    make(map[string]time.Time),
	}
}

func (d *MessageDeduper) SeenOrRecord(messageID string, now time.Time) bool {
	if d == nil {
		return false
	}
	id := strings.TrimSpace(messageID)
	if id == "" {
		return false
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	if ts, ok := d.seen[id]; ok && now.Sub(ts) <= d.ttl {
		return true
	}
	if len(d.seen) >= d.maxSeen {
		for k, ts := range d.seen {
			if now.Sub(ts) > d.ttl {
				delete(d.seen, k)
			}
		}
		if len(d.seen) >= d.maxSeen {
			var oldestKey string
			var oldestTS time.Time
			first := true
			for k, ts := range d.seen {
				if first || ts.Before(oldestTS) {
					oldestKey = k
					oldestTS = ts
					first = false
				}
			}
			if !first {
				delete(d.seen, oldestKey)
			}
		}
	}
	d.seen[id] = now
	return false
}
