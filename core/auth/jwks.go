package auth

import (
	"crypto"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rsa"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"math/big"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/sync/singleflight"
)

const (
	jwtAlgRS256              = "RS256"
	jwtAlgES256              = "ES256"
	defaultJWKSTTL           = time.Hour
	defaultMissRefreshWindow = 30 * time.Second
	maxJWKSBodyBytes         = 256 << 10
	defaultJWKSTimeout       = 5 * time.Second
)

type jwksDocument struct {
	Keys []jwkKey `json:"keys"`
}

type jwkKey struct {
	Kty string `json:"kty"`
	Kid string `json:"kid"`
	Alg string `json:"alg"`
	Use string `json:"use"`
	N   string `json:"n"`
	E   string `json:"e"`
	Crv string `json:"crv"`
	X   string `json:"x"`
	Y   string `json:"y"`
}

type JWKSVerifier struct {
	url               string
	issuer            string
	audience          string
	ttl               time.Duration
	missRefreshWindow time.Duration
	client            *http.Client
	now               func() time.Time
	refreshGroup      singleflight.Group
	mu                sync.RWMutex
	keys              map[string]crypto.PublicKey
	fetchedAt         time.Time
	lastMissRefreshAt time.Time
}

func NewJWKSVerifier(jwksURL, issuer, audience string, client *http.Client) (*JWKSVerifier, error) {
	if strings.TrimSpace(jwksURL) == "" {
		return nil, fmt.Errorf("jwks verifier: url is required")
	}
	if client == nil {
		client = &http.Client{Timeout: defaultJWKSTimeout}
	}
	return &JWKSVerifier{
		url:               strings.TrimSpace(jwksURL),
		issuer:            strings.TrimSpace(issuer),
		audience:          strings.TrimSpace(audience),
		ttl:               defaultJWKSTTL,
		missRefreshWindow: defaultMissRefreshWindow,
		client:            client,
		now:               time.Now,
		keys:              map[string]crypto.PublicKey{},
	}, nil
}

