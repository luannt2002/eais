package contracts

import (
	"context"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

type TenantMemberRow struct {
	TenantID    corecontracts.TenantID `json:"tenant_id"`
	Subject     string                 `json:"sso_sub"`
	WorkspaceID string                 `json:"workspace_id"`
	Roles       []string               `json:"roles"`
	EntityScope string                 `json:"entity_scope"`
	OrgUnitPath string                 `json:"org_unit_path,omitempty"`
	Status      string                 `json:"status"`
	UpdatedBy   string                 `json:"updated_by,omitempty"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

type BYOKKeyMeta struct {
	Provider    string    `json:"provider"`
	Label       string    `json:"label"`
	Last4       string    `json:"last4"`
	Fingerprint string    `json:"fingerprint"`
	UpdatedBy   string    `json:"updated_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type OrgUnitRow struct {
	TenantID          corecontracts.TenantID `json:"tenant_id"`
	UnitID            string                 `json:"unit_id"`
	Name              string                 `json:"name"`
	ParentID          string                 `json:"parent_id,omitempty"`
	MaterializedPath  string                 `json:"materialized_path"`
	SubordinateAccess string                 `json:"subordinate_access"`
	UpdatedBy         string                 `json:"updated_by,omitempty"`
	UpdatedAt         time.Time              `json:"updated_at"`
}

type ResourceShareRow struct {
	TenantID     corecontracts.TenantID `json:"tenant_id"`
	ShareID      string                 `json:"share_id"`
	ResourceType string                 `json:"resource_type"`
	ResourceID   string                 `json:"resource_id"`
	GranteeSub   string                 `json:"grantee_sub"`
	AccessLevel  string                 `json:"access_level"`
	ExpiresAt    *time.Time             `json:"expires_at,omitempty"`
	GrantedBy    string                 `json:"granted_by"`
	Reason       string                 `json:"reason,omitempty"`
	CreatedAt    time.Time              `json:"created_at"`
}

type WorkspaceRow struct {
	TenantID       corecontracts.TenantID `json:"tenant_id"`
	WorkspaceID    string                 `json:"workspace_id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description,omitempty"`
	OwnerOrgPath   string                 `json:"owner_org_path,omitempty"`
	OwnerRoleLevel int                    `json:"owner_role_level"`
	CreatorRoles   []string               `json:"-"`
	Status         string                 `json:"status"`
	CreatedBy      string                 `json:"created_by,omitempty"`
	GrantedBy      string                 `json:"granted_by,omitempty"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

type WorkspaceMemberRow struct {
	TenantID    corecontracts.TenantID `json:"tenant_id"`
	WorkspaceID string                 `json:"workspace_id"`
	Subject     string                 `json:"sso_sub"`
	Roles       []string               `json:"roles"`
	RoleLevel   int                    `json:"role_level"`
	CRUDRights  []string               `json:"crud_rights"`
	EntityScope string                 `json:"entity_scope"`
	OrgUnitPath string                 `json:"org_unit_path,omitempty"`
	Status      string                 `json:"status"`
	UpdatedBy   string                 `json:"updated_by,omitempty"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

type AgentHarnessConfig struct {
	ModelTier          string   `json:"model_tier"`
	MaxRows            int      `json:"max_rows"`
	TimeoutMs          int      `json:"timeout_ms"`
	RequireApprovalFor []string `json:"require_approval_for"`
	Engine             string   `json:"engine,omitempty"`
	SchemaMode         string   `json:"schema_mode,omitempty"`
	WorkspaceFacts     []string `json:"workspace_facts,omitempty"`
	ToolGuidance       []string `json:"tool_guidance,omitempty"`
	EnabledSkills      []string `json:"enabled_skills,omitempty"`
	MaxPromptChars     int      `json:"max_prompt_chars,omitempty"`
	PIIMaskMode        string   `json:"pii_mask_mode,omitempty"`
	OutOfScopeMessage  string   `json:"out_of_scope_message,omitempty"`
	NoKnowledgeMessage string   `json:"no_knowledge_message,omitempty"`
	CatalogOverride    string   `json:"catalog_override,omitempty"`
	VerificationMode   string   `json:"verification_mode,omitempty"`
	NoCJKLeak          bool     `json:"no_cjk_leak,omitempty"`
}

type AgentRow struct {
	TenantID       corecontracts.TenantID `json:"tenant_id"`
	WorkspaceID    string                 `json:"workspace_id"`
	AgentID        string                 `json:"agent_id"`
	Name           string                 `json:"name"`
	Description    string                 `json:"description,omitempty"`
	AgentType      string                 `json:"agent_type"`
	SystemPrompt   string                 `json:"system_prompt,omitempty"`
	HarnessConfig  AgentHarnessConfig     `json:"harness_config"`
	CRUDRights     []string               `json:"crud_rights"`
	Status         string                 `json:"status"`
	OwnerSub       string                 `json:"owner_sub"`
	OwnerRoleLevel int                    `json:"owner_role_level"`
	GrantedBy      string                 `json:"granted_by,omitempty"`
	CreatedAt      time.Time              `json:"created_at"`
	UpdatedAt      time.Time              `json:"updated_at"`
}

type DataSourceRow struct {
	TenantID        corecontracts.TenantID `json:"tenant_id"`
	WorkspaceID     string                 `json:"workspace_id"`
	AgentID         string                 `json:"agent_id"`
	SourceID        string                 `json:"source_id"`
	Name            string                 `json:"name"`
	SourceType      string                 `json:"source_type"`
	Engine          string                 `json:"engine,omitempty"`
	Config          map[string]any         `json:"config"`
	EncryptedSecret string                 `json:"-"`
	HasSecret       bool                   `json:"has_secret"`
	Status          string                 `json:"status"`
	CreatedBy       string                 `json:"created_by"`
	CreatedAt       time.Time              `json:"created_at"`
	UpdatedAt       time.Time              `json:"updated_at"`
}

type TenantMemberStore interface {
	ListTenantMembers(ctx context.Context, tenantID corecontracts.TenantID) ([]TenantMemberRow, error)
	UpsertTenantMember(ctx context.Context, tenantID corecontracts.TenantID, m TenantMemberRow) (TenantMemberRow, error)
	DeleteTenantMember(ctx context.Context, tenantID corecontracts.TenantID, subject string) (int64, error)
}

type BYOKKeyStore interface {
	ListBYOKKeys(ctx context.Context, tenantID corecontracts.TenantID) ([]BYOKKeyMeta, error)
	UpsertBYOKKey(ctx context.Context, tenantID corecontracts.TenantID, provider, label, ciphertext, last4, fingerprint, actor string) (BYOKKeyMeta, error)
	DeleteBYOKKey(ctx context.Context, tenantID corecontracts.TenantID, provider string) (int64, error)
}

type OrgUnitStore interface {
	ListOrgUnits(ctx context.Context, tenantID corecontracts.TenantID) ([]OrgUnitRow, error)
	UpsertOrgUnit(ctx context.Context, tenantID corecontracts.TenantID, u OrgUnitRow) (OrgUnitRow, error)
	DeleteOrgUnit(ctx context.Context, tenantID corecontracts.TenantID, unitID string) (int64, error)
}

type ResourceShareStore interface {
	ListResourceShares(ctx context.Context, tenantID corecontracts.TenantID, resourceType, resourceID string) ([]ResourceShareRow, error)
	ListSharesForGrantee(ctx context.Context, tenantID corecontracts.TenantID, granteeSub, resourceType, resourceID string) ([]ResourceShareRow, error)
	UpsertResourceShare(ctx context.Context, tenantID corecontracts.TenantID, sh ResourceShareRow) (ResourceShareRow, error)
	DeleteResourceShare(ctx context.Context, tenantID corecontracts.TenantID, shareID string) (int64, error)
}

type WorkspaceStore interface {
	LookupMemberOrgPath(ctx context.Context, tenantID corecontracts.TenantID, subject string) (string, error)
	CanAccessWorkspace(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) (bool, error)
	GetWorkspaceStatus(ctx context.Context, tenantID corecontracts.TenantID, workspaceID string) (string, bool, error)
	GetWorkspaceMember(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, subject string) (WorkspaceMemberRow, bool, error)
	ListVisibleWorkspaces(ctx context.Context, tenantID corecontracts.TenantID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) ([]WorkspaceRow, error)
	UpsertWorkspace(ctx context.Context, tenantID corecontracts.TenantID, w WorkspaceRow) (WorkspaceRow, error)
	DeleteWorkspace(ctx context.Context, tenantID corecontracts.TenantID, workspaceID string) (int64, error)
	ListWorkspaceMembers(ctx context.Context, tenantID corecontracts.TenantID, workspaceID string) ([]WorkspaceMemberRow, error)
	UpsertWorkspaceMember(ctx context.Context, tenantID corecontracts.TenantID, workspaceID string, m WorkspaceMemberRow) (WorkspaceMemberRow, error)
	DeleteWorkspaceMember(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, subject string) (int64, error)
}

type AgentStore interface {
	ListVisibleAgents(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, subject string, actorRoleLevel int, fullScope bool) ([]AgentRow, error)
	GetAgent(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID string) (AgentRow, bool, error)
	UpsertAgent(ctx context.Context, tenantID corecontracts.TenantID, a AgentRow) (AgentRow, error)
	DeleteAgent(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID string) (int64, error)
}

type DataSourceStore interface {
	ListAgentDataSources(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID string) ([]DataSourceRow, error)
	GetAgentDataSourceSecret(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID, sourceID string) (DataSourceRow, bool, error)
	UpsertAgentDataSource(ctx context.Context, tenantID corecontracts.TenantID, ds DataSourceRow) (DataSourceRow, error)
	DeleteAgentDataSource(ctx context.Context, tenantID corecontracts.TenantID, workspaceID, agentID, sourceID string) (int64, error)
}
