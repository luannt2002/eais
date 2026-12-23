package httpapi

import (
	"context"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline/rewrite"
)

const (
	roomCompactKeepMessages = 6
	roomIdleRetention       = 30 * 24 * time.Hour
	roomPruneEvery          = time.Hour
)

var roomPruneAt sync.Map

func turnsFromMessages(msgs []RoomMessage, n int) []rewrite.Turn {
	turns := make([]rewrite.Turn, 0, len(msgs)/2+1)
	for i := 0; i < len(msgs); i++ {
		if msgs[i].Role != "user" {
			continue
		}
		t := rewrite.Turn{Question: msgs[i].Text}
		if i+1 < len(msgs) && msgs[i+1].Role == "assistant" {
			t.Answer = msgs[i+1].Text
			i++
		}
		turns = append(turns, t)
	}
	if n > 0 && len(turns) > n {
		return turns[len(turns)-n:]
	}
	return turns
}

func (s *server) roomHistory(ctx context.Context, tenantID contracts.TenantID, roomID string, n int) ([]rewrite.Turn, string) {
	rid := strings.TrimSpace(roomID)
	if rid == "" || n <= 0 {
		return nil, ""
	}
	if pg, ok := any(s.st).(pgRoomContextStore); ok {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		row, err := pg.GetRoomContext(cctx, tenantID, rid, defaultRoomWindowMessages)
		if err != nil {
			return nil, ""
		}
		return turnsFromMessages(row.Messages, n), row.Summary
	}
	snap := s.roomContext.Snapshot(tenantID, rid)
	return turnsFromMessages(snap.Messages, n), snap.Summary
}

func (s *server) maybePruneIdleRooms(tenantID contracts.TenantID) {
	pg, ok := any(s.st).(pgRoomContextStore)
	if !ok {
		return
	}
	now := time.Now()
	if last, seen := roomPruneAt.Load(tenantID); seen && now.Sub(last.(time.Time)) < roomPruneEvery {
		return
	}
	roomPruneAt.Store(tenantID, now)
	go func() {
		cctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		if n, err := pg.PruneIdleRoomContexts(cctx, tenantID, roomIdleRetention); err != nil {
			s.log.Warn("không dọn được phòng hội thoại nhàn rỗi", "tenant", tenantID, "err", err)
		} else if n > 0 {
			s.log.Info("đã dọn phòng hội thoại nhàn rỗi", "tenant", tenantID, "rooms", n)
		}
	}()
}

func (s *server) roomSummarize(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	roomID := strings.TrimSpace(r.PathValue("room_id"))
	if roomID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu room_id", Fault: contracts.FaultInput})
		return
	}
	if !s.canAccessRoom(pr, roomID) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền tóm tắt phòng hội thoại của người khác", Fault: contracts.FaultPolicy})
		return
	}
	if pg, ok := any(s.st).(pgRoomContextStore); ok {
		row, err := pg.CompactRoomContext(r.Context(), pr.TenantID, roomID, roomCompactKeepMessages, defaultRoomWindowMessages)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không tóm tắt được ngữ cảnh phòng trong PostgreSQL", Fault: contracts.FaultData})
			return
		}
		writeJSON(w, http.StatusOK, row)
		return
	}
	writeJSON(w, http.StatusOK, s.roomContext.Compact(pr.TenantID, roomID, roomCompactKeepMessages, time.Now()))
}
