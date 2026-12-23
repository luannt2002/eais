package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/execution/pipeline/rewrite"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type pgRoomContextStore = storecontracts.RoomContextStore

const (
	defaultRoomWindowMessages = 20
	defaultRoomIdleTTL        = 24 * time.Hour
)

type RoomMessage struct {
	Role      string `json:"role"`
	Text      string `json:"text"`
	TraceID   string `json:"trace_id,omitempty"`
	Timestamp string `json:"timestamp"`
}

type RoomContextSnapshot struct {
	TenantID   string        `json:"tenant_id"`
	RoomID     string        `json:"room_id"`
	MaxWindow  int           `json:"max_window"`
	Messages   []RoomMessage `json:"messages"`
	UpdatedAt  string        `json:"updated_at,omitempty"`
	ResetCount int           `json:"reset_count"`
}

type roomContextState struct {
	messages   []RoomMessage
	updatedAt  time.Time
	resetCount int
}

type roomContextStore struct {
	mu        sync.RWMutex
	maxRooms  int
	maxWindow int
	byRoom    map[string]*roomContextState
}

func newRoomContextStore(maxRooms, maxWindow int) *roomContextStore {
	if maxRooms <= 0 {
		maxRooms = 2048
	}
	if maxWindow <= 0 {
		maxWindow = defaultRoomWindowMessages
	}
	return &roomContextStore{
		maxRooms:  maxRooms,
		maxWindow: maxWindow,
		byRoom:    make(map[string]*roomContextState, 64),
	}
}

func roomContextKey(tenant contracts.TenantID, roomID string) string {
	r := strings.TrimSpace(roomID)
	if tenant == "" || r == "" {
		return ""
	}
	return string(tenant) + "\x00" + r
}

func (s *roomContextStore) AppendTurn(tenant contracts.TenantID, roomID, question, answer, traceID string, now time.Time) {
	if s == nil {
		return
	}
	key := roomContextKey(tenant, roomID)
	q := strings.TrimSpace(traces.Sanitize(question))
	a := strings.TrimSpace(traces.Sanitize(answer))
	if key == "" || q == "" {
		return
	}
	if runes := []rune(q); len(runes) > 400 {
		q = string(runes[:400])
	}
	if runes := []rune(a); len(runes) > 600 {
		a = string(runes[:600])
	}
	ts := now.UTC().Format(time.RFC3339)

	s.mu.Lock()
	defer s.mu.Unlock()
	st := s.byRoom[key]
	if st == nil {
		if len(s.byRoom) >= s.maxRooms {
			for k, v := range s.byRoom {
				if now.Sub(v.updatedAt) > defaultRoomIdleTTL {
					delete(s.byRoom, k)
				}
			}
			if len(s.byRoom) >= s.maxRooms {
				clear(s.byRoom)
			}
		}
		st = &roomContextState{}
		s.byRoom[key] = st
	}
	st.messages = append(st.messages, RoomMessage{Role: "user", Text: q, TraceID: traceID, Timestamp: ts})
	if a != "" {
		st.messages = append(st.messages, RoomMessage{Role: "assistant", Text: a, TraceID: traceID, Timestamp: ts})
	}
	if len(st.messages) > s.maxWindow {
		st.messages = slices.Clone(st.messages[len(st.messages)-s.maxWindow:])
	}
	st.updatedAt = now
}