func (v *JWKSVerifier) Verify(token string) (TokenClaims, error) {
	headerPart, payloadPart, sigPart, ok := splitJWT(token)
	if !ok {
		return TokenClaims{}, fmt.Errorf("%w: invalid jwt format", ErrUnauthenticated)
	}
	enc := base64.RawURLEncoding
	hdrBytes, err := enc.DecodeString(headerPart)
	if err != nil {
		return TokenClaims{}, fmt.Errorf("%w: corrupted jwt header", ErrUnauthenticated)
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || (hdr.Alg != jwtAlgRS256 && hdr.Alg != jwtAlgES256) || hdr.Kid == "" {
		return TokenClaims{}, fmt.Errorf("%w: unsupported jwt algorithm or missing kid", ErrUnauthenticated)
	}
	pub, err := v.keyFor(hdr.Kid)
	if err != nil {
		return TokenClaims{}, fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	sigBytes, err := enc.DecodeString(sigPart)
	if err != nil {
		return TokenClaims{}, fmt.Errorf("%w: corrupted jwt signature", ErrUnauthenticated)
	}
	digest := sha256.Sum256([]byte(headerPart + "." + payloadPart))
	if err := verifyJWKSSignature(hdr.Alg, pub, digest[:], sigBytes); err != nil {
		return TokenClaims{}, fmt.Errorf("%w: %v", ErrUnauthenticated, err)
	}
	payBytes, err := enc.DecodeString(payloadPart)
	if err != nil {
		return TokenClaims{}, fmt.Errorf("%w: corrupted jwt payload", ErrUnauthenticated)
	}
	var claims TokenClaims
	if err := json.Unmarshal(payBytes, &claims); err != nil {
		return TokenClaims{}, fmt.Errorf("%w: failed to decode claims", ErrUnauthenticated)
	}
	if err := validateStandardClaims(claims, v.issuer, v.audience, v.now()); err != nil {
		return TokenClaims{}, err
	}
	return claims, nil
}

func verifyJWKSSignature(alg string, pub crypto.PublicKey, digest, sigBytes []byte) error {
	switch alg {
	case jwtAlgRS256:
		rsaPub, ok := pub.(*rsa.PublicKey)
		if !ok {
			return fmt.Errorf("jwt key type mismatch for RS256")
		}
		if err := rsa.VerifyPKCS1v15(rsaPub, crypto.SHA256, digest, sigBytes); err != nil {
			return fmt.Errorf("jwt signature mismatch")
		}
		return nil
	case jwtAlgES256:
		ecPub, ok := pub.(*ecdsa.PublicKey)
		if !ok {
			return fmt.Errorf("jwt key type mismatch for ES256")
		}
		if len(sigBytes) != 64 {
			return fmt.Errorf("invalid ES256 signature length")
		}
		r := new(big.Int).SetBytes(sigBytes[:32])
		s := new(big.Int).SetBytes(sigBytes[32:])
		if !ecdsa.Verify(ecPub, digest, r, s) {
			return fmt.Errorf("jwt signature mismatch")
		}
		return nil
	default:
		return fmt.Errorf("unsupported jwt algorithm")
	}
}

func (v *JWKSVerifier) keyFor(kid string) (crypto.PublicKey, error) {
	now := v.now()
	v.mu.RLock()
	expired := v.fetchedAt.IsZero() || now.Sub(v.fetchedAt) >= v.ttl
	pub := v.keys[kid]
	missCooldown := !expired && !v.lastMissRefreshAt.IsZero() && now.Sub(v.lastMissRefreshAt) < v.missRefreshWindow
	v.mu.RUnlock()
	if !expired && pub != nil {
		return pub, nil
	}
	if !expired && missCooldown {
		return nil, fmt.Errorf("jwks key %q not found", kid)
	}
	if err := v.coalescedRefresh(!expired); err != nil {
		return nil, err
	}
	v.mu.RLock()
	pub = v.keys[kid]
	v.mu.RUnlock()
	if pub == nil {
		return nil, fmt.Errorf("jwks key %q not found", kid)
	}
	return pub, nil
}

func (v *JWKSVerifier) coalescedRefresh(isMissRefresh bool) error {
	_, err, _ := v.refreshGroup.Do("jwks", func() (any, error) {
		if isMissRefresh {
			v.mu.Lock()
			v.lastMissRefreshAt = v.now()
			v.mu.Unlock()
		}
		return nil, v.refresh()
	})
	return err
}

func (v *JWKSVerifier) refresh() error {
	resp, err := v.client.Get(v.url)
	if err != nil {
		return fmt.Errorf("fetch jwks: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("fetch jwks: status %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxJWKSBodyBytes))
	if err != nil {
		return fmt.Errorf("read jwks: %w", err)
	}
	var doc jwksDocument
	if err := json.Unmarshal(body, &doc); err != nil {
		return fmt.Errorf("decode jwks: %w", err)
	}
	parsed := make(map[string]crypto.PublicKey, len(doc.Keys))
	for _, k := range doc.Keys {
		if k.Kid == "" {
			continue
		}
		if k.Use != "" && k.Use != "sig" {
			continue
		}
		switch k.Kty {
		case "RSA":
			if k.Alg != "" && k.Alg != jwtAlgRS256 {
				continue
			}
			if pub, err := parseRSAPublicKey(k.N, k.E); err == nil {
				parsed[k.Kid] = pub
			}
		case "EC":
			if k.Alg != "" && k.Alg != jwtAlgES256 {
				continue
			}
			if k.Crv == "P-256" {
				if pub, err := parseECP256PublicKey(k.X, k.Y); err == nil {
					parsed[k.Kid] = pub
				}
			}
		}
	}
	if len(parsed) == 0 {
		return fmt.Errorf("jwks contains no valid RSA or EC P-256 keys")
	}
	v.mu.Lock()
	v.keys = parsed
	v.fetchedAt = v.now()
	v.mu.Unlock()
	return nil
}

func parseRSAPublicKey(nB64, eB64 string) (*rsa.PublicKey, error) {
	nb, err := base64.RawURLEncoding.DecodeString(nB64)
	if err != nil || len(nb) == 0 {
		return nil, fmt.Errorf("invalid modulus")
	}
	eb, err := base64.RawURLEncoding.DecodeString(eB64)
	if err != nil || len(eb) == 0 {
		return nil, fmt.Errorf("invalid exponent")
	}
	n := new(big.Int).SetBytes(nb)
	e := new(big.Int).SetBytes(eb)
	if !e.IsInt64() || e.Int64() <= 1 {
		return nil, fmt.Errorf("invalid exponent value")
	}
	return &rsa.PublicKey{N: n, E: int(e.Int64())}, nil
}

func parseECP256PublicKey(xB64, yB64 string) (*ecdsa.PublicKey, error) {
	xb, err := base64.RawURLEncoding.DecodeString(xB64)
	if err != nil || len(xb) == 0 {
		return nil, fmt.Errorf("invalid x coordinate")
	}
	yb, err := base64.RawURLEncoding.DecodeString(yB64)
	if err != nil || len(yb) == 0 {
		return nil, fmt.Errorf("invalid y coordinate")
	}
	curve := elliptic.P256()
	x := new(big.Int).SetBytes(xb)
	y := new(big.Int).SetBytes(yb)
	if !curve.IsOnCurve(x, y) {
		return nil, fmt.Errorf("ec point is not on P-256 curve")
	}
	return &ecdsa.PublicKey{Curve: curve, X: x, Y: y}, nil
}
