package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	runtimepkg "runtime"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/metrics"
)

type failingPersistStore struct {
	runtime.Store
	failDecision   bool
	failUsage      bool
	decisionsSaved int
	usagesSaved    int
}

func (f *failingPersistStore) SaveDecision(_ context.Context, _ traces.Record) (bool, error) {
	if f.failDecision {
		return false, errors.New("pg down")
	}
	f.decisionsSaved++
	return true, nil
}

func (f *failingPersistStore) SaveUsage(_ context.Context, _ storecontracts.UsageRecord) (bool, error) {
	if f.failUsage {
		return false, errors.New("pg usage down")
	}
	f.usagesSaved++
	return true, nil
}

type stubUsageModel struct{ usage contracts.Usage }

func (m stubUsageModel) Generate(_ context.Context, _ models.Request) (contracts.Draft, error) {
	return contracts.Draft{Usage: m.usage}, nil
}

func (f *failingPersistStore) DataVersion(_ context.Context, _ contracts.TenantID) (string, error) {
	return "v1", nil
}

func newTestRuntimeApp(tenant string) *runtime.App {
	rt := &packloader.Runtime{}
	rt.Meta.Tenant = tenant
	a := &runtime.App{
		RT:    rt,
		Store: &failingPersistStore{},
		Model: &runtime.MeteredModel{Name: "llm-v1"},
	}
	a.SetAsk("v1")
	return a
}

func TestPersistEmitsStructuredFallbackLogOnStoreFailure(t *testing.T) {
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	rec := traces.Record{
		Decision: traces.Decision{
			TraceID: "tr-123",
			Route:   string(contracts.RouteRAG),
			Outcome: string(contracts.OutcomeResolved),
		},
		TotalMs: 420,
	}
	uctx, acc := runtime.WithUsage(context.Background())
	_, _ = (&runtime.MeteredModel{
		Inner: stubUsageModel{usage: contracts.Usage{InputTokens: 150, OutputTokens: 45, CacheRead: 10, CacheWrite: 5}},
	}).Generate(uctx, models.Request{})

	t.Run("decision save failure emits trace_persist_fallback", func(t *testing.T) {
		var buf bytes.Buffer
		s := &server{
			runtimeState: runtimeState{
				st:  &failingPersistStore{failDecision: true},
				app: newTestRuntimeApp("t-1"),
			},
			obsState: obsState{log: slog.New(slog.NewJSONHandler(&buf, nil))},
		}
		if err := s.persist(context.Background(), pr, rec, acc); err == nil {
			t.Fatal("expected error when SaveDecision fails")
		}
		if s.cnt.TraceSaveFailed.Load() != 1 {
			t.Fatalf("TraceSaveFailed = %d, want 1", s.cnt.TraceSaveFailed.Load())
		}
		out := buf.String()
		for _, want := range []string{`"event":"trace_persist_fallback"`, `"trace_id":"tr-123"`, `"principal":"u-1"`, `"total_ms":420`} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %s in fallback log: %s", want, out)
			}
		}
	})

	t.Run("usage save failure emits usage_persist_fallback with token counts", func(t *testing.T) {
		var buf bytes.Buffer
		s := &server{
			runtimeState: runtimeState{
				st:  &failingPersistStore{failUsage: true},
				app: newTestRuntimeApp("t-1"),
			},
			obsState: obsState{log: slog.New(slog.NewJSONHandler(&buf, nil))},
		}
		if err := s.persist(context.Background(), pr, rec, acc); err != nil {
			t.Fatalf("unexpected error when only SaveUsage fails: %v", err)
		}
		if s.cnt.UsageSaveFailed.Load() != 1 {
			t.Fatalf("UsageSaveFailed = %d, want 1", s.cnt.UsageSaveFailed.Load())
		}
		out := buf.String()
		for _, want := range []string{`"event":"usage_persist_fallback"`, `"model":"llm-v1"`, `"input_tokens":150`, `"output_tokens":45`, `"calls":1`} {
			if !strings.Contains(out, want) {
				t.Errorf("missing %s in usage fallback log: %s", want, out)
			}
		}
	})
}

