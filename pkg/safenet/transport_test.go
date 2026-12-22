package safenet

import (
	"errors"
	"net/http"
	"net/url"
	"testing"
	"time"
)

func TestNewClientRedirectGuardsAndRoundTripValidation(t *testing.T) {
	cli := NewClient(Options{
		Timeout:         2 * time.Second,
		RequireHTTPS:    true,
		MaxRedirects:    2,
		StripAuthOnHost: true,
	})

	prevURL, _ := url.Parse("https://api.example.com/start")
	nextURL, _ := url.Parse("https://cdn.other.com/file")
	req := &http.Request{
		URL: nextURL,
		Header: http.Header{
			"Authorization": {"Bearer secret"},
			"Cookie":        {"sid=abc"},
			"X-Keep":        {"1"},
		},
	}
	via := []*http.Request{{URL: prevURL}}
	if err := cli.CheckRedirect(req, via); err != nil {
		t.Fatalf("expected valid public https redirect to pass: %v", err)
	}
	if req.Header.Get("Authorization") != "" || req.Header.Get("Cookie") != "" {
		t.Fatalf("cross-host redirect must strip Authorization and Cookie: %+v", req.Header)
	}
	if req.Header.Get("X-Keep") != "1" {
		t.Fatal("non-auth headers should be preserved")
	}

	if err := cli.CheckRedirect(req, []*http.Request{{URL: prevURL}, {URL: prevURL}, {URL: prevURL}}); !errors.Is(err, ErrRedirectLimit) {
		t.Fatalf("expected ErrRedirectLimit, got %v", err)
	}

	privURL, _ := url.Parse("https://127.0.0.1/secret")
	if err := cli.CheckRedirect(&http.Request{URL: privURL}, via); err == nil {
		t.Fatal("redirect to loopback IP must be blocked")
	}

	rt := cli.Transport
	if _, err := rt.RoundTrip(nil); !errors.Is(err, ErrBlockedAddr) {
		t.Fatalf("nil req must fail with ErrBlockedAddr, got %v", err)
	}
	httpReq, _ := http.NewRequest(http.MethodGet, "http://example.com", nil)
	if _, err := rt.RoundTrip(httpReq); !errors.Is(err, ErrInvalidScheme) {
		t.Fatalf("http with RequireHTTPS must fail with ErrInvalidScheme, got %v", err)
	}
	ftpReq, _ := http.NewRequest(http.MethodGet, "ftp://example.com", nil)
	if _, err := NewClient(Options{RequireHTTPS: false}).Transport.RoundTrip(ftpReq); !errors.Is(err, ErrInvalidScheme) {
		t.Fatalf("ftp scheme must fail with ErrInvalidScheme, got %v", err)
	}
	userReq, _ := http.NewRequest(http.MethodGet, "https://user:pass@example.com", nil)
	if _, err := rt.RoundTrip(userReq); !errors.Is(err, ErrUserinfo) {
		t.Fatalf("userinfo URL must fail with ErrUserinfo, got %v", err)
	}

	if err := checkDialAddress("not-an-addr", false); !errors.Is(err, ErrBlockedAddr) {
		t.Fatalf("malformed dial addr must fail: %v", err)
	}
	if err := checkDialAddress("127.0.0.1:8080", true); err != nil {
		t.Fatalf("allowLoopback=true must allow 127.0.0.1: %v", err)
	}
	if err := checkDialAddress("127.0.0.1:8080", false); !errors.Is(err, ErrBlockedAddr) {
		t.Fatalf("allowLoopback=false must block 127.0.0.1: %v", err)
	}
	if err := checkDialAddress("169.254.169.254:80", false); !errors.Is(err, ErrBlockedAddr) {
		t.Fatalf("metadata IP must be blocked: %v", err)
	}
}