func (s *roomContextStore) Snapshot(tenant contracts.TenantID, roomID string) RoomContextSnapshot {
	snap := RoomContextSnapshot{
		TenantID:  string(tenant),
		RoomID:    strings.TrimSpace(roomID),
		MaxWindow: s.maxWindow,
		Messages:  make([]RoomMessage, 0),
	}
	if s == nil {
		return snap
	}
	key := roomContextKey(tenant, roomID)
	if key == "" {
		return snap
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	if st := s.byRoom[key]; st != nil {
		snap.Messages = slices.Clone(st.messages)
		snap.ResetCount = st.resetCount
		if !st.updatedAt.IsZero() {
			snap.UpdatedAt = st.updatedAt.UTC().Format(time.RFC3339)
		}
	}
	return snap
}

func (s *roomContextStore) Reset(tenant contracts.TenantID, roomID string, now time.Time) RoomContextSnapshot {
	key := roomContextKey(tenant, roomID)
	if s != nil && key != "" {
		s.mu.Lock()
		st := s.byRoom[key]
		if st == nil {
			st = &roomContextState{}
			s.byRoom[key] = st
		}
		st.messages = nil
		st.resetCount++
		st.updatedAt = now
		s.mu.Unlock()
	}
	return s.Snapshot(tenant, roomID)
}

func (s *roomContextStore) Recent(_ context.Context, tenant contracts.TenantID, _ string, roomID string, n int) ([]rewrite.Turn, error) {
	if s == nil || n <= 0 {
		return nil, nil
	}
	snap := s.Snapshot(tenant, roomID)
	turns := make([]rewrite.Turn, 0, len(snap.Messages)/2+1)
	for i := 0; i < len(snap.Messages); i++ {
		if snap.Messages[i].Role != "user" {
			continue
		}
		t := rewrite.Turn{Question: snap.Messages[i].Text}
		if i+1 < len(snap.Messages) && snap.Messages[i+1].Role == "assistant" {
			t.Answer = snap.Messages[i+1].Text
			i++
		}
		turns = append(turns, t)
	}
	if len(turns) > n {
		turns = turns[len(turns)-n:]
	}
	return turns, nil
}

func (s *roomContextStore) Append(_ context.Context, tenant contracts.TenantID, _ string, roomID string, t rewrite.Turn) error {
	s.AppendTurn(tenant, roomID, t.Question, t.Answer, "", time.Now())
	return nil
}

func (s *server) recordRoomTurn(ctx context.Context, tenantID contracts.TenantID, roomID, question, answer, traceID string) {
	s.recordRoomTurnWithMode(ctx, tenantID, roomID, question, answer, traceID, "")
}

func (s *server) recordRoomTurnForPrincipal(ctx context.Context, pr contracts.Principal, roomID, rawQ, safeQ, answer, traceID string) {
	role, piiMode, _, _ := s.resolveWorkspaceAgentConfig(ctx, pr)
	if piiMode == "" && role != "" {
		piiMode = pipeline.PIIMaskPartial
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
		return
	}
	s.roomContext.AppendTurn(tenantID, roomID, q, a, traceID, time.Now())
}

func (s *server) recentRoomTurns(ctx context.Context, tenantID contracts.TenantID, roomID string, n int) []rewrite.Turn {
	rid := strings.TrimSpace(roomID)
	if rid == "" || n <= 0 {
		return nil
	}
	if pg, ok := any(s.st).(pgRoomContextStore); ok {
		cctx, cancel := context.WithTimeout(ctx, 2*time.Second)
		defer cancel()
		snap, err := pg.GetRoomContext(cctx, tenantID, rid, defaultRoomWindowMessages)
		if err != nil || len(snap.Messages) == 0 {
			return nil
		}
		turns := make([]rewrite.Turn, 0, len(snap.Messages)/2+1)
		for i := 0; i < len(snap.Messages); i++ {
			if snap.Messages[i].Role != "user" {
				continue
			}
			t := rewrite.Turn{Question: snap.Messages[i].Text}
			if i+1 < len(snap.Messages) && snap.Messages[i+1].Role == "assistant" {
				t.Answer = snap.Messages[i+1].Text
				i++
			}
			turns = append(turns, t)
		}
		if len(turns) > n {
			return turns[len(turns)-n:]
		}
		return turns
	}
	turns, _ := s.roomContext.Recent(ctx, tenantID, "", rid, n)
	return turns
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
