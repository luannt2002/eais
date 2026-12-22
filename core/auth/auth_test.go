package auth_test

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
)

type stubMemberLookup struct {
	mu      sync.RWMutex
	members map[string]auth.MemberRecord
	tenants map[contracts.TenantID]bool
}

func (s *stubMemberLookup) LookupMember(_ context.Context, subject string, tenantHint contracts.TenantID) (auth.MemberRecord, bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	rec, ok := s.members[subject+"|"+string(tenantHint)]
	return rec, ok, nil
}

func (s *stubMemberLookup) TenantActive(_ context.Context, tenantID contracts.TenantID) (bool, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.tenants[tenantID], nil
}

func signRS256(t *testing.T, priv *rsa.PrivateKey, kid string, claims auth.TokenClaims) string {
	t.Helper()
	enc := base64.RawURLEncoding
	hdr, _ := json.Marshal(map[string]string{"alg": "RS256", "typ": "JWT", "kid": kid})
	pay, _ := json.Marshal(claims)
	input := enc.EncodeToString(hdr) + "." + enc.EncodeToString(pay)
	sum := sha256.Sum256([]byte(input))
	sig, err := rsa.SignPKCS1v15(rand.Reader, priv, crypto.SHA256, sum[:])
	if err != nil {
		t.Fatal(err)
	}
	return input + "." + enc.EncodeToString(sig)
}

func jwkFromPub(kid string, pub *rsa.PublicKey) map[string]string {
	enc := base64.RawURLEncoding
	return map[string]string{
		"kty": "RSA",
		"kid": kid,
		"alg": "RS256",
		"use": "sig",
		"n":   enc.EncodeToString(pub.N.Bytes()),
		"e":   enc.EncodeToString(big.NewInt(int64(pub.E)).Bytes()),
	}
}

func TestJWKSVerifierRotationAndFailClosed(t *testing.T) {
	k1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	k2, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.RWMutex
	activeKeys := []map[string]string{jwkFromPub("k1", &k1.PublicKey)}
	failServer := false

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.RLock()
		fail := failServer
		keys := activeKeys
		mu.RUnlock()
		if fail {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": keys})
	}))
	defer srv.Close()

	verifier, err := auth.NewJWKSVerifier(srv.URL, "sso.corp", "eais-api", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	claims := auth.TokenClaims{
		Issuer:     "sso.corp",
		Audience:   "eais-api",
		Subject:    "u-1",
		TenantHint: "acme",
		IssuedAt:   now.Add(-time.Minute).Unix(),
		ExpiresAt:  now.Add(10 * time.Minute).Unix(),
	}

	tok1 := signRS256(t, k1, "k1", claims)
	got, err := verifier.Verify(tok1)
	if err != nil || got.Subject != "u-1" {
		t.Fatalf("verify k1: got=%+v err=%v", got, err)
	}

	mu.Lock()
	activeKeys = []map[string]string{jwkFromPub("k2", &k2.PublicKey)}
	mu.Unlock()
	tok2 := signRS256(t, k2, "k2", claims)
	if _, err := verifier.Verify(tok2); err != nil {
		t.Fatalf("expected key rotation refresh to succeed for k2, got %v", err)
	}

	mu.Lock()
	failServer = true
	mu.Unlock()
	tokUnknown := signRS256(t, k1, "k3-missing", claims)
	if _, err := verifier.Verify(tokUnknown); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected fail-closed ErrUnauthenticated when JWKS unavailable, got %v", err)
	}
}

