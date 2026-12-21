package contracts

import (
	"context"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type BotOverviewRow struct {
	TenantID         string  `json:"tenant_id"`
	WorkspaceID      string  `json:"workspace_id"`
	TotalRequests    int     `json:"total_requests"`
	ResolvedCount    int     `json:"resolved_count"`
	BlockedCount     int     `json:"blocked_count"`
	SystemFailCount  int     `json:"system_fail_count"`
	SuccessRatePct   float64 `json:"success_rate_pct"`
	AvgLatencyMs     int64   `json:"avg_latency_ms"`
	P95LatencyMs     int64   `json:"p95_latency_ms"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	EstimatedCostVND int64   `json:"estimated_cost_vnd"`
	DocCount         int     `json:"doc_count"`
	VectorCount      int     `json:"vector_count"`
	LastActivityAt   string  `json:"last_activity_at,omitempty"`
}

type StageLatencyBreakdown struct {
	NormalizeAvgMs int64 `json:"normalize_avg_ms"`
	IntentAvgMs    int64 `json:"intent_avg_ms"`
	RetrieveAvgMs  int64 `json:"retrieve_avg_ms"`
	GenerateAvgMs  int64 `json:"generate_avg_ms"`
	ValidateAvgMs  int64 `json:"validate_avg_ms"`
	TotalAvgMs     int64 `json:"total_avg_ms"`
	TotalP95Ms     int64 `json:"total_p95_ms"`
}

type BotRequestRow struct {
	TraceID          string  `json:"trace_id"`
	AskedAt          string  `json:"asked_at"`
	PrincipalID      string  `json:"principal_id"`
	Question         string  `json:"question"`
	Intent           string  `json:"intent"`
	Route            string  `json:"route"`
	Outcome          string  `json:"outcome"`
	Verdict          string  `json:"verdict"`
	TotalMs          int64   `json:"total_ms"`
	RetrieveMs       int64   `json:"retrieve_ms"`
	GenerateMs       int64   `json:"generate_ms"`
	ValidateMs       int64   `json:"validate_ms"`
	Model            string  `json:"model"`
	InputTokens      int64   `json:"input_tokens"`
	OutputTokens     int64   `json:"output_tokens"`
	CacheReadTokens  int64   `json:"cache_read_tokens"`
	EstimatedCostUSD float64 `json:"estimated_cost_usd"`
	EstimatedCostVND int64   `json:"estimated_cost_vnd"`
}

type BotAnalyticsFilter struct {
	Days        int
	From        *time.Time
	To          *time.Time
	Outcome     string
	Route       string
	PrincipalID string
	Search      string
	Limit       int
}

type BotDetailAnalytics struct {
	TenantID         string                `json:"tenant_id"`
	Days             int                   `json:"days"`
	Summary          BotOverviewRow        `json:"summary"`
	LatencyBreakdown StageLatencyBreakdown `json:"latency_breakdown"`
	ByOutcome        map[string]int        `json:"by_outcome"`
	ByRoute          map[string]int        `json:"by_route"`
	Principals       []string              `json:"principals"`
	Requests         []BotRequestRow       `json:"requests"`
}

type HourlyBucket struct {
	Hour         int    `json:"hour"`
	Start        string `json:"start"`
	End          string `json:"end"`
	Total        int    `json:"total"`
	Resolved     int    `json:"resolved"`
	Blocked      int    `json:"blocked"`
	SystemFail   int    `json:"system_fail"`
	AvgLatencyMs int64  `json:"avg_latency_ms"`
	P95LatencyMs int64  `json:"p95_latency_ms"`
}

type BotHourlyTimeline struct {
	TenantID        string         `json:"tenant_id"`
	Date            string         `json:"date"`
	Timezone        string         `json:"timezone"`
	TotalRequests   int            `json:"total_requests"`
	ResolvedCount   int            `json:"resolved_count"`
	BlockedCount    int            `json:"blocked_count"`
	SystemFailCount int            `json:"system_fail_count"`
	Buckets         []HourlyBucket `json:"buckets"`
	ByFault         map[string]int `json:"by_fault"`
}

type KnowledgeGapRow struct {
	Question        string `json:"question"`
	Outcome         string `json:"outcome"`
	BlockLayer      string `json:"block_layer"`
	HitCount        int    `json:"hit_count"`
	UnreviewedCount int    `json:"unreviewed_count"`
	LastSeenAt      string `json:"last_seen_at"`
	LatestTraceID   string `json:"latest_trace_id"`
}

type QuotaStatus struct {
	TenantID      string `json:"tenant_id"`
	Period        string `json:"period"`
	Used          int64  `json:"used"`
	Blocked       int64  `json:"blocked"`
	WalletBalance int64  `json:"wallet_balance"`
	UpdatedAt     string `json:"updated_at,omitempty"`
}

type FlaggedDecisionRow struct {
	TraceID     string    `json:"trace_id"`
	AskedAt     time.Time `json:"asked_at"`
	PrincipalID string    `json:"principal_id"`
	Question    string    `json:"question"`
	Outcome     string    `json:"outcome"`
	Route       string    `json:"route"`
	Verdict     string    `json:"verdict"`
}

type RiskSummary struct {
	Days                     int                  `json:"days"`
	CurrentTotal             int                  `json:"current_total"`
	CurrentFlagged           int                  `json:"current_flagged"`
	CurrentFlagRate          float64              `json:"current_flag_rate"`
	CurrentPrincipalsFlagged int                  `json:"current_principals_flagged"`
	PrevTotal                int                  `json:"prev_total"`
	PrevFlagged              int                  `json:"prev_flagged"`
	PrevFlagRate             float64              `json:"prev_flag_rate"`
	DeltaFlagRate            float64              `json:"delta_flag_rate"`
	ByCategory               map[string]int       `json:"by_category"`
	RecentFlagged            []FlaggedDecisionRow `json:"recent_flagged"`
}

type UsageRecord struct {
	TraceID string
	Model   string
	Calls   int
	Tokens  corecontracts.Usage
}

type AnalyticsStore interface {
	GetBotOverview(ctx context.Context, tenantID corecontracts.TenantID, workspaceID string, days int) (BotOverviewRow, error)
	GetBotDetailAnalytics(ctx context.Context, tenantID corecontracts.TenantID, f BotAnalyticsFilter) (BotDetailAnalytics, error)
}

type TimelineAnalyticsStore interface {
	GetBotHourlyTimeline(ctx context.Context, tenantID corecontracts.TenantID, dateStr, tzName string) (BotHourlyTimeline, error)
	GetKnowledgeGaps(ctx context.Context, tenantID corecontracts.TenantID, days, limit int) ([]KnowledgeGapRow, error)
	GetQuotaStatus(ctx context.Context, tenantID corecontracts.TenantID, period string) (QuotaStatus, error)
}

type RiskAuditStore interface {
	RiskAuditSummary(ctx context.Context, tenantID corecontracts.TenantID, days int) (RiskSummary, error)
}

type BlockEventStore interface {
	UpsertBlockEvent(ctx context.Context, tenantID corecontracts.TenantID, ev traces.BlockEvent) error
	SetBlockEventVerdict(ctx context.Context, tenantID corecontracts.TenantID, traceID string, verdict traces.BlockVerdict, note, actor string) (traces.BlockEvent, bool, error)
	BlockEventsSnapshot(ctx context.Context, tenantID corecontracts.TenantID, filter string, limit int) (traces.BlockMonitorSnapshot, error)
}
