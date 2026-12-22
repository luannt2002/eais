package httpapi

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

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
