package httpapi

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/pkg/httpsec"
)

type failingSQLStore struct {
	runtime.Store
	err error
}

func (f failingSQLStore) SaveSQLPack(context.Context, contracts.TenantID, contracts.WorkspaceID, nl2sql.SQLPack) error {
	return f.err
}

func (f failingSQLStore) SaveSQLPackWithTemplates(context.Context, contracts.TenantID, contracts.WorkspaceID, nl2sql.SQLPack) error {
	return f.err
}

func (f failingSQLStore) GetSQLPack(context.Context, contracts.TenantID, contracts.WorkspaceID) (nl2sql.SQLPack, bool, error) {
	return nl2sql.SQLPack{}, false, f.err
}

func (f failingSQLStore) SaveSQLTemplate(context.Context, contracts.TenantID, contracts.WorkspaceID, nl2sql.SQLReportTemplate) error {
	return f.err
}

func (f failingSQLStore) ListSQLTemplates(context.Context, contracts.TenantID, contracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error) {
	return nil, f.err
}

func (f failingSQLStore) GetSQLTemplate(context.Context, contracts.TenantID, contracts.WorkspaceID, string) (nl2sql.SQLReportTemplate, bool, error) {
	return nl2sql.SQLReportTemplate{}, false, f.err
}

func (f failingSQLStore) SaveSQLSession(context.Context, contracts.TenantID, contracts.WorkspaceID, nl2sql.SQLSessionState) error {
	return f.err
}

func (f failingSQLStore) GetSQLSession(context.Context, contracts.TenantID, contracts.WorkspaceID, string) (nl2sql.SQLSessionState, bool, error) {
	return nl2sql.SQLSessionState{}, false, f.err
}

type stubWindowStore struct {
	runtime.Store
	gotLimit int
	allowed  bool
	err      error
}

func (s *stubWindowStore) IncrementWindow(_ context.Context, _ string, _ time.Duration, limit int) (bool, time.Duration, error) {
	s.gotLimit = limit
	if s.err != nil {
		return false, 0, s.err
	}
	return s.allowed, time.Second, nil
}

type failingPingStore struct {
	runtime.Store
	pingErr error
}

func (f failingPingStore) Ping(context.Context) error {
	return f.pingErr
}

func TestInitServerStoresFailFastOnBadPathsAndNilPGPool(t *testing.T) {
	log := slog.New(slog.NewTextHandler(io.Discard, nil))

	t.Run("bad failure flywheel path", func(t *testing.T) {
		t.Setenv("EAIS_FAILURE_FLYWHEEL_PATH", "/dev/null/impossible/flywheel.jsonl")
		a := &runtime.App{}
		if _, err := initServerStores(a, log); err == nil {
			t.Fatal("expected error for unwritable EAIS_FAILURE_FLYWHEEL_PATH")
		}
	})

	t.Run("bad jobs state path", func(t *testing.T) {
		t.Setenv("EAIS_JOBS_STATE_PATH", "/dev/null/impossible/jobs.json")
		a := &runtime.App{}
		if _, err := initServerStores(a, log); err == nil {
			t.Fatal("expected error for unwritable EAIS_JOBS_STATE_PATH")
		}
	})

	t.Run("pg store with nil pool fails fast", func(t *testing.T) {
		a := &runtime.App{Store: &pgstore.Store{}, RT: &packloader.Runtime{}}
		a.RT.Meta.Tenant = "t-1"
		if _, err := initServerStores(a, log); err == nil {
			t.Fatal("expected fail-fast error when PostgreSQL store initialization fails")
		}
	})
}

func TestConfirmServiceFailFastOnWeakSecretAndMissingPGStore(t *testing.T) {
	t.Run("weak secret fails fast", func(t *testing.T) {
		t.Setenv("EAIS_CONFIRM_TOKEN_SECRET", "too-short")
		s := &server{}
		if _, err := s.buildConfirmService(); err == nil {
			t.Fatal("expected error for weak EAIS_CONFIRM_TOKEN_SECRET")
		}
	})

	t.Run("pg store returning nil confirm store fails fast", func(t *testing.T) {
		t.Setenv("EAIS_CONFIRM_TOKEN_SECRET", strings.Repeat("k", 40))
		s := &server{runtimeState: runtimeState{st: &pgstore.Store{}}}
		if _, err := s.buildConfirmService(); err == nil {
			t.Fatal("expected error when PostgreSQL store has nil ConfirmTokenStore")
		}
	})
}

func TestNewServerEFailFastOnInvalidEnterpriseRAGConfig(t *testing.T) {
	t.Setenv("EAIS_RETRIEVAL_STRATEGY", "BROKEN_STRATEGY")
	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	a := &runtime.App{}
	if _, err := newServerE(a, nil, log); err == nil {
		t.Fatal("expected newServerE to fail fast on invalid EAIS_RETRIEVAL_STRATEGY")
	}
}

