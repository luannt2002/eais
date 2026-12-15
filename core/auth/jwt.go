package auth

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

const (
	jwtAlgHS256         = "HS256"
	minHS256SecretBytes = 32
	jwtClockSkewSeconds = 60
)

type jwtHeader struct {
	Alg string `json:"alg"`
	Typ string `json:"typ"`
	Kid string `json:"kid,omitempty"`
}

type TokenVerifier interface {
	Verify(token string) (TokenClaims, error)
}

type TokenCodec interface {
	TokenVerifier
	Sign(claims TokenClaims) (string, error)
}

type MemberRecord struct {
	TenantID    contracts.TenantID
	WorkspaceID contracts.WorkspaceID
	Subject     string
	Roles       []string
	EntityScope string
	Active      bool
}

type MemberLookup interface {
	LookupMember(ctx context.Context, subject string, tenantHint contracts.TenantID) (MemberRecord, bool, error)
	TenantActive(ctx context.Context, tenantID contracts.TenantID) (bool, error)
}

type MemberLister interface {
	ListMemberships(ctx context.Context, subject string) ([]MemberRecord, error)
}

type HS256Signer struct {
	secret   []byte
	issuer   string
	audience string
	now      func() time.Time
}

func NewHS256Signer(secret []byte, issuer string, now func() time.Time) (*HS256Signer, error) {
	if len(secret) < minHS256SecretBytes {
		return nil, fmt.Errorf("jwt signer: HS256 secret must be at least %d bytes", minHS256SecretBytes)
	}
	if now == nil {
		now = time.Now
	}
	cp := make([]byte, len(secret))
	copy(cp, secret)
	return &HS256Signer{secret: cp, issuer: issuer, now: now}, nil
}

func (s *HS256Signer) WithAudience(aud string) *HS256Signer {
	s.audience = strings.TrimSpace(aud)
	return s
}

func (s *HS256Signer) Sign(claims TokenClaims) (string, error) {
	if strings.TrimSpace(claims.Subject) == "" {
		return "", fmt.Errorf("jwt sign: sub is required")
	}
	if claims.ExpiresAt <= 0 {
		return "", fmt.Errorf("jwt sign: exp is required")
	}
	if claims.IssuedAt > 0 && claims.IssuedAt >= claims.ExpiresAt {
		return "", fmt.Errorf("jwt sign: iat must be before exp")
	}
	if claims.Issuer == "" {
		claims.Issuer = s.issuer
	}
	if claims.Audience == "" {
		claims.Audience = s.audience
	}
	hdrJSON, err := json.Marshal(jwtHeader{Alg: jwtAlgHS256, Typ: "JWT"})
	if err != nil {
		return "", err
	}
	payJSON, err := json.Marshal(claims)
	if err != nil {
		return "", err
	}
	enc := base64.RawURLEncoding
	signingInput := enc.EncodeToString(hdrJSON) + "." + enc.EncodeToString(payJSON)
	return signingInput + "." + enc.EncodeToString(s.mac(signingInput)), nil
}

func (s *HS256Signer) Verify(token string) (TokenClaims, error) {
	headerPart, payloadPart, sigPart, ok := splitJWT(token)
	if !ok {
		return TokenClaims{}, fmt.Errorf("%w: invalid jwt format", ErrUnauthenticated)
	}
	if err := s.verifyHeaderAndSignature(headerPart, payloadPart, sigPart); err != nil {
		return TokenClaims{}, err
	}
	payBytes, err := base64.RawURLEncoding.DecodeString(payloadPart)
	if err != nil {
		return TokenClaims{}, fmt.Errorf("%w: corrupted jwt payload", ErrUnauthenticated)
	}
	var claims TokenClaims
	if err := json.Unmarshal(payBytes, &claims); err != nil {
		return TokenClaims{}, fmt.Errorf("%w: failed to decode claims", ErrUnauthenticated)
	}
	if err := validateStandardClaims(claims, s.issuer, s.audience, s.now()); err != nil {
		return TokenClaims{}, err
	}
	return claims, nil
}

func splitJWT(token string) (header, payload, sig string, ok bool) {
	header, rest, ok := strings.Cut(token, ".")
	if !ok {
		return "", "", "", false
	}
	payload, sig, ok = strings.Cut(rest, ".")
	if !ok || strings.Contains(sig, ".") {
		return "", "", "", false
	}
	return header, payload, sig, true
}

func (s *HS256Signer) verifyHeaderAndSignature(headerPart, payloadPart, sigPart string) error {
	enc := base64.RawURLEncoding
	hdrBytes, err := enc.DecodeString(headerPart)
	if err != nil {
		return fmt.Errorf("%w: corrupted jwt header", ErrUnauthenticated)
	}
	var hdr jwtHeader
	if err := json.Unmarshal(hdrBytes, &hdr); err != nil || hdr.Alg != jwtAlgHS256 {
		return fmt.Errorf("%w: unsupported jwt algorithm", ErrUnauthenticated)
	}
	sigBytes, err := enc.DecodeString(sigPart)
	if err != nil {
		return fmt.Errorf("%w: corrupted jwt signature", ErrUnauthenticated)
	}
	if !hmac.Equal(sigBytes, s.mac(headerPart+"."+payloadPart)) {
		return fmt.Errorf("%w: jwt signature mismatch", ErrUnauthenticated)
	}
	return nil
}

