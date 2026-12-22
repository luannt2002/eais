package httpsec

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestSecurityHeadersAndCORS(t *testing.T) {
	next := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	for _, tc := range []struct {
		name       string
		allowed    string
		origin     string
		method     string
		wantOrigin string
		wantStatus int
	}{
		{"exact origin match", "https://app.example.com", "https://app.example.com", http.MethodGet, "https://app.example.com", http.StatusOK},
		{"wildcard emits literal star", "*", "https://evil.example.com", http.MethodGet, "*", http.StatusOK},
		{"preflight returns 204", "https://app.example.com", "https://app.example.com", http.MethodOptions, "https://app.example.com", http.StatusNoContent},
		{"unlisted origin blocked", "https://app.example.com", "https://other.example.com", http.MethodGet, "", http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			h := SecurityHeaders(tc.allowed, next)
			req := httptest.NewRequest(tc.method, "/v1/ask", nil)
			req.Header.Set("Origin", tc.origin)
			rec := httptest.NewRecorder()
			h.ServeHTTP(rec, req)
			if rec.Code != tc.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tc.wantStatus)
			}
			if got := rec.Header().Get("Access-Control-Allow-Origin"); got != tc.wantOrigin {
				t.Fatalf("ACAO = %q, want %q", got, tc.wantOrigin)
			}
			if rec.Header().Get("X-Frame-Options") != "DENY" {
				t.Fatalf("missing X-Frame-Options DENY")
			}
		})
	}
}

func TestParseStrictACL(t *testing.T) {
	if got := ParseStrictACL("*", []string{"admin"}); len(got) != 0 {
		t.Fatalf("wildcard raw must be rejected, got %v", got)
	}
	if got := ParseStrictACL("admin, viewer, admin", nil); len(got) != 2 {
		t.Fatalf("expected deduplicated 2 roles, got %v", got)
	}
	if got := ParseStrictACL("", []string{"*", "member"}); len(got) != 1 || got[0] != "member" {
		t.Fatalf("expected fallback member without wildcard, got %v", got)
	}
}

func TestSlidingRateLimiterAndClientIP(t *testing.T) {
	lim := NewSlidingRateLimiter(2, time.Minute, 2)
	if ok, _ := lim.Allow("k1"); !ok {
		t.Fatal("first request should pass")
	}
	if ok, _ := lim.Allow("k1"); !ok {
		t.Fatal("second request should pass")
	}
	if ok, wait := lim.Allow("k1"); ok || wait < time.Second {
		t.Fatalf("third request should block with >=1s wait, ok=%v wait=%v", ok, wait)
	}

	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.RemoteAddr = "10.0.0.5:12345"
	req.Header.Set("X-Forwarded-For", "198.51.100.9, 10.0.0.5")
	trusted := ParseTrustedProxies("10.0.0.0/8, 127.0.0.1")
	if got := ClientIPKey(req, trusted); got != "198.51.100.9" {
		t.Fatalf("ClientIPKey = %q, want 198.51.100.9", got)
	}
}

func TestSlidingRateLimiterFailsClosedAtMaxKeys(t *testing.T) {
	lim := NewSlidingRateLimiter(5, time.Minute, 2)
	if ok, _ := lim.Allow("k1"); !ok {
		t.Fatal("expected k1 allowed")
	}
	if ok, _ := lim.Allow("k2"); !ok {
		t.Fatal("expected k2 allowed")
	}
	if ok, wait := lim.Allow("k3"); ok || wait <= 0 {
		t.Fatalf("expected k3 denied fail-closed when maxKeys reached, got ok=%v wait=%v", ok, wait)
	}
}

func TestSecurityHeadersIncludesCSPAndCOOP(t *testing.T) {
	h := SecurityHeaders("", http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil))
	if got := rec.Header().Get("Content-Security-Policy"); !strings.Contains(got, "frame-ancestors 'none'") {
		t.Fatalf("unexpected CSP: %q", got)
	}
	if got := rec.Header().Get("Cross-Origin-Opener-Policy"); got != "same-origin" {
		t.Fatalf("unexpected COOP: %q", got)
	}
}

func TestRateLimiterClockEvictionRetryAfterAndClientIPBranches(t *testing.T) {
	if NewSlidingRateLimiter(0, time.Minute, 10) != nil {
		t.Fatal("limit <= 0 must return nil limiter")
	}
	var nilLim *SlidingRateLimiter
	if nilLim.HasKey("x") {
		t.Fatal("nil limiter HasKey must be false")
	}
	if ok, _ := nilLim.Allow("x"); !ok {
		t.Fatal("nil limiter Allow must pass")
	}

	cur := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	lim := NewSlidingRateLimiter(1, 0, 1)
	lim.SetClock(func() time.Time { return cur })
	if ok, _ := lim.Allow(""); !ok {
		t.Fatal("empty key must pass")
	}
	if ok, _ := lim.Allow("k1"); !ok || !lim.HasKey("k1") {
		t.Fatal("expected k1 allowed and tracked")
	}
	cur = cur.Add(2 * time.Minute)
	if ok, _ := lim.Allow("k2"); !ok || lim.HasKey("k1") || !lim.HasKey("k2") {
		t.Fatal("expired k1 should be evicted when maxKeys=1")
	}

	if got := RetryAfterSeconds(0); got != "1" {
		t.Fatalf("RetryAfterSeconds(0) = %q, want 1", got)
	}
	if got := RetryAfterSeconds(2500 * time.Millisecond); got != "3" {
		t.Fatalf("RetryAfterSeconds(2.5s) = %q, want 3", got)
	}

	if ParseTrustedProxies("   ") != nil {
		t.Fatal("blank trusted proxies must return nil")
	}
	proxies := ParseTrustedProxies("10.0.0.1, , 192.168.0.0/16, ::1, not-an-ip")
	if len(proxies) != 3 {
		t.Fatalf("expected 3 parsed proxies, got %d", len(proxies))
	}

	reqNoPort := httptest.NewRequest(http.MethodGet, "/", nil)
	reqNoPort.RemoteAddr = "203.0.113.5"
	if got := ClientIPKey(reqNoPort, proxies); got != "203.0.113.5" {
		t.Fatalf("ClientIPKey without port = %q", got)
	}

	reqEmptyAddr := httptest.NewRequest(http.MethodGet, "/", nil)
	reqEmptyAddr.RemoteAddr = ""
	if got := ClientIPKey(reqEmptyAddr, proxies); got != "" {
		t.Fatalf("ClientIPKey empty addr = %q", got)
	}

	if isTrustedProxy("invalid-ip", proxies) {
		t.Fatal("invalid IP must not match trusted proxy")
	}
}
