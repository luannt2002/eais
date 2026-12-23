package contracts

import (
	"context"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

type QAFeedbackRow struct {
	TenantID       string    `json:"tenant_id"`
	FeedbackID     string    `json:"feedback_id"`
	WorkspaceID    string    `json:"workspace_id"`
	AgentID        string    `json:"agent_id"`
	TraceID        string    `json:"trace_id"`
	ConversationID string    `json:"conversation_id"`
	Question       string    `json:"question"`
	Answer         string    `json:"answer"`
	Outcome        string    `json:"outcome"`
	Verdict        string    `json:"verdict"`
	Category       string    `json:"category"`
	Severity       string    `json:"severity"`
	Comment        string    `json:"comment"`
	Status         string    `json:"status"`
	HandlerNote    string    `json:"handler_note"`
	CreatedBy      string    `json:"created_by"`
	UpdatedBy      string    `json:"updated_by"`
	CreatedAt      time.Time `json:"created_at"`
	UpdatedAt      time.Time `json:"updated_at"`
}

type QAFeedbackPatch struct {
	Verdict     *string
	Category    *string
	Severity    *string
	Comment     *string
	Status      *string
	HandlerNote *string
	UpdatedBy   string
}

type QAFeedbackStore interface {
	ListQAFeedback(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, status string) ([]QAFeedbackRow, error)
	CreateQAFeedback(ctx context.Context, tenantID contracts.TenantID, row QAFeedbackRow) (QAFeedbackRow, error)
	UpdateQAFeedback(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, feedbackID string, patch QAFeedbackPatch) (QAFeedbackRow, bool, error)
	DeleteQAFeedback(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, feedbackID string) (int64, error)
}

type AuditSpanItem struct {
	Name    string `json:"name"`
	Ms      int64  `json:"ms"`
	StartMs int64  `json:"start_ms,omitempty"`
	EndMs   int64  `json:"end_ms,omitempty"`
}

type AuditTurnItem struct {
	TraceID      string          `json:"trace_id"`
	RoomID       string          `json:"room_id"`
	RecordedAt   time.Time       `json:"recorded_at"`
	Question     string          `json:"question"`
	Answer       string          `json:"answer"`
	Outcome      string          `json:"outcome"`
	Route        string          `json:"route"`
	TotalMs      int64           `json:"total_ms"`
	EaisMs       int64           `json:"eais_ms"`
	ExtMs        int64           `json:"ext_ms"`
	Model        string          `json:"model"`
	InputTokens  int64           `json:"input_tokens"`
	OutputTokens int64           `json:"output_tokens"`
	CacheRead    int64           `json:"cache_read"`
	Spans        []AuditSpanItem `json:"spans"`
	Flags        []string        `json:"flags"`
}

type AuditRoomGroup struct {
	RoomID       string          `json:"room_id"`
	TurnCount    int             `json:"turn_count"`
	AvgMs        int64           `json:"avg_ms"`
	AnomalyCount int             `json:"anomaly_count"`
	LastAt       time.Time       `json:"last_at"`
	Turns        []AuditTurnItem `json:"turns"`
}

type AuditRoomsSummary struct {
	TotalRooms    int     `json:"total_rooms"`
	TotalTurns    int     `json:"total_turns"`
	AvgTotalMs    int64   `json:"avg_total_ms"`
	AvgEaisMs     int64   `json:"avg_eais_ms"`
	AvgExtMs      int64   `json:"avg_ext_ms"`
	TotalInTok    int64   `json:"total_in_tokens"`
	TotalOutTok   int64   `json:"total_out_tokens"`
	TotalCacheTok int64   `json:"total_cache_tokens"`
	CacheHitPct   float64 `json:"cache_hit_pct"`
	AnomalyCount  int     `json:"anomaly_count"`
}

type AuditRoomsReport struct {
	Summary AuditRoomsSummary `json:"summary"`
	Rooms   []AuditRoomGroup  `json:"rooms"`
}

type AuditRoomsStore interface {
	ListAgentAuditRooms(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string, limit int) (AuditRoomsReport, error)
}
