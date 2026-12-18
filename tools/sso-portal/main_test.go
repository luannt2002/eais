package main

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

func testPortalConfig() portalConfig {
	return portalConfig{
		SigningKey: []byte("0123456789abcdef0123456789abcdef"),
		Issuer:     "https://sso.test.local",
		TokenTTL:   time.Hour,
		AllowedOrigins: map[string]bool{
			"http://127.0.0.1:5173": true,
		},
		Users: map[string]UserAccount{
			"admin": {Username: "admin", Password: "secret-password", Subject: "u-admin-01", TenantID: "acme-corp"},
		},
	}
}

func TestPKCERoundTripAndReplayProtection(t *testing.T) {
	srv := newPortalServer(testPortalConfig(), nil)
	h := srv.handler()

	verifier := "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
	sum := sha256.Sum256([]byte(verifier))
	challenge := base64.RawURLEncoding.EncodeToString(sum[:])
	redirectURI := "http://127.0.0.1:5173/auth/callback"

	form := url.Values{
		"redirect_uri":          {redirectURI},
		"state":                 {"state-123"},
		"code_challenge":        {challenge},
		"code_challenge_method": {"S256"},
		"username":              {"admin"},
		"password":              {"secret-password"},
	}
	req := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusFound {
		t.Fatalf("authorize status = %d, want 302", rec.Code)
	}
	loc, err := url.Parse(rec.Header().Get("Location"))
	if err != nil {
		t.Fatalf("parse location: %v", err)
	}
	code := loc.Query().Get("code")
	if code == "" || loc.Query().Get("state") != "state-123" {
		t.Fatalf("unexpected redirect location: %s", loc.String())
	}

	tokForm := url.Values{
		"grant_type":    {"authorization_code"},
		"code":          {code},
		"redirect_uri":  {redirectURI},
		"code_verifier": {verifier},
	}
	tokReq := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(tokForm.Encode()))
	tokReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	tokReq.Header.Set("Origin", "http://127.0.0.1:5173")
	tokRec := httptest.NewRecorder()
	h.ServeHTTP(tokRec, tokReq)
	if tokRec.Code != http.StatusOK {
		t.Fatalf("token status = %d body=%s", tokRec.Code, tokRec.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(tokRec.Body.Bytes(), &payload); err != nil {
		t.Fatalf("decode token json: %v", err)
	}
	if tok, _ := payload["access_token"].(string); strings.Count(tok, ".") != 2 {
		t.Fatalf("expected valid JWT access_token, got %q", tok)
	}

	replayReq := httptest.NewRequest(http.MethodPost, "/token", strings.NewReader(tokForm.Encode()))
	replayReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	replayRec := httptest.NewRecorder()
	h.ServeHTTP(replayRec, replayReq)
	if replayRec.Code != http.StatusBadRequest {
		t.Fatalf("replayed code must fail 400, got %d", replayRec.Code)
	}
}

func TestAuthorizeRejectsDisallowedOriginAndBadPassword(t *testing.T) {
	srv := newPortalServer(testPortalConfig(), nil)
	h := srv.handler()

	badOrigin := httptest.NewRequest(http.MethodGet, "/authorize?response_type=code&redirect_uri=https://evil.example/cb&state=s&code_challenge=c&code_challenge_method=S256", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, badOrigin)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("disallowed origin status = %d, want 400", rec.Code)
	}

	form := url.Values{
		"redirect_uri":          {"http://127.0.0.1:5173/auth/callback"},
		"state":                 {"s"},
		"code_challenge":        {"c"},
		"code_challenge_method": {"S256"},
		"username":              {"admin"},
		"password":              {"wrong-password"},
	}
	badPass := httptest.NewRequest(http.MethodPost, "/authorize", strings.NewReader(form.Encode()))
	badPass.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, badPass)
	if rec2.Code != http.StatusUnauthorized {
		t.Fatalf("wrong password status = %d, want 401", rec2.Code)
	}
	if strings.Contains(rec2.Body.String(), "u-admin-01") || strings.Contains(rec2.Body.String(), `<div class="acct-box">`) {
		t.Fatalf("wrong password response must not leak account list when quick login is disabled")
	}
}

func TestLoadUsersFromEnvSeedAdminAndJSON(t *testing.T) {
	seedEnv := map[string]string{
		"SSO_SEED_ADMIN_USER":     "admin@local.test",
		"SSO_SEED_ADMIN_PASSWORD": "strong-test-password",
		"SSO_SEED_ADMIN_SUB":      "u-admin-01",
		"SSO_SEED_ADMIN_TENANT":   "default-tenant",
	}
	users, err := loadUsersFromEnv(func(k string) string { return seedEnv[k] })
	if err != nil {
		t.Fatalf("seed admin load failed: %v", err)
	}
	u, ok := users["admin@local.test"]
	if !ok || u.Subject != "u-admin-01" || u.TenantID != "default-tenant" {
		t.Fatalf("unexpected seeded admin: %+v", u)
	}

	jsonEnv := map[string]string{
		"SSO_USERS_JSON": `[{"username":"ops","password":"p","sub":"u-ops"}]`,
	}
	users2, err := loadUsersFromEnv(func(k string) string { return jsonEnv[k] })
	if err != nil {
		t.Fatalf("inline json load failed: %v", err)
	}
	if users2["ops"].Subject != "u-ops" {
		t.Fatalf("unexpected json user: %+v", users2["ops"])
	}

	if _, err := loadUsersFromEnv(func(string) string { return "" }); err == nil {
		t.Fatalf("expected fail-closed error when no user source configured")
	}
}

func TestPortalSecurityHeadersMethodEnforcementAndDiscovery(t *testing.T) {
	p := newPortalServer(portalConfig{
		Issuer:         "http://127.0.0.1:4174",
		SigningKey:     []byte("0123456789abcdef0123456789abcdef"),
		AllowedOrigins: map[string]bool{"http://127.0.0.1:5173": true},
	}, time.Now)
	h := p.handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/.well-known/openid-configuration", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("discovery status = %d, want 200", rec.Code)
	}
	for _, hdr := range []string{"X-Frame-Options", "X-Content-Type-Options", "Content-Security-Policy", "Referrer-Policy", "Cross-Origin-Opener-Policy"} {
		if rec.Header().Get(hdr) == "" {
			t.Errorf("missing security header %s", hdr)
		}
	}
	if csp := rec.Header().Get("Content-Security-Policy"); !strings.Contains(csp, "form-action 'self' http://127.0.0.1:5173") {
		t.Errorf("expected allowed origin in form-action CSP, got %q", csp)
	}
	var doc map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil {
		t.Fatalf("invalid discovery JSON: %v", err)
	}
	if doc["authorization_endpoint"] != "http://127.0.0.1:4174/authorize" {
		t.Fatalf("unexpected authorization_endpoint: %v", doc["authorization_endpoint"])
	}

	for _, tc := range []struct{ method, path string }{
		{http.MethodPut, "/healthz"},
		{http.MethodDelete, "/authorize"},
		{http.MethodGet, "/token"},
	} {
		r := httptest.NewRecorder()
		h.ServeHTTP(r, httptest.NewRequest(tc.method, tc.path, nil))
		if r.Code != http.StatusMethodNotAllowed {
			t.Errorf("%s %s = %d, want 405", tc.method, tc.path, r.Code)
		}
	}
}
