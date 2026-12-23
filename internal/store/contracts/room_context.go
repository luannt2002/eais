package contracts

import (
	"context"
	"time"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

type RoomMessageRow struct {
	Role      string `json:"role"`
	Text      string `json:"text"`
	TraceID   string `json:"trace_id,omitempty"`
	Timestamp string `json:"timestamp"`
}

type RoomContextRow struct {
	TenantID           string           `json:"tenant_id"`
	RoomID             string           `json:"room_id"`
	Channel            string           `json:"channel"`
	PeerType           string           `json:"peer_type"`
	PeerID             string           `json:"peer_id"`
	MaxWindow          int              `json:"max_window"`
	Messages           []RoomMessageRow `json:"messages"`
	Summary            string           `json:"summary,omitempty"`
	SummarizedMessages int              `json:"summarized_messages"`
	SummaryUpdatedAt   string           `json:"summary_updated_at,omitempty"`
	UpdatedAt          string           `json:"updated_at,omitempty"`
	ResetCount         int              `json:"reset_count"`
}

type RoomContextStore interface {
	AppendRoomTurn(ctx context.Context, tenantID corecontracts.TenantID, roomID, question, answer, traceID string, maxWindow int) error
	GetRoomContext(ctx context.Context, tenantID corecontracts.TenantID, roomID string, maxWindow int) (RoomContextRow, error)
	ResetRoomContext(ctx context.Context, tenantID corecontracts.TenantID, roomID string, maxWindow int) (RoomContextRow, error)
	CompactRoomContext(ctx context.Context, tenantID corecontracts.TenantID, roomID string, keepMessages, maxWindow int) (RoomContextRow, error)
	PruneIdleRoomContexts(ctx context.Context, tenantID corecontracts.TenantID, idle time.Duration) (int64, error)
}
