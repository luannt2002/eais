package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type pgRoomContextStore = storecontracts.RoomContextStore

func (s *server) recordRoomTurn(ctx context.Context, tenantID contracts.TenantID, roomID, question, answer, traceID string) {
	s.recordRoomTurnWithMode(ctx, tenantID, roomID, question, answer, traceID, "")
}

func (s *server) recordRoomTurnForPrincipal(ctx context.Context, pr contracts.Principal, roomID, rawQ, safeQ, answer, traceID string) {
	acfg := s.resolveWorkspaceAgentConfig(ctx, pr)
	piiMode := acfg.piiMode
	if piiMode == "" && acfg.rolePrompt != "" {
		piiMode = pipeline.PIIMaskOff
	}
	q := rawQ
	if piiMode == "" {
		q = safeQ
	}
	s.recordRoomTurnWithMode(ctx, pr.TenantID, roomID, q, answer, traceID, piiMode)
}

func (s *server) recordRoomTurnWithMode(ctx context.Context, tenantID contracts.TenantID, roomID, question, answer, traceID, piiMode string) {
	var q, a string
	if strings.TrimSpace(piiMode) != "" {
		q = strings.TrimSpace(pipeline.MaskRoomText(question, piiMode, traces.Sanitize))
		a = strings.TrimSpace(pipeline.MaskRoomText(answer, piiMode, traces.Sanitize))
	} else {
		q = strings.TrimSpace(traces.Sanitize(question))
		a = strings.TrimSpace(traces.Sanitize(answer))
	}
	if roomID == "" || q == "" {
		return
	}
	if runes := []rune(q); len(runes) > 400 {
		q = string(runes[:400])
	}
	if runes := []rune(a); len(runes) > 600 {
		a = string(runes[:600])
	}
	if pg, ok := any(s.st).(pgRoomContextStore); ok {
		cctx, cancel := context.WithTimeout(ctx, 3*time.Second)
		defer cancel()
		if err := pg.AppendRoomTurn(cctx, tenantID, roomID, q, a, traceID, defaultRoomWindowMessages); err != nil {
			s.log.Warn("không lưu được lịch sử phòng vào PostgreSQL", "tenant", tenantID, "room_id", roomID, "err", err)
		}
		s.maybePruneIdleRooms(tenantID)
		return
	}
	s.roomContext.AppendTurn(tenantID, roomID, q, a, traceID, time.Now())
}

func (s *server) canAccessRoom(pr contracts.Principal, roomID string) bool {
	if s.fullAccess(pr) {
		return true
	}
	return pr.ID != "" && (roomID == pr.ID || strings.HasSuffix(roomID, ":user:"+pr.ID))
}

func (s *server) roomContextGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	roomID := strings.TrimSpace(r.PathValue("room_id"))
	if roomID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu room_id", Fault: contracts.FaultInput})
		return
	}
	if !s.canAccessRoom(pr, roomID) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem lịch sử phòng hội thoại của người khác", Fault: contracts.FaultPolicy})
		return
	}
	if pg, ok := any(s.st).(pgRoomContextStore); ok {
		row, err := pg.GetRoomContext(r.Context(), pr.TenantID, roomID, defaultRoomWindowMessages)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được ngữ cảnh phòng từ PostgreSQL", Fault: contracts.FaultData})
			return
		}
		writeJSON(w, http.StatusOK, row)
		return
	}
	writeJSON(w, http.StatusOK, s.roomContext.Snapshot(pr.TenantID, roomID))
}

func (s *server) roomContextReset(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	roomID := strings.TrimSpace(r.PathValue("room_id"))
	if roomID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu room_id", Fault: contracts.FaultInput})
		return
	}
	if !s.canAccessRoom(pr, roomID) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xóa lịch sử phòng hội thoại của người khác", Fault: contracts.FaultPolicy})
		return
	}
	if pg, ok := any(s.st).(pgRoomContextStore); ok {
		row, err := pg.ResetRoomContext(r.Context(), pr.TenantID, roomID, defaultRoomWindowMessages)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không reset được ngữ cảnh phòng trong PostgreSQL", Fault: contracts.FaultData})
			return
		}
		if err := s.resetSQLSession(r.Context(), pr, roomID); err != nil {
			s.writeSQLStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, row)
		return
	}
	if err := s.resetSQLSession(r.Context(), pr, roomID); err != nil {
		s.writeSQLStoreError(w, err)
		return
	}
	snap := s.roomContext.Reset(pr.TenantID, roomID, time.Now())
	raw, _ := json.Marshal(snap)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}
