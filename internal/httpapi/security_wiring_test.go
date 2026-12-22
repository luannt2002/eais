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
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

func TestSessionRevocationMiddlewareBlocksRevokedSubjectAndKeyVaultRotate(t *testing.T) {
	srv := &server{
		authState: authState{principals: map[string]contracts.Principal{}},
	}
	pr := contracts.Principal{ID: "u-rev-1", TenantID: "t1", Roles: []string{"admin"}}
	srv.revokedBefore.Store("t1\x00u-rev-1", time.Now().UTC().Add(time.Minute))

	if !srv.isTokenRevoked(context.Background(), pr, "static-token-without-iat") {
		t.Fatal("expected static token without iat to be blocked after revocation")
	}
	if srv.isTokenRevoked(context.Background(), contracts.Principal{ID: "u-other", TenantID: "t1"}, "static-token") {
		t.Fatal("expected unrelated user not to be blocked")
	}

	req := httptest.NewRequest(http.MethodPost, "/v1/auth/keyvault/rotate-check", bytes.NewReader(nil))
	rec := httptest.NewRecorder()
	srv.tenants = &tenantRouter{}
	srv.authKeyVaultRotateCheck(rec, req, pr)
	if rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 when tenant not loaded, got %d", rec.Code)
	}
	var errResp map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &errResp); err != nil {
		t.Fatalf("decode error response: %v", err)
	}
}

type stubAgentKeyAuthStore struct {
	valid map[string]contracts.Principal
	calls int
}

func (s *stubAgentKeyAuthStore) CreateAgentKey(context.Context, contracts.TenantID, string, string, []string) (storecontracts.CreatedAgentKey, error) {
	return storecontracts.CreatedAgentKey{}, nil
}

func (s *stubAgentKeyAuthStore) ListAgentKeys(context.Context, contracts.TenantID) ([]storecontracts.AgentKeyMeta, error) {
	return nil, nil
}

func (s *stubAgentKeyAuthStore) RevokeAgentKey(context.Context, contracts.TenantID, string) (int64, error) {
	return 0, nil
}

func (s *stubAgentKeyAuthStore) AuthenticateAgentKey(_ context.Context, rawKey string) (contracts.Principal, error) {
	s.calls++
	if pr, ok := s.valid[rawKey]; ok {
		return pr, nil
	}
	return contracts.Principal{}, auth.ErrUnauthenticated
}

type spyFallbackAuth struct {
	calls int
	pr    contracts.Principal
}

func (s *spyFallbackAuth) Authenticate(_ context.Context, _ string) (contracts.Principal, error) {
	s.calls++
	return s.pr, nil
}

func TestAgentKeyRouterFailClosedAndStaticCoexistence(t *testing.T) {
	validKey := storecontracts.AgentKeyPrefix + "valid_key_123"
	revokedKey := storecontracts.AgentKeyPrefix + "revoked_key_456"
	agentPr := contracts.Principal{
		ID:       "u-owner",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		Roles:    []string{"staff"},
		ActedBy:  &contracts.Actor{ID: "apikey:ak-1", Kind: contracts.PrincipalAgent, Scopes: []string{"documents.read"}},
	}
	ks := &stubAgentKeyAuthStore{valid: map[string]contracts.Principal{validKey: agentPr}}
	fb := &spyFallbackAuth{pr: contracts.Principal{ID: "u-jwt", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}}

	router := wrapAgentKeyAuth(ks, auth.NewTokenRouterAuthenticator(fb, auth.NewStaticAuthenticator(map[string]contracts.Principal{
		revokedKey: {ID: "u-static-trap", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}},
	})))

	got, err := router.Authenticate(context.Background(), validKey)
	if err != nil || !got.IsDelegated() || got.ActedBy.ID != "apikey:ak-1" {
		t.Fatalf("valid agent key failed: pr=%+v err=%v", got, err)
	}
	if fb.calls != 0 {
		t.Fatalf("fallback jwt authenticator must not be called for agent keys, calls=%d", fb.calls)
	}

	if _, err := router.Authenticate(context.Background(), revokedKey); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("revoked/invalid agent key must fail closed without falling back to static/jwt, got err=%v", err)
	}
	if fb.calls != 0 {
		t.Fatalf("fallback must not be called on failed agent key, calls=%d", fb.calls)
	}

	gotJWT, err := router.Authenticate(context.Background(), "hdr.pay.sig")
	if err != nil || gotJWT.ID != "u-jwt" || fb.calls != 1 {
		t.Fatalf("non-agent JWT token must route to fallback, pr=%+v err=%v calls=%d", gotJWT, err, fb.calls)
	}
}

