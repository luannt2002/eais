package auth

import (
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestJWKSVerifierSupportsES256(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := base64.RawURLEncoding
	xb := make([]byte, 32)
	yb := make([]byte, 32)
	priv.PublicKey.X.FillBytes(xb)
	priv.PublicKey.Y.FillBytes(yb)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_ = json.NewEncoder(w).Encode(jwksDocument{
			Keys: []jwkKey{{
				Kty: "EC",
				Kid: "ec-key-1",
				Alg: "ES256",
				Use: "sig",
				Crv: "P-256",
				X:   enc.EncodeToString(xb),
				Y:   enc.EncodeToString(yb),
			}},
		})
	}))
	defer srv.Close()

	now := time.Now().UTC()
	hdrJSON, _ := json.Marshal(jwtHeader{Alg: "ES256", Typ: "JWT", Kid: "ec-key-1"})
	payJSON, _ := json.Marshal(TokenClaims{
		Issuer:    "idp-ec",
		Subject:   "user-ec-1",
		Audience:  "eais",
		IssuedAt:  now.Unix(),
		ExpiresAt: now.Add(time.Hour).Unix(),
	})
	signingInput := enc.EncodeToString(hdrJSON) + "." + enc.EncodeToString(payJSON)
	digest := sha256.Sum256([]byte(signingInput))
	r, s, err := ecdsa.Sign(rand.Reader, priv, digest[:])
	if err != nil {
		t.Fatal(err)
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	s.FillBytes(sig[32:])
	token := signingInput + "." + enc.EncodeToString(sig)

	jv, err := NewJWKSVerifier(srv.URL, "idp-ec", "eais", srv.Client())
	if err != nil {
		t.Fatal(err)
	}
	claims, err := jv.Verify(token)
	if err != nil || claims.Subject != "user-ec-1" {
		t.Fatalf("ES256 JWKS verification failed: claims=%+v err=%v", claims, err)
	}
}

func TestMultiTokenVerifierSupportsMultipleSigners(t *testing.T) {
	if NewMultiTokenVerifier(nil) != nil {
		t.Fatalf("expected nil when no verifiers given")
	}
	now := time.Now().UTC()
	s1, err := NewHS256Signer([]byte("0123456789abcdef0123456789abcdef"), "idp-a", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	s2, err := NewHS256Signer([]byte("fedcba9876543210fedcba9876543210"), "delegation-b", func() time.Time { return now })
	if err != nil {
		t.Fatal(err)
	}
	tok1, err := s1.Sign(TokenClaims{Subject: "user-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}
	tok2, err := s2.Sign(TokenClaims{Subject: "user-1", AgentID: "agent-1", DelegationID: "d-1", IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Hour).Unix()})
	if err != nil {
		t.Fatal(err)
	}

	mv := NewMultiTokenVerifier(s1, s2)
	c1, err := mv.Verify(tok1)
	if err != nil || c1.Issuer != "idp-a" {
		t.Fatalf("expected tok1 verified via s1, got %+v err=%v", c1, err)
	}
	c2, err := mv.Verify(tok2)
	if err != nil || c2.Issuer != "delegation-b" || c2.AgentID != "agent-1" {
		t.Fatalf("expected tok2 verified via s2, got %+v err=%v", c2, err)
	}
	if _, err := mv.Verify("bad.token.here"); err == nil {
		t.Fatalf("expected invalid token to fail")
	}
}
