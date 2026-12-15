package auth

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

type TokenClaims struct {
	Issuer       string   `json:"iss"`
	Subject      string   `json:"sub"`
	Audience     string   `json:"aud,omitempty"`
	audiences    []string `json:"-"`
	TenantHint   string   `json:"tenant_id,omitempty"`
	Roles        []string `json:"roles,omitempty"`
	DelegationID string   `json:"did,omitempty"`
	AgentID      string   `json:"aid,omitempty"`
	Scopes       []string `json:"scopes,omitempty"`
	IssuedAt     int64    `json:"iat"`
	ExpiresAt    int64    `json:"exp"`
}

func (c *TokenClaims) UnmarshalJSON(data []byte) error {
	type rawClaims struct {
		Issuer       string          `json:"iss"`
		Subject      string          `json:"sub"`
		Audience     json.RawMessage `json:"aud,omitempty"`
		TenantHint   string          `json:"tenant_id,omitempty"`
		Roles        []string        `json:"roles,omitempty"`
		DelegationID string          `json:"did,omitempty"`
		AgentID      string          `json:"aid,omitempty"`
		Scopes       []string        `json:"scopes,omitempty"`
		IssuedAt     int64           `json:"iat"`
		ExpiresAt    int64           `json:"exp"`
	}
	var raw rawClaims
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	c.Issuer = raw.Issuer
	c.Subject = raw.Subject
	c.TenantHint = raw.TenantHint
	c.Roles = raw.Roles
	c.DelegationID = raw.DelegationID
	c.AgentID = raw.AgentID
	c.Scopes = raw.Scopes
	c.IssuedAt = raw.IssuedAt
	c.ExpiresAt = raw.ExpiresAt
	c.Audience = ""
	c.audiences = nil
	if len(raw.Audience) == 0 || string(raw.Audience) == "null" {
		return nil
	}
	var single string
	if err := json.Unmarshal(raw.Audience, &single); err == nil {
		c.Audience = single
		if single != "" {
			c.audiences = []string{single}
		}
		return nil
	}
	var multi []string
	if err := json.Unmarshal(raw.Audience, &multi); err != nil {
		return err
	}
	c.audiences = multi
	if len(multi) > 0 {
		c.Audience = multi[0]
	}
	return nil
}

func (c TokenClaims) hasAudience(expected string) bool {
	if expected == "" {
		return true
	}
	if len(c.audiences) > 0 {
		return slices.Contains(c.audiences, expected)
	}
	return c.Audience == expected
}

type tenantHintCtxKey struct{}

func WithTenantHint(ctx context.Context, tenantHint contracts.TenantID) context.Context {
	trimmed := contracts.TenantID(strings.TrimSpace(string(tenantHint)))
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, tenantHintCtxKey{}, trimmed)
}

func TenantHintFrom(ctx context.Context) contracts.TenantID {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(tenantHintCtxKey{}).(contracts.TenantID)
	return v
}
