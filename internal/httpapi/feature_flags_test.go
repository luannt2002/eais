package httpapi

import (
	"net/http"
	"testing"
)

func TestFeatureFlagsDefaultEnabled(t *testing.T) {
	t.Setenv("EAIS_ENABLE_PLUGINS", "")
	t.Setenv("EAIS_ENABLE_EVAL_API", "")

	e := newEnv(t, newMemStore())
	checks := []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/v1/commands"},
		{http.MethodGet, "/v1/reports/records"},
		{http.MethodGet, "/v1/eval/readiness"},
	}
	for _, tc := range checks {
		rep := e.do(tc.method, tc.path, tokDirector, "", nil)
		if rep.status == http.StatusNotFound {
			t.Errorf("%s %s returned 404 with default flags; expected route to be registered", tc.method, tc.path)
		}
	}
}

func TestFeatureFlagsPilotDisabledReturns404(t *testing.T) {
	t.Setenv("EAIS_ENABLE_PLUGINS", "none")
	t.Setenv("EAIS_ENABLE_EVAL_API", "false")

	e := newEnv(t, newMemStore())
	disabled := []struct {
		method string
		path   string
		body   []byte
	}{
		{http.MethodGet, "/v1/reports/records", nil},
		{http.MethodPost, "/v1/reports/records/u1/decide", []byte(`{}`)},
		{http.MethodGet, "/v1/reports/tickets", nil},
		{http.MethodPost, "/v1/reports/tickets/t1/resolve", []byte(`{}`)},
		{http.MethodPost, "/v1/reports/reconcile", []byte(`{}`)},
		{http.MethodPost, "/v1/reports/reconcile/batch", []byte(`{}`)},
		{http.MethodGet, "/v1/commands", nil},
		{http.MethodPost, "/v1/commands/open_discrepancy_ticket", []byte(`{}`)},
		{http.MethodPost, "/v1/eval/grade", []byte(`{}`)},
		{http.MethodGet, "/v1/eval/readiness", nil},
		{http.MethodPost, "/v1/eval/redteam", []byte(`{}`)},
		{http.MethodPost, "/v1/eval/mcnemar", []byte(`{}`)},
		{http.MethodPost, "/v1/eval/compare", []byte(`{}`)},
	}
	for _, tc := range disabled {
		ct := ""
		if len(tc.body) > 0 {
			ct = "application/json"
		}
		rep := e.do(tc.method, tc.path, tokDirector, ct, tc.body)
		if rep.status != http.StatusNotFound {
			t.Errorf("%s %s status = %d, want 404 (body=%s)", tc.method, tc.path, rep.status, string(rep.body))
		}
	}

	if rep := e.do(http.MethodGet, "/livez", "", "", nil); rep.status != http.StatusOK {
		t.Errorf("GET /livez status = %d, want 200", rep.status)
	}
	if rep := e.do(http.MethodGet, "/v1/auth/me", tokDirector, "", nil); rep.status != http.StatusOK {
		t.Errorf("GET /v1/auth/me status = %d, want 200", rep.status)
	}
}

func TestFeatureFlagsSelectivePlugins(t *testing.T) {
	t.Run("reconcile only", func(t *testing.T) {
		t.Setenv("EAIS_ENABLE_PLUGINS", "reconcile")
		t.Setenv("EAIS_ENABLE_EVAL_API", "false")
		e := newEnv(t, newMemStore())
		if rep := e.do(http.MethodGet, "/v1/reports/records", tokDirector, "", nil); rep.status == http.StatusNotFound {
			t.Errorf("expected /v1/reports/records to be registered, got 404")
		}
		if rep := e.do(http.MethodGet, "/v1/commands", tokDirector, "", nil); rep.status != http.StatusNotFound {
			t.Errorf("expected /v1/commands to return 404, got %d", rep.status)
		}
		if rep := e.do(http.MethodGet, "/v1/eval/readiness", tokDirector, "", nil); rep.status != http.StatusNotFound {
			t.Errorf("expected /v1/eval/readiness to return 404, got %d", rep.status)
		}
	})

	t.Run("discrepancy only with eval enabled", func(t *testing.T) {
		t.Setenv("EAIS_ENABLE_PLUGINS", "discrepancy")
		t.Setenv("EAIS_ENABLE_EVAL_API", "true")
		e := newEnv(t, newMemStore())
		if rep := e.do(http.MethodGet, "/v1/commands", tokDirector, "", nil); rep.status == http.StatusNotFound {
			t.Errorf("expected /v1/commands to be registered, got 404")
		}
		if rep := e.do(http.MethodGet, "/v1/reports/records", tokDirector, "", nil); rep.status != http.StatusNotFound {
			t.Errorf("expected /v1/reports/records to return 404, got %d", rep.status)
		}
		if rep := e.do(http.MethodGet, "/v1/eval/readiness", tokDirector, "", nil); rep.status == http.StatusNotFound {
			t.Errorf("expected /v1/eval/readiness to be registered, got 404")
		}
	})
}
