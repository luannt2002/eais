package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type RoomMessageRow = storecontracts.RoomMessageRow

type RoomContextRow = storecontracts.RoomContextRow

func parseRoomSegments(roomID string) (channel, peerType, peerID string) {
	parts := strings.Split(strings.TrimSpace(roomID), ":")
	if len(parts) >= 4 {
		return parts[1], parts[2], strings.Join(parts[3:], ":")
	}
	return "web", "user", strings.TrimSpace(roomID)
}

func (s *KnowledgeRepo) AppendRoomTurn(ctx context.Context, tenantID contracts.TenantID, roomID, question, answer, traceID string, maxWindow int) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if maxWindow <= 0 {
		maxWindow = 40
	}
	ch, pType, pID := parseRoomSegments(roomID)
	ts := time.Now().UTC().Format(time.RFC3339)

	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		var summary string
		var summarized int
		err := tx.QueryRow(ctx, `
			SELECT messages, summary, summarized_messages FROM eais_room_contexts
			WHERE tenant_id = $1 AND room_id = $2
			FOR UPDATE`, string(tenantID), roomID).Scan(&raw, &summary, &summarized)
		var msgs []RoomMessageRow
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &msgs)
		}
		msgs = append(msgs, RoomMessageRow{Role: "user", Text: question, TraceID: traceID, Timestamp: ts})
		if answer != "" {
			msgs = append(msgs, RoomMessageRow{Role: "assistant", Text: answer, TraceID: traceID, Timestamp: ts})
		}
		folded := false
		if len(msgs) > maxWindow {
			msgs, summary, summarized, folded = foldEvicted(msgs, summary, summarized, keepMessagesFor(maxWindow))
		}
		encoded, err := json.Marshal(msgs)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			INSERT INTO eais_room_contexts (tenant_id, room_id, channel, peer_type, peer_id, messages, summary, summarized_messages, summary_updated_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6::jsonb, $7, $8, CASE WHEN $9::boolean THEN now() END, now())
			ON CONFLICT (tenant_id, room_id) DO UPDATE SET
				channel = EXCLUDED.channel,
				peer_type = EXCLUDED.peer_type,
				peer_id = EXCLUDED.peer_id,
				messages = EXCLUDED.messages,
				summary = EXCLUDED.summary,
				summarized_messages = EXCLUDED.summarized_messages,
				summary_updated_at = CASE WHEN $9::boolean THEN now() ELSE eais_room_contexts.summary_updated_at END,
				updated_at = now()`,
			string(tenantID), roomID, ch, pType, pID, string(encoded), summary, summarized, folded,
		)
		return err
	})
}

func (s *KnowledgeRepo) GetRoomContext(ctx context.Context, tenantID contracts.TenantID, roomID string, maxWindow int) (RoomContextRow, error) {
	ch, pType, pID := parseRoomSegments(roomID)
	out := RoomContextRow{
		TenantID:  string(tenantID),
		RoomID:    strings.TrimSpace(roomID),
		Channel:   ch,
		PeerType:  pType,
		PeerID:    pID,
		MaxWindow: maxWindow,
		Messages:  make([]RoomMessageRow, 0),
	}
	if s == nil || !s.db.Ready() {
		return out, fmt.Errorf("pgstore: store is not initialized")
	}
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		var updatedAt time.Time
		var summaryAt *time.Time
		err := tx.QueryRow(ctx, `
			SELECT channel, peer_type, peer_id, messages, reset_count, updated_at, summary, summarized_messages, summary_updated_at
			FROM eais_room_contexts
			WHERE tenant_id = $1 AND room_id = $2`, string(tenantID), roomID,
		).Scan(&out.Channel, &out.PeerType, &out.PeerID, &raw, &out.ResetCount, &updatedAt, &out.Summary, &out.SummarizedMessages, &summaryAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &out.Messages)
		}
		out.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		if summaryAt != nil {
			out.SummaryUpdatedAt = summaryAt.UTC().Format(time.RFC3339)
		}
		return nil
	})
	return out, err
}

func (s *KnowledgeRepo) ResetRoomContext(ctx context.Context, tenantID contracts.TenantID, roomID string, maxWindow int) (RoomContextRow, error) {
	ch, pType, pID := parseRoomSegments(roomID)
	if s == nil || !s.db.Ready() {
		return RoomContextRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_room_contexts (tenant_id, room_id, channel, peer_type, peer_id, messages, reset_count, updated_at)
			VALUES ($1, $2, $3, $4, $5, '[]'::jsonb, 1, now())
			ON CONFLICT (tenant_id, room_id) DO UPDATE SET
				messages = '[]'::jsonb,
				summary = '',
				summarized_messages = 0,
				summary_updated_at = NULL,
				reset_count = eais_room_contexts.reset_count + 1,
				updated_at = now()`,
			string(tenantID), roomID, ch, pType, pID,
		)
		return err
	})
	if err != nil {
		return RoomContextRow{}, err
	}
	return s.GetRoomContext(ctx, tenantID, roomID, maxWindow)
}
