package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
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
