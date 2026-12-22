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

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/execution/quota"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/runtime"
)

type stubQuotaStore struct {
	runtime.Store
	extra           map[string]any
	used            map[string]int64
	failErr         error
	latestConfigErr error
	lastCalls       []string
}

func (s *stubQuotaStore) SyncPackBundle(_ context.Context, _ contracts.TenantID, _ overlay.ConfigBundle, _ string) (overlay.VersionSnapshot, bool, error) {
	return overlay.VersionSnapshot{}, false, nil
}

func (s *stubQuotaStore) LatestConfigVersion(_ context.Context, _ contracts.TenantID) (overlay.VersionSnapshot, bool, error) {
	if s.latestConfigErr != nil {
		return overlay.VersionSnapshot{}, false, s.latestConfigErr
	}
	return overlay.VersionSnapshot{Bundle: overlay.ConfigBundle{Extra: s.extra}}, true, nil
}

func (s *stubQuotaStore) ConsumeQuota(_ context.Context, _ contracts.TenantID, period string, amount int64, cfg quota.QuotaConfig) (quota.ConsumeDecision, error) {
	s.lastCalls = append(s.lastCalls, period)
	if s.failErr != nil {
		return quota.ConsumeDecision{}, s.failErr
	}
	if s.used == nil {
		s.used = make(map[string]int64)
	}
	next := s.used[period] + amount
	allowed := cfg.MonthlyQuota <= 0 || next <= cfg.MonthlyQuota
	if allowed {
		s.used[period] = next
	}
	return quota.ConsumeDecision{Allowed: allowed, Used: s.used[period], Quota: cfg.MonthlyQuota}, nil
}

func TestCheckTenantQuotaDailyTokenLimitBlocks(t *testing.T) {
	st := &stubQuotaStore{
		extra: map[string]any{
			"quota": map[string]any{"daily_token_limit": int64(1000)},
		},
		used: map[string]int64{},
	}
	s := &server{
		runtimeState: runtimeState{st: st},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))},
	}
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	s.recordTenantTokenUsage(context.Background(), pr, 1000)

	w := httptest.NewRecorder()
	if s.checkTenantQuota(context.Background(), w, pr, false) {
		t.Fatal("expected daily token cap to reject request")
	}
	if w.Code != http.StatusTooManyRequests {
		t.Fatalf("status = %d, want 429; body = %s", w.Code, w.Body.String())
	}
	if !strings.Contains(w.Body.String(), "token") {
		t.Fatalf("expected token quota error message, got %s", w.Body.String())
	}
}

func TestCheckTenantQuotaFailClosedVsFailOpen(t *testing.T) {
	st := &stubQuotaStore{
		extra:   map[string]any{"quota": map[string]any{"monthly_quota": int64(100)}},
		failErr: errors.New("pg down"),
	}
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}

	openSrv := &server{
		runtimeState: runtimeState{st: st, features: config.FeatureConfig{QuotaFailClosed: false}},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))},
	}
	wOpen := httptest.NewRecorder()
	if !openSrv.checkTenantQuota(context.Background(), wOpen, pr, false) {
		t.Fatal("expected fail-open when QuotaFailClosed=false")
	}

	closedSrv := &server{
		runtimeState: runtimeState{st: st, features: config.FeatureConfig{QuotaFailClosed: true}},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))},
	}
	wClosed := httptest.NewRecorder()
	if closedSrv.checkTenantQuota(context.Background(), wClosed, pr, false) {
		t.Fatal("expected fail-closed rejection when QuotaFailClosed=true")
	}
	if wClosed.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", wClosed.Code)
	}
}