func TestJWTAuthenticatorMemberSourceOfTruthAndTenantSuspended(t *testing.T) {
	signer, err := auth.NewHS256Signer([]byte(strings.Repeat("k", 32)), "dev-sso", nil)
	if err != nil {
		t.Fatal(err)
	}
	members := &stubMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-1|acme": {TenantID: "acme", Subject: "u-1", Roles: []string{"viewer"}, Active: true},
		},
		tenants: map[contracts.TenantID]bool{"acme": true, "beta": false},
	}
	authn := auth.NewJWTAuthenticator(signer, members, nil)
	now := time.Now()

	validTok, err := signer.Sign(auth.TokenClaims{
		Subject:    "u-1",
		TenantHint: "acme",
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(10 * time.Minute).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	pr, err := authn.Authenticate(context.Background(), validTok)
	if err != nil || pr.TenantID != "acme" || !pr.HasRole("viewer") {
		t.Fatalf("authenticate valid member: pr=%+v err=%v", pr, err)
	}

	spoofTok, _ := signer.Sign(auth.TokenClaims{
		Subject:    "u-1",
		TenantHint: "beta",
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(10 * time.Minute).Unix(),
	})
	if _, err := authn.Authenticate(context.Background(), spoofTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected unmapped tenant hint to fail closed, got %v", err)
	}

	members.mu.Lock()
	members.tenants["acme"] = false
	members.mu.Unlock()
	if _, err := authn.Authenticate(context.Background(), validTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected suspended tenant to fail closed immediately, got %v", err)
	}
}

func TestDelegationBlocksWildcardAndSupportsInstantRevoke(t *testing.T) {
	signer, err := auth.NewHS256Signer([]byte(strings.Repeat("s", 32)), "eais-delegate", nil)
	if err != nil {
		t.Fatal(err)
	}

	store := auth.NewMemoryDelegationStore(nil)
	svc, err := auth.NewDelegationService(signer, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	viewer := contracts.Principal{
		ID:       "u-viewer",
		TenantID: "acme",
		Kind:     contracts.PrincipalUser,
		Roles:    []string{"viewer"},
	}

	if _, err := svc.DelegateToAgent(context.Background(), viewer, auth.DelegateRequest{
		AgentID: "bot-1",
		Scopes:  []string{"*"},
	}); err == nil {
		t.Fatalf("expected wildcard delegation to be rejected")
	}

	resp, err := svc.DelegateToAgent(context.Background(), viewer, auth.DelegateRequest{
		AgentID: "bot-1",
		Scopes:  []string{"metrics.read"},
	})
	if err != nil {
		t.Fatalf("valid viewer delegation failed: %v", err)
	}
	if resp.ExecutionMode != contracts.ModeAgentOnBehalfOfHuman {
		t.Fatalf("unexpected delegation mode: %s", resp.ExecutionMode)
	}

	members := &stubMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-viewer|acme": {TenantID: "acme", Subject: "u-viewer", Roles: []string{"viewer"}, Active: true},
		},
		tenants: map[contracts.TenantID]bool{"acme": true},
	}
	authn := auth.NewJWTAuthenticator(signer, members, store)
	pr, err := authn.Authenticate(context.Background(), resp.AccessToken)
	if err != nil || !pr.IsDelegated() || pr.ActedBy.ID != "bot-1" {
		t.Fatalf("delegated token auth failed: pr=%+v err=%v", pr, err)
	}

	if err := svc.RevokeDelegation(context.Background(), viewer, resp.DelegationID); err != nil {
		t.Fatal(err)
	}
	if _, err := authn.Authenticate(context.Background(), resp.AccessToken); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("expected revoked delegation to fail immediately, got %v", err)
	}
}

func TestAuthenticatorAndBearerTokenEdgeCases(t *testing.T) {
	for _, bad := range []string{"", "Basic abc", "Bearer ", "Bearer a b", "Bearer\tfoo"} {
		if _, ok := auth.BearerToken(bad); ok {
			t.Fatalf("expected BearerToken(%q) to fail", bad)
		}
	}
	if tok, ok := auth.BearerToken("bEaReR  tok123 "); !ok || tok != "tok123" {
		t.Fatalf("BearerToken valid failed: tok=%q ok=%v", tok, ok)
	}

	var nilStatic *auth.StaticAuthenticator
	if _, err := nilStatic.Authenticate(context.Background(), "x"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("nil StaticAuthenticator must fail closed")
	}
	validPr := contracts.Principal{ID: "u-1", TenantID: "acme", Kind: contracts.PrincipalUser, Roles: []string{"viewer"}}
	invalidPr := contracts.Principal{ID: "", TenantID: "acme", Kind: contracts.PrincipalUser}
	st := auth.NewStaticAuthenticator(map[string]contracts.Principal{"ok": validPr, "bad": invalidPr})
	if got, err := st.Authenticate(context.Background(), "ok"); err != nil || got.ID != "u-1" {
		t.Fatalf("StaticAuthenticator ok failed: got=%+v err=%v", got, err)
	}
	if _, err := st.Authenticate(context.Background(), "missing"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("StaticAuthenticator missing must fail")
	}
	if _, err := st.Authenticate(context.Background(), "bad"); err == nil {
		t.Fatalf("StaticAuthenticator invalid principal must fail Validate")
	}

	var nilRouter *auth.TokenRouterAuthenticator
	if _, err := nilRouter.Authenticate(context.Background(), "a.b.c"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("nil router must fail")
	}
	emptyRouter := auth.NewTokenRouterAuthenticator(nil, nil)
	if _, err := emptyRouter.Authenticate(context.Background(), "a.b.c"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("router with nil jwtAuth must fail on JWT")
	}
	if _, err := emptyRouter.Authenticate(context.Background(), "opaque"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("router with nil fallback must fail on opaque token")
	}
	router := auth.NewTokenRouterAuthenticator(st, st)
	if _, err := router.Authenticate(context.Background(), "ok"); err != nil {
		t.Fatalf("router fallback ok failed: %v", err)
	}
	if _, err := router.Authenticate(context.Background(), "a.b.c"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatalf("router jwt path failed unexpectedly: %v", err)
	}
}

