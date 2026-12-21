package contracts

import (
	"context"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

type ReportRecordView struct {
	UnitKey     string `json:"unit_key"`
	Channel     string `json:"channel"`
	SenderID    string `json:"sender_id"`
	OccurredOn  string `json:"occurred_on,omitempty"`
	Entity      string `json:"entity"`
	Metric      string `json:"metric"`
	ValueNumber string `json:"value_number"`
	ValueUnit   string `json:"value_unit"`
	Kind        string `json:"kind"`
	Disposition string `json:"disposition"`
	Reason      string `json:"reason,omitempty"`
	Detail      string `json:"detail,omitempty"`
}

type DiscrepancyTicketView struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	SubjectKey  string `json:"subject_key"`
	Metric      string `json:"metric"`
	Day         string `json:"day"`
	LeftMetric  string `json:"left_metric"`
	LeftValue   string `json:"left_value"`
	LeftUnit    string `json:"left_unit"`
	RightMetric string `json:"right_metric"`
	RightValue  string `json:"right_value"`
	RightUnit   string `json:"right_unit"`
	Diff        string `json:"diff"`
	Formula     string `json:"formula"`
	CreatedBy   string `json:"created_by"`
	CreatedAt   string `json:"created_at"`
}

type ReportRecordsResponse struct {
	ByDisposition map[string]int     `json:"by_disposition"`
	Records       []ReportRecordView `json:"records"`
}

type ReconcilePersistInput struct {
	RecordKey   string
	TicketID    string
	Actor       string
	Unit        string
	LeftValue   string
	RightValue  string
	Diff        string
	Tolerance   string
	Disposition string
	PackVersion string
	CodeVersion string
}

type ReconcileStore interface {
	ListReportRecords(ctx context.Context, tenantID corecontracts.TenantID, disposition string, limit int) (ReportRecordsResponse, error)
	ListDiscrepancyTickets(ctx context.Context, tenantID corecontracts.TenantID, status string, limit int) ([]DiscrepancyTicketView, error)
	ResolveDiscrepancyTicket(ctx context.Context, tenantID corecontracts.TenantID, ticketID string) (bool, error)
	PersistReconcileOutcome(ctx context.Context, tenantID corecontracts.TenantID, in ReconcilePersistInput) (string, error)
}
