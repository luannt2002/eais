package contracts

import (
	"context"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

const AgentKeyPrefix = "eais_ak_"

type AgentKeyMeta struct {
	ID          string                 `json:"id"`
	TenantID    corecontracts.TenantID `json:"tenant_id"`
	WorkspaceID string                 `json:"workspace_id,omitempty"`
	AgentID     string                 `json:"agent_id,omitempty"`
	OwnerSub    string                 `json:"owner_sub"`
	Name        string                 `json:"name"`
	KeyPrefix   string                 `json:"key_prefix"`
	Scopes      []string               `json:"scopes"`
	CreatedAt   time.Time              `json:"created_at"`
	LastUsedAt  *time.Time             `json:"last_used_at,omitempty"`
	RevokedAt   *time.Time             `json:"revoked_at,omitempty"`
}

type CreatedAgentKey struct {
	AgentKeyMeta
	PlaintextKey string `json:"api_key"`
}

type AgentKeyStore interface {
	CreateAgentKey(ctx context.Context, tenantID corecontracts.TenantID, ownerSub, name string, scopes []string) (CreatedAgentKey, error)
	ListAgentKeys(ctx context.Context, tenantID corecontracts.TenantID) ([]AgentKeyMeta, error)
	RevokeAgentKey(ctx context.Context, tenantID corecontracts.TenantID, id string) (int64, error)
	AuthenticateAgentKey(ctx context.Context, rawKey string) (corecontracts.Principal, error)
}

type ScopedAgentKeyStore interface {
	CreateScopedAgentKey(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID, ownerSub, name string, scopes []string) (CreatedAgentKey, error)
	ListScopedAgentKeys(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID string) ([]AgentKeyMeta, error)
	RevokeScopedAgentKey(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID, keyID string) (int64, error)
}

type SessionRevocationStore interface {
	RevokeSubjectSessions(ctx context.Context, tenantID corecontracts.TenantID, subject, revokedBy string) (time.Time, error)
	SubjectRevokedBefore(ctx context.Context, tenantID corecontracts.TenantID, subject string) (time.Time, bool, error)
}