func TestHS256AndJWTAuthenticatorEdgeCases(t *testing.T) {
	if _, err := auth.NewHS256Signer([]byte("short"), "iss", nil); err == nil {
		t.Fatal("short HS256 secret must fail")
	}
	now := time.Unix(1700000000, 0)
	signer, err := auth.NewHS256Signer([]byte(strings.Repeat("a", 32)), "sso.corp", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	signer.WithAudience("eais-api")

	if _, err := signer.Sign(auth.TokenClaims{}); err == nil {
		t.Fatal("Sign without subject must fail")
	}
	if _, err := signer.Verify("not-a-jwt"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("malformed jwt must fail")
	}
	if _, err := signer.Verify("a.b.c"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("bad base64 jwt must fail")
	}

	expiredTok, err := signer.Sign(auth.TokenClaims{Subject: "u-1", Audience: "eais-api", IssuedAt: now.Add(-10 * time.Minute).Unix(), ExpiresAt: now.Add(-5 * time.Minute).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signer.Verify(expiredTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("expired jwt must fail")
	}

	futureTok, _ := signer.Sign(auth.TokenClaims{Subject: "u-1", Audience: "eais-api", IssuedAt: now.Add(5 * time.Minute).Unix(), ExpiresAt: now.Add(15 * time.Minute).Unix()})
	if _, err := signer.Verify(futureTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("future iat jwt must fail")
	}

	wrongAudTok, _ := signer.Sign(auth.TokenClaims{Subject: "u-1", Audience: "other-api", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})
	if _, err := signer.Verify(wrongAudTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("wrong audience jwt must fail")
	}

	otherSigner, _ := auth.NewHS256Signer([]byte(strings.Repeat("b", 32)), "other-iss", func() time.Time { return now })
	wrongSigTok, _ := otherSigner.Sign(auth.TokenClaims{Subject: "u-1", Audience: "eais-api", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})
	if _, err := signer.Verify(wrongSigTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("wrong signature jwt must fail")
	}

	if _, err := auth.NewJWTAuthenticator(nil, nil, nil).Authenticate(context.Background(), "x"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("nil verifier/members must fail")
	}
	members := &stubMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-1|acme":        {TenantID: "acme", Subject: "u-1", Roles: []string{"viewer"}, Active: true},
			"u-inactive|acme": {TenantID: "acme", Subject: "u-inactive", Roles: []string{"viewer"}, Active: false},
		},
		tenants: map[contracts.TenantID]bool{"acme": true},
	}
	authn := auth.NewJWTAuthenticator(signer, members, nil)
	inactTok, _ := signer.Sign(auth.TokenClaims{Subject: "u-inactive", TenantHint: "acme", Audience: "eais-api", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})
	if _, err := authn.Authenticate(context.Background(), inactTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("inactive member must fail")
	}
	delegTokNoStore, _ := signer.Sign(auth.TokenClaims{Subject: "u-1", TenantHint: "acme", Audience: "eais-api", DelegationID: "del-1", AgentID: "bot-1", Scopes: []string{"metrics.read"}, IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})
	if _, err := authn.Authenticate(context.Background(), delegTokNoStore); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("delegated token without delegation store must fail closed")
	}
}

