package safenet

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"sync"
	"testing"
	"time"
)

func TestIsPrivateAddrBlocksAllInternalRanges(t *testing.T) {
	blocked := []string{
		"127.0.0.1",
		"10.0.0.1",
		"172.16.5.10",
		"192.168.1.1",
		"169.254.169.254",
		"100.64.0.1",
		"0.0.0.0",
		"224.0.0.1",
		"::1",
		"::",
		"::ffff:127.0.0.1",
		"::ffff:7f00:1",
		"fc00::1",
		"fe80::1",
		"ff02::1",
		"64:ff9b::10.0.0.1",
		"2002:0a00:0001::1",
	}
	for _, s := range blocked {
		addr := netip.MustParseAddr(s)
		if !IsPrivateAddr(addr) {
			t.Errorf("expected %s to be blocked", s)
		}
	}
	public := []string{"1.1.1.1", "8.8.8.8", "93.184.216.34", "2606:2800:220:1:248:1893:25c8:1946"}
	for _, s := range public {
		addr := netip.MustParseAddr(s)
		if IsPrivateAddr(addr) {
			t.Errorf("expected %s to be public", s)
		}
	}
}

func TestValidatePublicURL(t *testing.T) {
	bad := []string{
		"http://127.0.0.1/admin",
		"https://169.254.169.254/latest/meta-data",
		"https://localhost/api",
		"https://db.internal/query",
		"https://user:pass@example.com/v1",
		"file:///etc/passwd",
		"http://example.com/v1",
	}
	for _, raw := range bad {
		if _, err := ValidatePublicURL(raw, true); err == nil {
			t.Errorf("expected error for %q", raw)
		}
	}
	if _, err := ValidatePublicURL("https://api.example.com/v1/chat", true); err != nil {
		t.Fatalf("expected valid public https url, got %v", err)
	}
}

func TestClientBlocksLoopbackDialByDefault(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := NewClient(Options{})
	if _, err := client.Get(srv.URL); err == nil {
		t.Fatal("expected dial to loopback test server to be blocked")
	} else if !errors.Is(err, ErrBlockedAddr) {
		t.Fatalf("expected ErrBlockedAddr, got %v", err)
	}
}

func TestClientBlocksRedirectWhenMaxRedirectsZero(t *testing.T) {
	target := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer target.Close()
	redir := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, target.URL, http.StatusFound)
	}))
	defer redir.Close()

	client := NewClient(Options{AllowLoopback: true, MaxRedirects: 0})
	if _, err := client.Get(redir.URL); err == nil || !errors.Is(err, ErrRedirectLimit) {
		t.Fatalf("expected ErrRedirectLimit, got %v", err)
	}
}

func TestSafeNetHardeningInitialRequestValidationAndRateLimitCap(t *testing.T) {
	client := NewClient(Options{RequireHTTPS: true, Timeout: time.Second})
	if _, err := client.Get("http://example.com/resource"); !errors.Is(err, ErrInvalidScheme) {
		t.Fatalf("RequireHTTPS must reject initial http:// request with ErrInvalidScheme, got %v", err)
	}
	if _, err := client.Get("https://user:pass@example.com/resource"); !errors.Is(err, ErrUserinfo) {
		t.Fatalf("NewClient must reject initial URL with userinfo, got %v", err)
	}

	counter := NewFixedWindowCounter(time.Minute, 2)
	for i := 0; i < 8; i++ {
		allowed, _, _, _ := counter.Hit(fmt.Sprintf("k-%d", i), 5)
		if !allowed {
			t.Fatalf("key %d should be allowed below maxKeys cap", i)
		}
	}
	allowed, _, _, _ := counter.Hit("overflow-key", 5)
	if allowed {
		t.Fatal("FixedWindowCounter must reject new keys once maxKeys cap is reached")
	}

	limiter := NewTwoTierLimiter(time.Minute, 100, 10)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = limiter.Allow("10.0.0.1", "login")
		}()
	}
	wg.Wait()
}
