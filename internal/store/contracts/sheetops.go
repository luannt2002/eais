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

type SheetOpsRunRow struct {
	ID           string          `json:"id"`
	TenantID     string          `json:"tenant_id"`
	UserID       string          `json:"user_id,omitempty"`
	Action       string          `json:"action"`
	SourceName   string          `json:"source_name,omitempty"`
	FileSHA256   string          `json:"file_sha256,omitempty"`
	OK           bool            `json:"ok"`
	ErrorCount   int             `json:"error_count"`
	WarningCount int             `json:"warning_count"`
	SummaryJSON  json.RawMessage `json:"summary_json,omitempty"`
	Status       string          `json:"status"`
	CreatedAt    time.Time       `json:"created_at"`
}

type SheetOpsScenarioRow struct {
	ID          string          `json:"id"`
	TenantID    string          `json:"tenant_id"`
	Label       string          `json:"label"`
	Mode        string          `json:"mode"`
	PayloadJSON json.RawMessage `json:"payload_json"`
	ResultJSON  json.RawMessage `json:"result_json"`
	Status      string          `json:"status"`
	UpdatedBy   string          `json:"updated_by,omitempty"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type SheetOpsHistoryStore interface {
	RecordSheetOpsRun(ctx context.Context, tenantID corecontracts.TenantID, row SheetOpsRunRow) error
	ListSheetOpsRuns(ctx context.Context, tenantID corecontracts.TenantID, limit int) ([]SheetOpsRunRow, error)
	ListSheetOpsScenarios(ctx context.Context, tenantID corecontracts.TenantID, limit int) ([]SheetOpsScenarioRow, error)
	UpsertSheetOpsScenario(ctx context.Context, tenantID corecontracts.TenantID, row SheetOpsScenarioRow) error
	DeleteSheetOpsScenario(ctx context.Context, tenantID corecontracts.TenantID, id string) error
}