func TestJWKSVerifierAndDelegationEdgeCases(t *testing.T) {
	if _, err := auth.NewJWKSVerifier("", "iss", "aud", nil); err == nil {
		t.Fatal("empty JWKS URL must fail")
	}
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`{"keys":[]}`))
	}))
	defer badSrv.Close()
	jv, err := auth.NewJWKSVerifier(badSrv.URL, "iss", "aud", badSrv.Client())
	if err != nil {
		t.Fatal(err)
	}
	if _, err := jv.Verify("bad"); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("malformed RS256 token must fail")
	}

	signer, _ := auth.NewHS256Signer([]byte(strings.Repeat("z", 32)), "iss", nil)
	store := auth.NewMemoryDelegationStore(nil)
	if _, err := auth.NewDelegationService(nil, store, nil); err == nil {
		t.Fatal("nil signer must fail NewDelegationService")
	}
	if _, err := auth.NewDelegationService(signer, nil, nil); err == nil {
		t.Fatal("nil store must fail NewDelegationService")
	}
	svc, err := auth.NewDelegationService(signer, store, nil)
	if err != nil {
		t.Fatal(err)
	}
	svcPr := contracts.Principal{ID: "svc-1", TenantID: "acme", Kind: contracts.PrincipalService, Roles: []string{"viewer"}}
	if _, err := svc.DelegateToAgent(context.Background(), svcPr, auth.DelegateRequest{AgentID: "bot-1", Scopes: []string{"metrics.read"}}); err == nil {
		t.Fatal("non-human caller must be rejected from delegation")
	}
	human := contracts.Principal{ID: "u-1", TenantID: "acme", Kind: contracts.PrincipalUser, Roles: []string{"viewer"}}
	for _, req := range []auth.DelegateRequest{
		{AgentID: "", Scopes: []string{"metrics.read"}},
		{AgentID: "u-1", Scopes: []string{"metrics.read"}},
		{AgentID: "bot-1", Scopes: nil},
		{AgentID: "bot-1", Scopes: []string{"metrics.read"}, TTLSeconds: -1},
	} {
		if _, err := svc.DelegateToAgent(context.Background(), human, req); err == nil {
			t.Fatalf("expected invalid delegate request %+v to fail", req)
		}
	}
	if err := svc.RevokeDelegation(context.Background(), human, ""); err == nil {
		t.Fatal("empty delegation id must fail RevokeDelegation")
	}
	if err := svc.RevokeDelegation(context.Background(), human, "non-existent"); err != nil {
		t.Fatalf("idempotent revoke of unknown delegation id should not error, got %v", err)
	}
}