func TestHumanOnlyGatesRejectDelegatedAgents(t *testing.T) {
	st := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", st)
	appA.RT.Policy = policy.New(map[string]policy.RoleDef{
		"admin": {
			Capabilities: []string{policy.CapMembersManage, policy.CapWorkspacesManage, policy.CapMetricsRead},
			Scope:        policy.ScopeAll,
			Level:        100,
		},
	})
	principals := map[string]contracts.Principal{
		"tok-human": {
			ID: "u-admin", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"admin"},
		},
		"tok-delegated": {
			ID: "u-admin", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"admin"},
			ActedBy: &contracts.Actor{
				ID:     "apikey:ak-1",
				Kind:   contracts.PrincipalAgent,
				Scopes: []string{policy.CapMembersManage, policy.CapWorkspacesManage, policy.CapMetricsRead},
			},
		},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))

	hHumanCap := srv.requireHumanCap(policy.CapMembersManage, func(w http.ResponseWriter, _ *http.Request, _ contracts.Principal) {
		w.WriteHeader(http.StatusOK)
	})
	hHumanAdmin := srv.humanAdminOnly(func(w http.ResponseWriter, _ *http.Request, _ contracts.Principal) {
		w.WriteHeader(http.StatusOK)
	})

	for _, tc := range []struct {
		name  string
		h     http.HandlerFunc
		token string
		want  int
	}{
		{"requireHumanCap allows human admin", hHumanCap, "tok-human", http.StatusOK},
		{"requireHumanCap blocks delegated agent", hHumanCap, "tok-delegated", http.StatusForbidden},
		{"humanAdminOnly allows human admin", hHumanAdmin, "tok-human", http.StatusOK},
		{"humanAdminOnly blocks delegated agent", hHumanAdmin, "tok-delegated", http.StatusForbidden},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/v1/members", strings.NewReader(`{}`))
			req.Header.Set("Authorization", "Bearer "+tc.token)
			rec := httptest.NewRecorder()
			tc.h(rec, req)
			if rec.Code != tc.want {
				t.Fatalf("got status %d, want %d (body=%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}

type stubRevocationStore struct {
	runtime.Store
	at    time.Time
	found bool
	err   error
	calls int
}

func (s *stubRevocationStore) SubjectRevokedBefore(context.Context, contracts.TenantID, string) (time.Time, bool, error) {
	s.calls++
	return s.at, s.found, s.err
}

func TestSessionRevocationCacheExpiryAndFailClosed(t *testing.T) {
	rs := &stubRevocationStore{at: time.Now().UTC().Add(time.Minute), found: true}
	srv := &server{runtimeState: runtimeState{st: rs}}
	pr := contracts.Principal{ID: "u-1", TenantID: "t1"}

	srv.revokedBefore.Store("t1\x00u-1", revocationCacheEntry{
		at:        time.Time{},
		expiresAt: time.Now().Add(-time.Second),
	})
	if !srv.isTokenRevoked(context.Background(), pr, "no-iat-token") {
		t.Fatal("expected expired cache entry to refresh from store and revoke token")
	}
	if rs.calls != 1 {
		t.Fatalf("expected 1 store lookup after cache expiry, got %d", rs.calls)
	}

	rs.err = errors.New("pg timeout")
	srv.revokedBefore.Delete("t1\x00u-1")
	if !srv.isTokenRevoked(context.Background(), pr, "no-iat-token") {
		t.Fatal("expected store lookup error to fail closed (treat token as revoked)")
	}
}