func TestQuotaFailOpenThrottlesWarnLogAndIncrementsCounter(t *testing.T) {
	var buf bytes.Buffer
	st := &stubQuotaStore{
		extra:   map[string]any{"quota": map[string]any{"monthly_quota": int64(100)}},
		failErr: errors.New("pg down"),
	}
	s := &server{
		runtimeState: runtimeState{st: st, features: config.FeatureConfig{QuotaFailClosed: false}},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&buf, nil))},
	}
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	for range 5 {
		if !s.checkTenantQuota(context.Background(), httptest.NewRecorder(), pr, false) {
			t.Fatal("expected fail-open allow")
		}
	}
	if got := s.cnt.QuotaFailOpen.Load(); got != 5 {
		t.Fatalf("QuotaFailOpen = %d, want 5", got)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 {
		t.Fatalf("expected warn log throttled to 1 line within 10s, got %d lines:\n%s", len(lines), buf.String())
	}
}

func TestCheckTenantQuotaConfigLookupErrorRespectsFailClosed(t *testing.T) {
	st := &stubQuotaStore{latestConfigErr: errors.New("pg config down")}
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}

	closedSrv := &server{
		runtimeState: runtimeState{st: st, features: config.FeatureConfig{QuotaFailClosed: true}},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))},
	}
	wClosed := httptest.NewRecorder()
	if closedSrv.checkTenantQuota(context.Background(), wClosed, pr, false) {
		t.Fatal("expected fail-closed 503 when LatestConfigVersion errors and QuotaFailClosed=true")
	}
	if wClosed.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503; body = %s", wClosed.Code, wClosed.Body.String())
	}

	openSrv := &server{
		runtimeState: runtimeState{st: st, features: config.FeatureConfig{QuotaFailClosed: false}},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&bytes.Buffer{}, nil))},
	}
	wOpen := httptest.NewRecorder()
	if !openSrv.checkTenantQuota(context.Background(), wOpen, pr, false) {
		t.Fatal("expected fail-open allow when LatestConfigVersion errors and QuotaFailClosed=false")
	}
	if got := openSrv.cnt.QuotaFailOpen.Load(); got != 1 {
		t.Fatalf("QuotaFailOpen = %d, want 1", got)
	}
}

type failingOrgPathStore struct {
	runtime.Store
	orgErr error
}

func (f *failingOrgPathStore) LookupMemberOrgPath(_ context.Context, _ contracts.TenantID, _ string) (string, error) {
	return "", f.orgErr
}

func (f *failingOrgPathStore) CanAccessWorkspace(_ context.Context, _ contracts.TenantID, _, _ string, _ int, _ string, _ bool) (bool, error) {
	return true, nil
}

func TestApplyWorkspaceHintFailsClosedOnOrgPathError(t *testing.T) {
	s := &server{
		runtimeState: runtimeState{st: &failingOrgPathStore{orgErr: errors.New("pg down")}},
	}
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	if err := s.applyWorkspaceHint(context.Background(), "ws-sales", &pr); err == nil {
		t.Fatal("expected applyWorkspaceHint to fail-closed when LookupMemberOrgPath returns DB error")
	}
	if pr.WorkspaceID != "" {
		t.Fatalf("WorkspaceID must remain unchanged on error, got %q", pr.WorkspaceID)
	}
}

func TestLimitPrincipalWarnsWhenDistributedStoreMissing(t *testing.T) {
	var buf bytes.Buffer
	s := &server{
		authState:    authState{distributedRateLimit: true},
		runtimeState: runtimeState{st: &stubQuotaStore{}},
		obsState:     obsState{log: slog.New(slog.NewJSONHandler(&buf, nil))},
	}
	called := 0
	h := s.limitPrincipal(nil, func(w http.ResponseWriter, _ *http.Request, _ contracts.Principal) {
		called++
		w.WriteHeader(http.StatusOK)
	})
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	for range 3 {
		h(httptest.NewRecorder(), httptest.NewRequest(http.MethodPost, "/v1/ask", nil), pr)
	}
	if called != 3 {
		t.Fatalf("called = %d, want 3", called)
	}
	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 1 || !strings.Contains(buf.String(), "WindowCounterStore") {
		t.Fatalf("expected 1 throttled warning about WindowCounterStore, got %d lines: %s", len(lines), buf.String())
	}
}
