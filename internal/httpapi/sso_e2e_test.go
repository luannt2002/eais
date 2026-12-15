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
