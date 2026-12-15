package httpsec

import (
	"math"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"
)

type SlidingRateLimiter struct {
	mu      sync.Mutex
	limit   int
	window  time.Duration
	maxKeys int
	now     func() time.Time
	buckets map[string][]time.Time
}

func NewSlidingRateLimiter(limit int, window time.Duration, maxKeys int) *SlidingRateLimiter {
	if limit <= 0 {
		return nil
	}
	if window <= 0 {
		window = time.Minute
	}
	if maxKeys <= 0 {
		maxKeys = 4096
	}
	return &SlidingRateLimiter{
		limit:   limit,
		window:  window,
		maxKeys: maxKeys,
		now:     time.Now,
		buckets: make(map[string][]time.Time),
	}
}

func (l *SlidingRateLimiter) SetClock(fn func() time.Time) {
	if l != nil && fn != nil {
		l.mu.Lock()
		l.now = fn
		l.mu.Unlock()
	}
}

func (l *SlidingRateLimiter) HasKey(key string) bool {
	if l == nil {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	_, ok := l.buckets[key]
	return ok
}

func (l *SlidingRateLimiter) Allow(key string) (bool, time.Duration) {
	if l == nil || key == "" {
		return true, 0
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	cutoff := now.Add(-l.window)

	ts := l.buckets[key]
	keep := 0
	for _, t := range ts {
		if t.After(cutoff) {
			ts[keep] = t
			keep++
		}
	}
	ts = ts[:keep]

	if len(ts) >= l.limit {
		l.buckets[key] = ts
		wait := ts[0].Add(l.window).Sub(now)
		if wait < time.Second {
			wait = time.Second
		}
		return false, wait
	}

	if _, exists := l.buckets[key]; !exists && len(l.buckets) >= l.maxKeys {
		l.evictExpired(cutoff)
		if len(l.buckets) >= l.maxKeys {
			return false, l.window
		}
	}
	l.buckets[key] = append(ts, now)
	return true, 0
}

func (l *SlidingRateLimiter) evictExpired(cutoff time.Time) {
	for k, v := range l.buckets {
		if len(v) == 0 || !v[len(v)-1].After(cutoff) {
			delete(l.buckets, k)
		}
	}
}

func ClientIPKey(r *http.Request, trusted []*net.IPNet) string {
	remote := remoteIPOnly(r.RemoteAddr)
	if remote == "" {
		return r.RemoteAddr
	}
	if len(trusted) > 0 && isTrustedProxy(remote, trusted) {
		if xff := strings.TrimSpace(r.Header.Get("X-Forwarded-For")); xff != "" {
			parts := strings.Split(xff, ",")
			for i := len(parts) - 1; i >= 0; i-- {
				cand := strings.TrimSpace(parts[i])
				if net.ParseIP(cand) != nil && !isTrustedProxy(cand, trusted) {
					return cand
				}
			}
		}
	}
	return remote
}

func remoteIPOnly(addr string) string {
	host, _, err := net.SplitHostPort(addr)
	if err != nil || host == "" {
		return strings.TrimSpace(addr)
	}
	return host
}

func ParseTrustedProxies(raw string) []*net.IPNet {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var nets []*net.IPNet
	for _, entry := range strings.Split(raw, ",") {
		s := strings.TrimSpace(entry)
		if s == "" {
			continue
		}
		if _, cidr, err := net.ParseCIDR(s); err == nil {
			nets = append(nets, cidr)
			continue
		}
		if ip := net.ParseIP(s); ip != nil {
			bits := 128
			if v4 := ip.To4(); v4 != nil {
				ip = v4
				bits = 32
			}
			nets = append(nets, &net.IPNet{IP: ip, Mask: net.CIDRMask(bits, bits)})
		}
	}
	return nets
}

func isTrustedProxy(ipStr string, trusted []*net.IPNet) bool {
	ip := net.ParseIP(ipStr)
	if ip == nil {
		return false
	}
	for _, n := range trusted {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

func EnvRPM(key string, fallback int) int {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback
	}
	n, err := strconv.Atoi(raw)
	if err != nil || n < 0 {
		return fallback
	}
	return n
}

func RetryAfterSeconds(wait time.Duration) string {
	secs := int(math.Ceil(wait.Seconds()))
	if secs < 1 {
		secs = 1
	}
	return strconv.Itoa(secs)
}