func validateStandardClaims(claims TokenClaims, issuer, audience string, now time.Time) error {
	if strings.TrimSpace(claims.Subject) == "" {
		return fmt.Errorf("%w: token missing sub", ErrUnauthenticated)
	}
	if claims.ExpiresAt <= 0 {
		return fmt.Errorf("%w: token missing exp", ErrUnauthenticated)
	}
	if claims.IssuedAt > 0 && claims.IssuedAt >= claims.ExpiresAt {
		return fmt.Errorf("%w: token has iat >= exp", ErrUnauthenticated)
	}
	nowUnix := now.Unix()
	if claims.IssuedAt > nowUnix+jwtClockSkewSeconds {
		return fmt.Errorf("%w: token iat is in the future", ErrUnauthenticated)
	}
	if nowUnix >= claims.ExpiresAt {
		return fmt.Errorf("%w: token expired", ErrUnauthenticated)
	}
	if issuer != "" && claims.Issuer != issuer {
		return fmt.Errorf("%w: issuer mismatch", ErrUnauthenticated)
	}
	if audience != "" && !claims.hasAudience(audience) {
		return fmt.Errorf("%w: audience mismatch", ErrUnauthenticated)
	}
	return nil
}

func (s *HS256Signer) mac(signingInput string) []byte {
	h := hmac.New(sha256.New, s.secret)
	h.Write([]byte(signingInput))
	return h.Sum(nil)
}

type JWTAuthenticator struct {
	verifier    TokenVerifier
	members     MemberLookup
	delegations DelegationStore
	now         func() time.Time
}

func NewJWTAuthenticator(verifier TokenVerifier, members MemberLookup, delegations DelegationStore) *JWTAuthenticator {
	return &JWTAuthenticator{
		verifier:    verifier,
		members:     members,
		delegations: delegations,
		now:         time.Now,
	}
}

func (a *JWTAuthenticator) Authenticate(ctx context.Context, token string) (contracts.Principal, error) {
	if a == nil || a.verifier == nil || a.members == nil {
		return contracts.Principal{}, ErrUnauthenticated
	}
	claims, err := a.verifier.Verify(token)
	if err != nil {
		return contracts.Principal{}, err
	}
	var tenantHint contracts.TenantID
	if claims.DelegationID != "" {
		tenantHint = contracts.TenantID(strings.TrimSpace(claims.TenantHint))
	} else {
		tenantHint = TenantHintFrom(ctx)
		if tenantHint == "" {
			tenantHint = contracts.TenantID(strings.TrimSpace(claims.TenantHint))
		}
	}
	member, ok, err := a.members.LookupMember(ctx, claims.Subject, tenantHint)
	if err != nil {
		return contracts.Principal{}, err
	}
	if !ok || !member.Active {
		return contracts.Principal{}, fmt.Errorf("%w: user is not an active member of tenant", ErrUnauthenticated)
	}
	active, err := a.members.TenantActive(ctx, member.TenantID)
	if err != nil {
		return contracts.Principal{}, err
	}
	if !active {
		return contracts.Principal{}, fmt.Errorf("%w: tenant is suspended", ErrUnauthenticated)
	}
	pr := buildPrincipal(member)
	if claims.DelegationID != "" {
		if a.delegations == nil {
			return contracts.Principal{}, fmt.Errorf("%w: delegation store unavailable", ErrUnauthenticated)
		}
		tenantCtx := contracts.WithTenant(ctx, member.TenantID)
		rec, err := a.delegations.GetDelegation(tenantCtx, claims.DelegationID)
		if err != nil || !rec.IsActive(a.now()) || rec.TenantID != member.TenantID || rec.Subject != member.Subject {
			return contracts.Principal{}, fmt.Errorf("%w: delegation invalid or revoked", ErrUnauthenticated)
		}
		pr.ActedBy = &contracts.Actor{
			ID:           rec.AgentID,
			Kind:         contracts.PrincipalAgent,
			DelegationID: rec.ID,
			Scopes:       contracts.NormalizeScopes(rec.Scopes),
		}
	}
	if err := pr.Validate(); err != nil {
		return contracts.Principal{}, err
	}
	return pr.Clone(), nil
}

func buildPrincipal(m MemberRecord) contracts.Principal {
	ws := m.WorkspaceID
	if ws == "" {
		ws = contracts.DefaultWorkspaceID
	}
	var attrs map[string]string
	if m.EntityScope != "" {
		attrs = map[string]string{"entity_scope": m.EntityScope}
	}
	return contracts.Principal{
		ID:          m.Subject,
		TenantID:    m.TenantID,
		WorkspaceID: ws,
		Kind:        contracts.PrincipalUser,
		Roles:       m.Roles,
		Attributes:  attrs,
	}
}