func TestJWKSVerifierSignatureMismatchBadPayloadAndMemberCacheFallback(t *testing.T) {
	k1, _ := rsa.GenerateKey(rand.Reader, 2048)
	k2, _ := rsa.GenerateKey(rand.Reader, 2048)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{
				{"kty": "EC", "kid": "ignored"},
				{"kty": "RSA", "kid": "bad-n", "n": "!!!", "e": "AQAB"},
				jwkFromPub("k1", &k1.PublicKey),
			},
		})
	}))
	defer srv.Close()

	jv, err := auth.NewJWKSVerifier(srv.URL, "sso.corp", "eais-api", nil)
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	claims := auth.TokenClaims{Issuer: "sso.corp", Audience: "eais-api", Subject: "u-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()}

	badSig := signRS256(t, k2, "k1", claims)
	if _, err := jv.Verify(badSig); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("RS256 signature mismatch must fail")
	}

	enc := base64.RawURLEncoding
	hsHdr, _ := json.Marshal(map[string]string{"alg": "HS256", "kid": "k1"})
	pay, _ := json.Marshal(claims)
	wrongAlg := enc.EncodeToString(hsHdr) + "." + enc.EncodeToString(pay) + "." + enc.EncodeToString([]byte("sig"))
	if _, err := jv.Verify(wrongAlg); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("non-RS256 alg must fail JWKSVerifier")
	}

	noKidHdr, _ := json.Marshal(map[string]string{"alg": "RS256"})
	noKid := enc.EncodeToString(noKidHdr) + "." + enc.EncodeToString(pay) + "." + enc.EncodeToString([]byte("sig"))
	if _, err := jv.Verify(noKid); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("missing kid must fail JWKSVerifier")
	}

	badJSONSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte("{not-json"))
	}))
	defer badJSONSrv.Close()
	jvBad, _ := auth.NewJWKSVerifier(badJSONSrv.URL, "sso.corp", "eais-api", badJSONSrv.Client())
	if _, err := jvBad.Verify(signRS256(t, k1, "k1", claims)); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("invalid JWKS JSON must fail closed")
	}

	members := &stubMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-scope|acme": {TenantID: "acme", WorkspaceID: "ws-1", Subject: "u-scope", Roles: []string{"viewer"}, EntityScope: "PRJ-A", Active: true},
		},
		tenants: map[contracts.TenantID]bool{"acme": true},
	}
	signer, _ := auth.NewHS256Signer([]byte(strings.Repeat("m", 32)), "sso.corp", nil)
	tok, _ := signer.Sign(auth.TokenClaims{Subject: "u-scope", TenantHint: "acme", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})
	authn := auth.NewJWTAuthenticator(signer, members, nil)
	pr, err := authn.Authenticate(context.Background(), tok)
	if err != nil || pr.Attributes["entity_scope"] != "PRJ-A" || pr.WorkspaceID != "ws-1" {
		t.Fatalf("expected entity_scope & workspace_id populated, got pr=%+v err=%v", pr, err)
	}
	if _, err := authn.Authenticate(context.Background(), tok); err != nil {
		t.Fatalf("cached member hit failed: %v", err)
	}
	if (auth.DelegationRecord{ExpiresAt: now.Add(-time.Minute)}).IsActive(now) {
		t.Fatal("expired delegation record must not be active")
	}
	wrongIssSigner, _ := auth.NewHS256Signer([]byte(strings.Repeat("m", 32)), "wrong-iss", nil)
	wrongIssTok, _ := wrongIssSigner.Sign(auth.TokenClaims{Subject: "u-scope", TenantHint: "acme", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})
	if _, err := signer.Verify(wrongIssTok); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("wrong issuer must fail Verify")
	}
	if _, err := jv.Verify(signRS256(t, k1, "k1", auth.TokenClaims{Issuer: "wrong", Audience: "eais-api", Subject: "u-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(5 * time.Minute).Unix()})); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("RS256 wrong issuer must fail")
	}
	if _, err := jv.Verify(signRS256(t, k1, "k1", auth.TokenClaims{Issuer: "sso.corp", Audience: "eais-api", Subject: "u-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(-time.Minute).Unix()})); !errors.Is(err, auth.ErrUnauthenticated) {
		t.Fatal("RS256 expired token must fail")
	}
}

func TestJWKSVerifierCoalescesConcurrentRefreshAndThrottlesUnknownKid(t *testing.T) {
	k1, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	var hits atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		hits.Add(1)
		time.Sleep(25 * time.Millisecond)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"keys": []map[string]string{jwkFromPub("k1", &k1.PublicKey)},
		})
	}))
	defer srv.Close()

	verifier, err := auth.NewJWKSVerifier(srv.URL, "sso.corp", "eais-api", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	claims := auth.TokenClaims{
		Issuer:     "sso.corp",
		Audience:   "eais-api",
		Subject:    "u-1",
		TenantHint: "acme",
		IssuedAt:   now.Add(-time.Minute).Unix(),
		ExpiresAt:  now.Add(10 * time.Minute).Unix(),
	}
	tok := signRS256(t, k1, "k1", claims)

	var wg sync.WaitGroup
	errs := make(chan error, 30)
	for range 30 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := verifier.Verify(tok)
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("concurrent Verify failed: %v", err)
		}
	}
	if got := hits.Load(); got != 1 {
		t.Fatalf("expected 30 concurrent cold requests to coalesce into 1 JWKS fetch, got %d", got)
	}

	for i := range 20 {
		badTok := signRS256(t, k1, fmt.Sprintf("unknown-kid-%d", i), claims)
		if _, err := verifier.Verify(badTok); !errors.Is(err, auth.ErrUnauthenticated) {
			t.Fatalf("unknown kid %d must fail closed, got %v", i, err)
		}
	}
	if got := hits.Load(); got > 2 {
		t.Fatalf("expected miss refresh cooldown to throttle unknown-kid flood to <=2 total fetches, got %d", got)
	}
}

