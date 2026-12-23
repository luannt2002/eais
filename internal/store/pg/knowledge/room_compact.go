package knowledge

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/pkg/roomsummary"
)

const (
	roleUser        = "user"
	keepRatioNum    = 3
	keepRatioDen    = 5
	minKeepMessages = 4
)

func keepMessagesFor(maxWindow int) int {
	keep := maxWindow * keepRatioNum / keepRatioDen
	if keep < minKeepMessages {
		keep = minKeepMessages
	}
	return keep
}

func foldEvicted(msgs []RoomMessageRow, summary string, summarized, keep int) ([]RoomMessageRow, string, int, bool) {
	all := make([]roomsummary.Message, 0, len(msgs))
	for _, m := range msgs {
		all = append(all, roomsummary.Message{Role: m.Role, Text: m.Text, Timestamp: m.Timestamp})
	}
	cut := roomsummary.Cut(all, keep)
	if cut == 0 {
		return msgs, summary, summarized, false
	}
	return msgs[cut:], roomsummary.Fold(summary, all[:cut], 0), summarized + cut, true
}

func (s *KnowledgeRepo) CompactRoomContext(ctx context.Context, tenantID contracts.TenantID, roomID string, keepMessages, maxWindow int) (RoomContextRow, error) {
	if s == nil || !s.db.Ready() {
		return RoomContextRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if keepMessages < minKeepMessages {
		keepMessages = minKeepMessages
	}
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		var summary string
		var summarized int
		err := tx.QueryRow(ctx, `
			SELECT messages, summary, summarized_messages FROM eais_room_contexts
			WHERE tenant_id = $1 AND room_id = $2
			FOR UPDATE`, string(tenantID), roomID).Scan(&raw, &summary, &summarized)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		var msgs []RoomMessageRow
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &msgs)
		}
		msgs, summary, summarized, folded := foldEvicted(msgs, summary, summarized, keepMessages)
		if !folded {
			return nil
		}
		encoded, err := json.Marshal(msgs)
		if err != nil {
			return err
		}
		_, err = tx.Exec(ctx, `
			UPDATE eais_room_contexts
			SET messages = $3::jsonb, summary = $4, summarized_messages = $5,
				summary_updated_at = now(), updated_at = now()
			WHERE tenant_id = $1 AND room_id = $2`,
			string(tenantID), roomID, string(encoded), summary, summarized)
		return err
	})
	if err != nil {
		return RoomContextRow{}, err
	}
	return s.GetRoomContext(ctx, tenantID, roomID, maxWindow)
}

func (s *KnowledgeRepo) PruneIdleRoomContexts(ctx context.Context, tenantID contracts.TenantID, idle time.Duration) (int64, error) {
	if s == nil || !s.db.Ready() {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	if idle <= 0 {
		return 0, nil
	}
	var deleted int64
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM eais_room_contexts
			WHERE tenant_id = $1 AND updated_at < now() - make_interval(secs => $2)`,
			string(tenantID), idle.Seconds())
		if err != nil {
			return err
		}
		deleted = tag.RowsAffected()
		return nil
	})
	return deleted, err
}
