package contracts

import (
	"context"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

type ConsentRecord struct {
	ID         string                 `json:"id"`
	TenantID   corecontracts.TenantID `json:"tenant_id"`
	Subject    string                 `json:"subject"`
	Purpose    string                 `json:"purpose"`
	Granted    bool                   `json:"granted"`
	Note       string                 `json:"note,omitempty"`
	RecordedBy string                 `json:"recorded_by,omitempty"`
	RecordedAt time.Time              `json:"recorded_at"`
}

type WorkflowStatus string

const (
	WorkflowRunning        WorkflowStatus = "running"
	WorkflowPausedApproval WorkflowStatus = "paused_approval"
	WorkflowResumed        WorkflowStatus = "resumed"
	WorkflowRejected       WorkflowStatus = "rejected"
	WorkflowCompleted      WorkflowStatus = "completed"
	WorkflowFailed         WorkflowStatus = "failed"
)

func (w WorkflowStatus) Valid() bool {
	switch w {
	case WorkflowRunning, WorkflowPausedApproval, WorkflowResumed, WorkflowRejected, WorkflowCompleted, WorkflowFailed:
		return true
	default:
		return false
	}
}

type WorkflowRun struct {
	RunID      string                 `json:"run_id"`
	TenantID   corecontracts.TenantID `json:"tenant_id"`
	GraphID    string                 `json:"graph_id"`
	Status     string                 `json:"status"`
	Checkpoint map[string]any         `json:"checkpoint,omitempty"`
	ApprovalID string                 `json:"approval_id,omitempty"`
	ErrorText  string                 `json:"error_text,omitempty"`
	CreatedAt  time.Time              `json:"created_at"`
	UpdatedAt  time.Time              `json:"updated_at"`
}

type ModelPricing struct {
	ModelID        string    `json:"model_id"`
	InputPer1MUSD  float64   `json:"input_per_1m_usd"`
	OutputPer1MUSD float64   `json:"output_per_1m_usd"`
	CacheReadPer1M float64   `json:"cache_read_per_1m_usd"`
	FXVNDPerUSD    float64   `json:"fx_vnd_usd"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type ConsentStore interface {
	ListConsents(ctx context.Context, tenantID corecontracts.TenantID, limit int) ([]ConsentRecord, error)
	RecordConsent(ctx context.Context, tenantID corecontracts.TenantID, rec ConsentRecord) (ConsentRecord, error)
}

type WorkflowRunStore interface {
	GetWorkflowRunByApproval(ctx context.Context, tenantID corecontracts.TenantID, approvalID string) (WorkflowRun, bool, error)
	SaveWorkflowRun(ctx context.Context, run WorkflowRun) error
}

type WorkflowRunLister interface {
	WorkflowRunStore
	ListWorkflowRuns(ctx context.Context, tenantID corecontracts.TenantID, limit int) ([]WorkflowRun, error)
}

type ModelPricingStore interface {
	ListModelPricing(ctx context.Context) ([]ModelPricing, error)
	UpsertModelPricing(ctx context.Context, p ModelPricing) error
}

type ModelPricingLookupStore interface {
	GetModelPricing(ctx context.Context, modelID string) (ModelPricing, bool, error)
}