func TestOIDCMultiAudienceModeInvalidTenantHintAndRevokeOwnership(t *testing.T) {
	var claims auth.TokenClaims
	if err := json.Unmarshal([]byte(`{"iss":"sso","sub":"u1","aud":["other","eais-api"],"exp":9999999999}`), &claims); err != nil {
		t.Fatalf("Unmarshal multi-aud failed: %v", err)
	}
	if claims.Audience != "other" {
		t.Fatalf("expected first aud element in Audience, got %q", claims.Audience)
	}

	invalidPr := contracts.Principal{
		ID:       "agent-1",
		TenantID: "acme",
		Kind:     contracts.PrincipalAgent,
	}
	if err := invalidPr.Validate(); err == nil {
		t.Fatal("Principal.Validate must reject ModeInvalid (standalone PrincipalAgent)")
	}

	ctx := auth.WithTenantHint(context.Background(), "acme")
	if got := auth.TenantHintFrom(ctx); got != "acme" {
		t.Fatalf("TenantHintFrom = %q, want acme", got)
	}

	now := time.Now()
	signer, _ := auth.NewHS256Signer([]byte(strings.Repeat("k", 32)), "sso.corp", nil)
	store := auth.NewMemoryDelegationStore(func() time.Time { return now })
	svc, err := auth.NewDelegationService(signer, store, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	alice := contracts.Principal{ID: "alice", TenantID: "acme", Kind: contracts.PrincipalUser, Roles: []string{"viewer"}}
	bob := contracts.Principal{ID: "bob", TenantID: "acme", Kind: contracts.PrincipalUser, Roles: []string{"viewer"}}
	admin := contracts.Principal{ID: "boss", TenantID: "acme", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	resp, err := svc.DelegateToAgent(context.Background(), alice, auth.DelegateRequest{AgentID: "bot-1", Scopes: []string{"ask.knowledge"}})
	if err != nil {
		t.Fatalf("DelegateToAgent: %v", err)
	}
	if err := svc.RevokeDelegation(context.Background(), resp.Principal, resp.DelegationID); err == nil {
		t.Fatal("delegated agent must NOT be allowed to revoke delegations")
	}
	if err := svc.RevokeDelegation(context.Background(), bob, resp.DelegationID); err == nil {
		t.Fatal("non-owner non-admin user must NOT be allowed to revoke another user's delegation")
	}
	if err := svc.RevokeDelegation(context.Background(), admin, resp.DelegationID); err != nil {
		t.Fatalf("admin should be allowed to revoke delegation, got %v", err)
	}
}

func TestJWTUserTenantSwitchAndDelegationPinning(t *testing.T) {
	now := time.Now().UTC()
	signer, err := auth.NewHS256Signer([]byte("0123456789abcdef0123456789abcdef"), "eais-sso", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	members := &stubMemberLookup{
		members: map[string]auth.MemberRecord{
			"u-multi|acme": {TenantID: "acme", WorkspaceID: "default", Subject: "u-multi", Roles: []string{"admin"}, Active: true},
			"u-multi|beta": {TenantID: "beta", WorkspaceID: "default", Subject: "u-multi", Roles: []string{"director"}, Active: true},
		},
		tenants: map[contracts.TenantID]bool{"acme": true, "beta": true},
	}
	delStore := auth.NewMemoryDelegationStore(func() time.Time { return now })
	svc, err := auth.NewDelegationService(signer, delStore, func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	jwtAuth := auth.NewJWTAuthenticator(signer, members, delStore)

	userTok, err := signer.Sign(auth.TokenClaims{
		Subject:    "u-multi",
		TenantHint: "acme",
		IssuedAt:   now.Unix(),
		ExpiresAt:  now.Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	prDefault, err := jwtAuth.Authenticate(context.Background(), userTok)
	if err != nil || prDefault.TenantID != "acme" {
		t.Fatalf("default tenant = %+v err=%v, want acme", prDefault, err)
	}
	prSwitched, err := jwtAuth.Authenticate(auth.WithTenantHint(context.Background(), "beta"), userTok)
	if err != nil || prSwitched.TenantID != "beta" || prSwitched.Roles[0] != "director" {
		t.Fatalf("switched tenant = %+v err=%v, want beta/director", prSwitched, err)
	}
	if _, err := jwtAuth.Authenticate(auth.WithTenantHint(context.Background(), "gamma"), userTok); err == nil {
		t.Fatal("unauthorized tenant hint gamma must fail closed")
	}

	delResp, err := svc.DelegateToAgent(context.Background(), prDefault, auth.DelegateRequest{AgentID: "bot-1", Scopes: []string{"ask.knowledge"}})
	if err != nil {
		t.Fatal(err)
	}
	prDel, err := jwtAuth.Authenticate(auth.WithTenantHint(context.Background(), "beta"), delResp.AccessToken)
	if err != nil || prDel.TenantID != "acme" {
		t.Fatalf("delegated token must stay pinned to acme, got tenant=%q err=%v", prDel.TenantID, err)
	}
}

func TestHS256RejectsFourSegmentMalformedJWT(t *testing.T) {
	now := time.Now().UTC()
	signer, err := auth.NewHS256Signer([]byte("test-secret-key-at-least-32-bytes-long"), "test-iss", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	valid, err := signer.Sign(auth.TokenClaims{
		Subject:   "u-1",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(time.Hour).Unix(),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := signer.Verify(valid + ".extra"); err == nil {
		t.Fatal("4-segment JWT must be rejected")
	}
}
