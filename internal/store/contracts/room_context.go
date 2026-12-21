package contracts

import (
	"context"

	corecontracts "github.com/luannt2002/eais/core/contracts"
)

type RoomMessageRow struct {
	Role      string `json:"role"`
	Text      string `json:"text"`
	TraceID   string `json:"trace_id,omitempty"`
	Timestamp string `json:"timestamp"`
}

type RoomContextRow struct {
	TenantID   string           `json:"tenant_id"`
	RoomID     string           `json:"room_id"`
	Channel    string           `json:"channel"`
	PeerType   string           `json:"peer_type"`
	PeerID     string           `json:"peer_id"`
	MaxWindow  int              `json:"max_window"`
	Messages   []RoomMessageRow `json:"messages"`
	UpdatedAt  string           `json:"updated_at,omitempty"`
	ResetCount int              `json:"reset_count"`
}

type RoomContextStore interface {
	AppendRoomTurn(ctx context.Context, tenantID corecontracts.TenantID, roomID, question, answer, traceID string, maxWindow int) error
	GetRoomContext(ctx context.Context, tenantID corecontracts.TenantID, roomID string, maxWindow int) (RoomContextRow, error)
	ResetRoomContext(ctx context.Context, tenantID corecontracts.TenantID, roomID string, maxWindow int) (RoomContextRow, error)
}