func TestAskStreamRejectsUseDraftForNonAdmin(t *testing.T) {
	st := &failingPersistStore{}
	s := &server{
		runtimeState: runtimeState{
			st:         st,
			app:        newTestRuntimeApp("t-1"),
			askTimeout: saveTimeout,
		},
		obsState: obsState{
			log:     slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
			metrics: metrics.NewTenantRegistry(64),
		},
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/ask/stream", strings.NewReader(`{"text":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-EAIS-Use-Draft", "true")
	w := httptest.NewRecorder()
	pr := contracts.Principal{ID: "staff-1", TenantID: "t-1", Roles: []string{"staff"}}

	s.askStream(w, req, pr)
	if w.Code != http.StatusForbidden {
		t.Fatalf("status = %d, want 403; body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "bản nháp") {
		t.Fatalf("expected draft forbidden message, got %s", w.Body.String())
	}
}

func TestConfigDraftGetRejectsNonAdmin(t *testing.T) {
	s := &server{
		runtimeState: runtimeState{
			st:  &failingPersistStore{},
			app: newTestRuntimeApp("t-1"),
		},
		obsState: obsState{
			log:     slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
			metrics: metrics.NewTenantRegistry(64),
		},
	}
	s.principals = map[string]contracts.Principal{
		"staff-tok": {ID: "staff-1", TenantID: "t-1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}},
	}
	s.authenticator = auth.NewStaticAuthenticator(s.principals)
	req := httptest.NewRequest(http.MethodGet, "/v1/config/draft", nil)
	req.Header.Set("Authorization", "Bearer staff-tok")
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, req)
	if w.Code != http.StatusForbidden {
		t.Fatalf("GET /v1/config/draft for non-admin status = %d, want 403; body = %s", w.Code, w.Body.String())
	}
}

func TestAskStreamPersistsTraceAndUsageOnPipelineError(t *testing.T) {
	st := &failingPersistStore{}
	s := &server{
		runtimeState: runtimeState{
			st:         st,
			app:        newTestRuntimeApp("t-1"),
			askTimeout: saveTimeout,
		},
		obsState: obsState{
			log:     slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
			metrics: metrics.NewTenantRegistry(64),
		},
	}
	req := httptest.NewRequest(http.MethodPost, "/v1/ask/stream", strings.NewReader(`{"text":"hello"}`))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	pr := contracts.Principal{ID: "staff-1", TenantID: "t-1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	s.askStream(w, req, pr)
	if !strings.Contains(w.Body.String(), "event: error") {
		t.Fatalf("expected SSE error event, got %s", w.Body.String())
	}
	if !strings.Contains(w.Body.String(), `"trace_id"`) {
		t.Fatalf("expected trace_id in SSE error payload, got %s", w.Body.String())
	}
	if st.decisionsSaved != 1 || st.usagesSaved != 1 {
		t.Fatalf("expected error trace and usage persisted, got decisions=%d usages=%d", st.decisionsSaved, st.usagesSaved)
	}
}

func TestAskRejectsUnknownTenantIDFieldWith400(t *testing.T) {
	st := &failingPersistStore{}
	s := &server{
		runtimeState: runtimeState{
			st:         st,
			app:        newTestRuntimeApp("t-1"),
			askTimeout: saveTimeout,
		},
		obsState: obsState{
			log:     slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil)),
			metrics: metrics.NewTenantRegistry(64),
		},
	}
	s.features.EnabledModules = []string{"chatbot"}
	s.principals = map[string]contracts.Principal{
		"staff-tok": {ID: "staff-1", TenantID: "t-1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}},
	}
	s.authenticator = auth.NewStaticAuthenticator(s.principals)
	req := httptest.NewRequest(http.MethodPost, "/v1/ask", strings.NewReader(`{"text":"hi","tenant_id":"other"}`))
	req.Header.Set("Authorization", "Bearer staff-tok")
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.handler().ServeHTTP(w, req)
	if w.Code != http.StatusBadRequest {
		t.Fatalf("POST /v1/ask with unknown tenant_id status = %d, want 400; body = %s", w.Code, w.Body.String())
	}
}

func TestStudyCase_PGFailureOnPersistDuringAsk_FallbackLogCarriesNoPromptOrPII(t *testing.T) {
	ms := newMemStore()
	leaky := errors.New("pq: duplicate key value violates unique constraint, detail: Key (customer_phone, customer_id)=(0912345678, 079203001234) already exists")
	ms.saveDecisionErrs = []error{leaky, leaky, leaky}

	e := newEnv(t, ms)
	var buf syncBuffer
	e.srv.log = slog.New(slog.NewJSONHandler(&buf, nil))

	question := "Mat khau kho la XYZ-SECRET-77, SDT 0912345678, CCCD 079203001234, doanh thu chi nhanh thang nay"
	r := e.ask(tokDirector, question)
	t.Logf("ask status=%d", r.status)

	if got := e.srv.cnt.TraceSaveFailed.Load(); got != 1 {
		t.Fatalf("TraceSaveFailed = %d, want 1", got)
	}
	var fallback map[string]any
	for _, line := range strings.Split(strings.TrimSpace(buf.String()), "\n") {
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			t.Fatalf("log line must be valid JSON: %q: %v", line, err)
		}
		if m["event"] == "trace_persist_fallback" {
			fallback = m
		}
	}
	if fallback == nil {
		t.Fatalf("no trace_persist_fallback event in log: %s", buf.String())
	}
	for _, key := range []string{"trace_id", "tenant", "principal", "route", "outcome", "total_ms", "fault"} {
		if _, ok := fallback[key]; !ok {
			t.Errorf("fallback log missing %q: %v", key, fallback)
		}
	}
	for _, forbidden := range []string{"0912345678", "079203001234", "doanh thu chi nhanh"} {
		if strings.Contains(buf.String(), forbidden) {
			t.Errorf("log leaks %q: %s", forbidden, buf.String())
		}
	}
}

