package contracts

import (
	"context"
	"encoding/json"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

type SheetOpsAssetRow struct {
	TenantID     string          `json:"tenant_id"`
	AssetKind    string          `json:"asset_kind"`
	AssetName    string          `json:"asset_name"`
	ContentJSON  json.RawMessage `json:"content_json,omitempty"`
	ContentBytes []byte          `json:"-"`
	UpdatedBy    string          `json:"updated_by,omitempty"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type SheetOpsAssetStore interface {
	ListSheetOpsAssetNames(ctx context.Context, tenantID corecontracts.TenantID, kind string) ([]string, error)
	GetSheetOpsAsset(ctx context.Context, tenantID corecontracts.TenantID, kind, name string) (SheetOpsAssetRow, bool, error)
	UpsertSheetOpsAsset(ctx context.Context, tenantID corecontracts.TenantID, row SheetOpsAssetRow) error
	DeleteSheetOpsAsset(ctx context.Context, tenantID corecontracts.TenantID, kind, name string) error
}
