package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
)

type memMemberLookup struct {
	members map[string]auth.MemberRecord
	tenants map[contracts.TenantID]bool
}

func (m *memMemberLookup) LookupMember(_ context.Context, subject string, tenantHint contracts.TenantID) (auth.MemberRecord, bool, error) {
	rec, ok := m.members[subject+"|"+string(tenantHint)]
	return rec, ok, nil
}

func (m *memMemberLookup) TenantActive(_ context.Context, tenantID contracts.TenantID) (bool, error) {
	return m.tenants[tenantID], nil
}

func TestAuthTokenDelegationAndRevokeFlow(t *testing.T) {
	const tenantID = "so-tay-sso-demo"
	rt := loadExamplePack(t, tenantID)
	app := exampleApp(t, newMemStore(), rt, repoPath("internal/testkit/kb/docs"))

	signer, err := auth.NewHS256Signer([]byte("test-e2e-sso-secret-key-32bytes!"), "sso.demo-corp.local", nil)
	if err != nil {
		t.Fatalf("NewHS256Signer: %v", err)
	}
	members := &memMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-alice|" + tenantID: {
				TenantID:    tenantID,
				WorkspaceID: "ws-hr",
				Subject:     "u-alice",
				Roles:       []string{"nhan-vien"},
				Active:      true,
			},
			"u-other|tenant-khac": {
				TenantID:    "tenant-khac",
				WorkspaceID: "ws-default",
				Subject:     "u-other",
				Roles:       []string{"nhan-vien"},
				Active:      true,
			},
		},
		tenants: map[contracts.TenantID]bool{
			tenantID:      true,
			"tenant-khac": true,
		},
	}
	delStore := auth.NewMemoryDelegationStore(nil)
	delSvc, err := auth.NewDelegationService(signer, delStore, nil)
	if err != nil {
		t.Fatalf("NewDelegationService: %v", err)
	}

	srv := newServer(app, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.withDelegation(delSvc, auth.NewJWTAuthenticator(signer, members, delStore))
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	doReq := func(method, path, token, body string) (int, []byte) {
		t.Helper()
		var r io.Reader
		if body != "" {
			r = bytes.NewBufferString(body)
		}
		req, err := http.NewRequest(method, ts.URL+path, r)
		if err != nil {
			t.Fatal(err)
		}
		if body != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, b
	}

	now := time.Now().UTC()
	aliceToken, err := signer.Sign(auth.TokenClaims{
		Subject:    "u-alice",
		TenantHint: tenantID,
		Roles:      []string{"nhan-vien"},
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("sign alice token: %v", err)
	}

	code, body := doReq(http.MethodPost, "/v1/evidence", aliceToken, `{"text":"nghỉ phép năm được bao nhiêu ngày"}`)
	if code != http.StatusOK {
		t.Fatalf("POST /v1/evidence (Alice) = %d, body=%s", code, string(body))
	}

	code, _ = doReq(http.MethodPost, "/v1/auth/delegate", aliceToken, `{"agent_id":"agent-hr-copilot","scopes":["*"],"ttl_seconds":900}`)
	if code != http.StatusForbidden {
		t.Fatalf("wildcard delegation must be rejected 403, got %d", code)
	}

	code, body = doReq(http.MethodPost, "/v1/auth/delegate", aliceToken, `{"agent_id":"agent-hr-copilot","scopes":["documents.read"],"ttl_seconds":900}`)
	if code != http.StatusOK {
		t.Fatalf("POST /v1/auth/delegate = %d, body=%s", code, string(body))
	}
	var delResp auth.DelegateResponse
	_ = json.Unmarshal(body, &delResp)

	code, _ = doReq(http.MethodPost, "/v1/evidence", delResp.AccessToken, `{"text":"nghỉ phép năm được bao nhiêu ngày"}`)
	if code != http.StatusOK {
		t.Fatalf("POST /v1/evidence (Agent on behalf of Alice) = %d", code)
	}

	code, _ = doReq(http.MethodPost, "/v1/auth/delegate/revoke", aliceToken, `{"delegation_id":"`+delResp.DelegationID+`"}`)
	if code != http.StatusOK {
		t.Fatalf("POST /v1/auth/delegate/revoke = %d", code)
	}
	code, _ = doReq(http.MethodPost, "/v1/evidence", delResp.AccessToken, `{"text":"nghỉ phép năm được bao nhiêu ngày"}`)
	if code != http.StatusUnauthorized {
		t.Fatalf("revoked agent token must be rejected 401, got %d", code)
	}

	otherToken, err := signer.Sign(auth.TokenClaims{
		Subject:    "u-other",
		TenantHint: "tenant-khac",
		Roles:      []string{"nhan-vien"},
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(15 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatalf("sign other token: %v", err)
	}
	code, _ = doReq(http.MethodPost, "/v1/evidence", otherToken, `{"text":"nghỉ phép năm"}`)
	if code != http.StatusForbidden {
		t.Fatalf("cross-tenant user must be rejected 403, got %d", code)
	}
}

func TestSSOLoginMemberGateExplainAndExportFlow(t *testing.T) {
	const tenantID = "tenant-alpha"
	st := newMemStore()
	app := buildMinimalTenantApp(t, tenantID, st)

	signer, err := auth.NewHS256Signer([]byte("test-e2e-sso-secret-key-32bytes!"), "sso.demo-corp.local", nil)
	if err != nil {
		t.Fatalf("NewHS256Signer: %v", err)
	}
	members := &memMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-admin|" + tenantID: {
				TenantID:    tenantID,
				WorkspaceID: "ops-bot",
				Subject:     "u-admin",
				Roles:       []string{"admin"},
				Active:      true,
			},
			"u-staff|" + tenantID: {
				TenantID:    tenantID,
				WorkspaceID: "ops-bot",
				Subject:     "u-staff",
				Roles:       []string{"member"},
				EntityScope: "PRJ-A",
				Active:      true,
			},
			"u-suspended|" + tenantID: {
				TenantID:    tenantID,
				WorkspaceID: "ops-bot",
				Subject:     "u-suspended",
				Roles:       []string{"member"},
				Active:      false,
			},
		},
		tenants: map[contracts.TenantID]bool{tenantID: true},
	}
	srv := newServer(app, nil, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.authenticator = auth.NewJWTAuthenticator(signer, members, nil)
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	now := time.Now().UTC()
	sign := func(sub string) string {
		t.Helper()
		tok, serr := signer.Sign(auth.TokenClaims{
			Subject:    sub,
			TenantHint: tenantID,
			IssuedAt:   now.Unix(),
			ExpiresAt:  now.Add(15 * time.Minute).Unix(),
		})
		if serr != nil {
			t.Fatalf("sign %s: %v", sub, serr)
		}
		return tok
	}
	call := func(method, path, token string) (int, map[string]any) {
		t.Helper()
		req, rerr := http.NewRequest(method, ts.URL+path, nil)
		if rerr != nil {
			t.Fatal(rerr)
		}
		req.Header.Set("Authorization", "Bearer "+token)
		resp, derr := http.DefaultClient.Do(req)
		if derr != nil {
			t.Fatal(derr)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	if code, _ := call(http.MethodGet, "/v1/auth/me", sign("u-not-in-eais")); code != http.StatusUnauthorized {
		t.Fatalf("SSO user missing from eais_tenant_members must get 401, got %d", code)
	}
	if code, _ := call(http.MethodGet, "/v1/auth/me", sign("u-suspended")); code != http.StatusUnauthorized {
		t.Fatalf("suspended member must get 401, got %d", code)
	}

	staffTok := sign("u-staff")
	code, staffMe := call(http.MethodGet, "/v1/auth/me", staffTok)
	if code != http.StatusOK {
		t.Fatalf("staff /v1/auth/me = %d, want 200", code)
	}
	staffExplain, _ := staffMe["access_explain"].(map[string]any)
	if staffExplain["granted_by"] != "ATTRIBUTE_SCOPE" || staffExplain["entity_scope"] != "PRJ-A" {
		t.Fatalf("unexpected staff access_explain: %+v", staffExplain)
	}
	if code, _ := call(http.MethodPost, "/v1/governance/compliance-export", staffTok); code != http.StatusForbidden {
		t.Fatalf("staff compliance-export must get 403, got %d", code)
	}

	adminTok := sign("u-admin")
	code, adminMe := call(http.MethodGet, "/v1/auth/me", adminTok)
	if code != http.StatusOK {
		t.Fatalf("admin /v1/auth/me = %d, want 200", code)
	}
	adminExplain, _ := adminMe["access_explain"].(map[string]any)
	if adminExplain["granted_by"] != "ROLE_SCOPE_ALL" || adminExplain["scope_all"] != true {
		t.Fatalf("unexpected admin access_explain: %+v", adminExplain)
	}
	code, expBody := call(http.MethodPost, "/v1/governance/compliance-export", adminTok)
	if code != http.StatusOK {
		t.Fatalf("admin compliance-export = %d, want 200", code)
	}
	if sha, _ := expBody["bundle_sha256"].(string); len(sha) != 64 {
		t.Fatalf("expected 64-char bundle_sha256, got %q", sha)
	}
}
