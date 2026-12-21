package contracts

import (
	"context"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
)

type ConfigDraftRecord struct {
	TenantID    corecontracts.TenantID `json:"tenant_id"`
	BaseVersion int                    `json:"base_version"`
	Bundle      overlay.ConfigBundle   `json:"bundle"`
	UpdatedAt   time.Time              `json:"updated_at"`
}

type ConfigDraftStore interface {
	GetConfigDraft(ctx context.Context, tenantID corecontracts.TenantID) (ConfigDraftRecord, bool, error)
	SaveConfigDraft(ctx context.Context, tenantID corecontracts.TenantID, baseVersion int, bundle overlay.ConfigBundle) error
	DiscardConfigDraft(ctx context.Context, tenantID corecontracts.TenantID) error
	PublishConfigDraft(ctx context.Context, tenantID corecontracts.TenantID, expectedBase int) (overlay.VersionSnapshot, error)
}

type ConfigVersionStore interface {
	ListConfigVersions(ctx context.Context, tenantID corecontracts.TenantID, limit int) ([]overlay.VersionSnapshot, error)
	RollbackConfigVersion(ctx context.Context, tenantID corecontracts.TenantID, targetVersion int, actor string) (overlay.VersionSnapshot, error)
}
