package middleware

import (
	"bytes"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/luannt2002/eais/observability/traces"
)

func TestRecoverPanicReturns500(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	secret := "sk-live-1234567890abcdef1234567890"
	h := RecoverPanic(log)(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		panic("boom token=" + secret)
	}))
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/boom", nil))
	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("code=%d want 500", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "application/json") {
		t.Fatalf("Content-Type=%q want application/json", ct)
	}
	body := rec.Body.String()
	if strings.Contains(body, secret) || strings.Contains(body, "boom") {
		t.Fatalf("response body must not leak panic detail or secret: %s", body)
	}
	if !strings.Contains(buf.String(), "/boom") || strings.Contains(buf.String(), secret) {
		t.Fatalf("panic log must record path without raw secret: %s", buf.String())
	}
}

func TestRequestLoggerLogsAndSkipsHealthyProbes(t *testing.T) {
	var buf bytes.Buffer
	log := slog.New(slog.NewTextHandler(&buf, nil))
	h := RequestLogger(log, traces.NoopFlowLogger{})(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if buf.Len() != 0 {
		t.Fatalf("expected /healthz 200 to skip log, got %q", buf.String())
	}

	h.ServeHTTP(httptest.NewRecorder(), httptest.NewRequest(http.MethodGet, "/v1/ask", nil))
	if !strings.Contains(buf.String(), "/v1/ask") {
		t.Fatalf("expected /v1/ask to be logged, got %q", buf.String())
	}
}

func TestHostGuardAndLoopbackHelpers(t *testing.T) {
	var rejected atomic.Int64
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	h := HostGuard(true, log, func() { rejected.Add(1) })(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	reqBad := httptest.NewRequest(http.MethodGet, "http://evil.example.com/", nil)
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusForbidden || rejected.Load() != 1 {
		t.Fatalf("expected 403 and 1 reject, got code=%d rejected=%d", recBad.Code, rejected.Load())
	}

	reqOK := httptest.NewRequest(http.MethodGet, "http://127.0.0.1:8080/", nil)
	recOK := httptest.NewRecorder()
	h.ServeHTTP(recOK, reqOK)
	if recOK.Code != http.StatusOK {
		t.Fatalf("expected 200 for loopback, got %d", recOK.Code)
	}

	if err := CheckListenAddr("127.0.0.1:8080"); err != nil {
		t.Fatalf("loopback listen addr failed: %v", err)
	}
	if err := CheckListenAddr("0.0.0.0:8080"); err == nil {
		t.Fatal("non-loopback listen addr must fail")
	}
	if !LoopbackHost("[::1]:8080") || LoopbackHost("example.com:8080") {
		t.Fatal("unexpected LoopbackHost behavior")
	}
}
