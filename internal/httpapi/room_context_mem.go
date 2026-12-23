package httpapi

import (
	"context"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline/rewrite"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/roomsummary"
)

const (
	defaultRoomWindowMessages = 40
	defaultRoomIdleTTL        = 24 * time.Hour
)

type RoomMessage = storecontracts.RoomMessageRow

type RoomContextSnapshot = storecontracts.RoomContextRow

type roomContextState struct {
	messages   []RoomMessage
	summary    string
	summarized int
	summaryAt  time.Time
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
		keep := s.maxWindow * 3 / 5
		st.foldOldest(max(keep, 4), now)
	}
	st.updatedAt = now
}

func (st *roomContextState) foldOldest(keep int, now time.Time) bool {
	all := make([]roomsummary.Message, 0, len(st.messages))
	for _, m := range st.messages {
		all = append(all, roomsummary.Message{Role: m.Role, Text: m.Text, Timestamp: m.Timestamp})
	}
	cut := roomsummary.Cut(all, keep)
	if cut == 0 {
		return false
	}
	st.summary = roomsummary.Fold(st.summary, all[:cut], 0)
	st.summarized += cut
	st.summaryAt = now
	st.messages = slices.Clone(st.messages[cut:])
	return true
}

func (s *roomContextStore) Compact(tenant contracts.TenantID, roomID string, keep int, now time.Time) RoomContextSnapshot {
	key := roomContextKey(tenant, roomID)
	if s != nil && key != "" {
		s.mu.Lock()
		if st := s.byRoom[key]; st != nil && st.foldOldest(max(keep, 4), now) {
			st.updatedAt = now
		}
		s.mu.Unlock()
	}
	return s.Snapshot(tenant, roomID)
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
		snap.Summary = st.summary
		snap.SummarizedMessages = st.summarized
		if !st.summaryAt.IsZero() {
			snap.SummaryUpdatedAt = st.summaryAt.UTC().Format(time.RFC3339)
		}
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
		st.summary = ""
		st.summarized = 0
		st.summaryAt = time.Time{}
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
	return turnsFromMessages(s.Snapshot(tenant, roomID).Messages, n), nil
}

func (s *roomContextStore) Append(_ context.Context, tenant contracts.TenantID, _ string, roomID string, t rewrite.Turn) error {
	s.AppendTurn(tenant, roomID, t.Question, t.Answer, "", time.Now())
	return nil
}
