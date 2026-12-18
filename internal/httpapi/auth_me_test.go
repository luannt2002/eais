package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAuthMeReturnsRolesCapabilitiesAndMemberships(t *testing.T) {
	srv := newMinimalInspectorServer(t, false)
	h := srv.handler()

	req := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
	req.Header.Set("Authorization", "Bearer dev-t1-admin")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /v1/auth/me expected 200, got %d: %s", rec.Code, rec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON: %v", err)
	}
	if payload["principal_id"] != "u-admin" || payload["active_tenant"] != "t1" || payload["scope_all"] != true {
		t.Fatalf("unexpected /v1/auth/me payload: %+v", payload)
	}
	caps, _ := payload["capabilities"].([]any)
	capSet := make(map[string]struct{}, len(caps))
	for _, c := range caps {
		if s, ok := c.(string); ok {
			capSet[s] = struct{}{}
		}
	}
	for _, want := range []string{"metrics.read", "workspaces.manage", "agents.manage"} {
		if _, ok := capSet[want]; !ok {
			t.Fatalf("expected %s capability, got %v", want, payload["capabilities"])
		}
	}
	members, _ := payload["memberships"].([]any)
	if len(members) != 1 {
		t.Fatalf("expected 1 membership entry, got %d", len(members))
	}
}

func TestCORSWildcardDoesNotReflectOrigin(t *testing.T) {
	t.Setenv("EAIS_CORS_ORIGINS", "*")
	srv := newMinimalInspectorServer(t, false)
	h := srv.handler()

	req := httptest.NewRequest(http.MethodOptions, "/healthz", nil)
	req.Header.Set("Origin", "https://evil.example.com")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Fatalf("wildcard CORS must return literal *, got %q", got)
	}
}