func TestSQLPersistenceFailFastOnPGErrorNoRAMFallback(t *testing.T) {
	pgErr := contracts.Label(contracts.Infra("postgres"), errors.New("connection refused"))
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1", WorkspaceID: "ws-1"}
	scope := nl2sql.ScopeKey("t-1", "ws-1")

	packs := nl2sql.NewSQLPackStore()
	packs.Save(scope, nl2sql.SQLPack{Tenant: "t-1", AllowedTables: []string{"orders"}})
	sessions := nl2sql.NewSQLSessionStore()
	sessions.Save(scope, nl2sql.SQLSessionState{SessionID: "s-1", TenantID: scope})
	templates := nl2sql.NewSQLTemplateRegistry()
	_ = templates.Save(scope, nl2sql.SQLReportTemplate{ID: "tpl-1", Name: "report"})

	srv := &server{
		runtimeState: runtimeState{st: failingSQLStore{err: pgErr}},
		sqlState: sqlState{
			sqlPacks:     packs,
			sqlSessions:  sessions,
			sqlTemplates: templates,
		},
	}

	if _, _, err := srv.loadSQLPack(context.Background(), pr); !errors.Is(err, pgErr) {
		t.Fatalf("loadSQLPack expected pg error, got %v", err)
	}
	if _, _, err := srv.loadSQLSession(context.Background(), pr, "s-1"); !errors.Is(err, pgErr) {
		t.Fatalf("loadSQLSession expected pg error, got %v", err)
	}
	if _, err := srv.listSQLTemplates(context.Background(), pr); !errors.Is(err, pgErr) {
		t.Fatalf("listSQLTemplates expected pg error, got %v", err)
	}
	if _, _, err := srv.getSQLTemplate(context.Background(), pr, "tpl-1"); !errors.Is(err, pgErr) {
		t.Fatalf("getSQLTemplate expected pg error, got %v", err)
	}
	if err := srv.resetSQLSession(context.Background(), pr, "s-1"); !errors.Is(err, pgErr) {
		t.Fatalf("resetSQLSession expected pg error, got %v", err)
	}
}

func TestLimitPrincipalUsesConfiguredRPMAndFailsClosed(t *testing.T) {
	ws := &stubWindowStore{allowed: true}
	srv := &server{
		runtimeState: runtimeState{st: ws},
		authState: authState{
			askRPM:               42,
			distributedRateLimit: true,
		},
		obsState: obsState{log: slog.New(slog.NewTextHandler(io.Discard, nil))},
	}
	lim := httpsec.NewSlidingRateLimiter(42, time.Minute, 16)
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	called := false
	h := srv.limitPrincipal(lim, func(w http.ResponseWriter, _ *http.Request, _ contracts.Principal) {
		called = true
		w.WriteHeader(http.StatusOK)
	})

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodPost, "/v1/ask", nil), pr)
	if rec.Code != http.StatusOK || !called {
		t.Fatalf("expected 200 and handler called, got %d called=%v", rec.Code, called)
	}
	if ws.gotLimit != 42 {
		t.Fatalf("expected distributed limiter to use configured askRPM=42, got %d", ws.gotLimit)
	}

	ws.err = errors.New("postgres unavailable")
	called = false
	rec2 := httptest.NewRecorder()
	h(rec2, httptest.NewRequest(http.MethodPost, "/v1/ask", nil), pr)
	if rec2.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 fail-closed when distributed counter fails, got %d", rec2.Code)
	}
	if called {
		t.Fatal("next handler must not be called when distributed rate limiter fails")
	}
}

func TestProbesLivezReadyzAndOpsHandler(t *testing.T) {
	srv := &server{
		runtimeState: runtimeState{st: failingPingStore{pingErr: errors.New("pg down")}},
		obsState: obsState{
			log:     slog.New(slog.NewTextHandler(io.Discard, nil)),
			metrics: nil,
		},
	}
	ops := srv.opsHandler()

	recLive := httptest.NewRecorder()
	ops.ServeHTTP(recLive, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if recLive.Code != http.StatusOK {
		t.Fatalf("/livez expected 200 even when PG down, got %d", recLive.Code)
	}

	recReady := httptest.NewRecorder()
	ops.ServeHTTP(recReady, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if recReady.Code != http.StatusServiceUnavailable {
		t.Fatalf("/readyz expected 503 when PG down, got %d", recReady.Code)
	}

	recHealth := httptest.NewRecorder()
	ops.ServeHTTP(recHealth, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if recHealth.Code != http.StatusServiceUnavailable {
		t.Fatalf("/healthz expected 503 when PG down, got %d", recHealth.Code)
	}

	recMetrics := httptest.NewRecorder()
	ops.ServeHTTP(recMetrics, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if recMetrics.Code != http.StatusOK || !strings.Contains(recMetrics.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("/metrics expected 200 text/plain, got %d %q", recMetrics.Code, recMetrics.Header().Get("Content-Type"))
	}
	if !strings.Contains(recMetrics.Body.String(), "eais_requests_total") {
		t.Fatalf("/metrics missing eais_requests_total header: %q", recMetrics.Body.String())
	}
}