type stallingSaveStore struct {
	*memStore
	entered chan struct{}
	release chan struct{}
	once    sync.Once
	ctxErr  chan error
}

func (s *stallingSaveStore) SaveDecision(ctx context.Context, rec traces.Record) (bool, error) {
	s.once.Do(func() { close(s.entered) })
	<-s.release
	s.ctxErr <- ctx.Err()
	return s.memStore.SaveDecision(ctx, rec)
}

func TestStudyCase_PGStallDuringSSE_ClientDisconnectStillPersistsTraceAndLeaksNoGoroutine(t *testing.T) {
	st := &stallingSaveStore{memStore: newMemStore(), entered: make(chan struct{}), release: make(chan struct{}), ctxErr: make(chan error, 4)}
	e := newEnv(t, st)
	client := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}}
	baseline := runtimepkg.NumGoroutine()

	ctx, cancel := context.WithCancel(context.Background())
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, e.ts.URL+"/v1/ask/stream", strings.NewReader(`{"text":"doanh thu chi nhanh thang nay","conversation_id":"c-1","message_id":"m-1"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer "+tokDirector)
	req.Header.Set("Content-Type", "application/json")
	clientDone := make(chan error, 1)
	go func() {
		res, err := client.Do(req)
		if err == nil {
			_, err = io.Copy(io.Discard, res.Body)
			res.Body.Close()
		}
		clientDone <- err
	}()

	select {
	case <-st.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("SSE turn never reached the trace store")
	}
	cancel()
	if err := <-clientDone; err == nil {
		t.Fatal("client read must fail after it disconnected mid-stream")
	}
	close(st.release)

	if err := <-st.ctxErr; err != nil {
		t.Fatalf("a client disconnect must not cancel the trace save context, got %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for st.memStore.decisionCount(e.tenantA) < 1 {
		if time.Now().After(deadline) {
			t.Fatal("trace of the disconnected SSE turn was lost")
		}
		runtimepkg.Gosched()
	}
	client.CloseIdleConnections()
	for runtimepkg.NumGoroutine() > baseline+1 {
		if time.Now().After(deadline) {
			t.Fatalf("goroutines leaked after SSE disconnect: baseline=%d now=%d", baseline, runtimepkg.NumGoroutine())
		}
		runtimepkg.Gosched()
	}
}

func TestStudyCase_VNPersonalDataInQuestion_NeverEchoedInAnswerTraceOrServerLog(t *testing.T) {
	e := newEnv(t, newMemStore())
	secrets := []string{
		"0912345678", "0912 345 678", "+84912345678", "079203001234", "79203001234",
		"number:0912=912", "number:345=345", "number:678=678",
		"1903 5678 9012 34", "4111 1111 1111 1111", "sk-live-9f8e7d6c5b4a39281716",
	}
	question := "Khach Nguyen Van A SDT 0912 345 678 / +84912345678, CCCD 079203001234, STK 1903 5678 9012 34, the 4111 1111 1111 1111, key sk-live-9f8e7d6c5b4a39281716 - doanh thu chi nhanh thang nay?"
	r := e.ask(tokDirector, question)
	if r.status != http.StatusOK {
		t.Fatalf("POST /v1/ask status = %d, want 200; body = %s", r.status, r.body)
	}
	var resp struct {
		TraceID string `json:"trace_id"`
	}
	if err := json.Unmarshal(r.body, &resp); err != nil {
		t.Fatalf("unmarshal /v1/ask response: %v; body = %s", err, r.body)
	}
	if resp.TraceID == "" {
		t.Fatalf("expected non-empty trace_id in /v1/ask response: %s", r.body)
	}
	streamReq := httptest.NewRequest(http.MethodPost, "http://127.0.0.1/v1/ask/stream", strings.NewReader(`{"text":"`+question+`","conversation_id":"room-pii-1"}`))
	streamReq.Header.Set("Authorization", "Bearer "+tokDirector)
	streamReq.Header.Set("Content-Type", "application/json")
	streamRec := httptest.NewRecorder()
	e.srv.handler().ServeHTTP(streamRec, streamReq)
	if streamRec.Code != http.StatusOK {
		t.Fatalf("POST /v1/ask/stream status = %d, want 200; body = %s", streamRec.Code, streamRec.Body.String())
	}
	if got := streamRec.Header().Get("X-Accel-Buffering"); got != "no" {
		t.Fatalf("X-Accel-Buffering = %q, want no", got)
	}
	surfaces := map[string]string{
		"answer body": string(r.body),
		"stream body": streamRec.Body.String(),
		"server log":  e.serverLog(),
		"trace":       string(e.trace(tokDirector, resp.TraceID).body),
	}
	for name, text := range surfaces {
		for _, secret := range secrets {
			if strings.Contains(text, secret) {
				t.Errorf("%s leaks %q: %.400s", name, secret, text)
			}
		}
	}
}
