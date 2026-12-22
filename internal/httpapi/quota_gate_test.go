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
	extra     map[string]any
	used      map[string]int64
	failErr   error
	lastCalls []string
}

func (s *stubQuotaStore) SyncPackBundle(_ context.Context, _ contracts.TenantID, _ overlay.ConfigBundle, _ string) (overlay.VersionSnapshot, bool, error) {
	return overlay.VersionSnapshot{}, false, nil
}

func (s *stubQuotaStore) LatestConfigVersion(_ context.Context, _ contracts.TenantID) (overlay.VersionSnapshot, bool, error) {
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
