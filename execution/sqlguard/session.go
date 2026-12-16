package sqlguard

import (
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

type DimensionSpec struct {
	Column string            `json:"column"`
	Label  string            `json:"label,omitempty"`
	Values map[string]string `json:"values,omitempty"`
}

type SlotSpec struct {
	Slot     string   `json:"slot"`
	Question string   `json:"question"`
	Options  []string `json:"options,omitempty"`
}

type RowScopeRule struct {
	Claim  string `json:"claim"`
	Column string `json:"column"`
}

type BreakdownSpec struct {
	Table      string          `json:"table"`
	Label      string          `json:"label,omitempty"`
	Dimensions []DimensionSpec `json:"dimensions"`
}

type SQLConfirmation struct {
	Tables  []string          `json:"tables"`
	Filters map[string]string `json:"filters,omitempty"`
	GroupBy []string          `json:"group_by,omitempty"`
	Summary string            `json:"summary"`
}

const (
	MaxSessionTurns       = 10
	maxPromptHistoryTurns = 4
)

type SessionTurn struct {
	User         string `json:"user"`
	AssistantSQL string `json:"assistant_sql,omitempty"`
	Status       string `json:"status,omitempty"`
}

type SQLSessionState struct {
	SessionID    string            `json:"session_id"`
	TenantID     string            `json:"tenant_id"`
	LastQuestion string            `json:"last_question"`
	LastSQL      string            `json:"last_sql,omitempty"`
	History      []SessionTurn     `json:"history,omitempty"`
	EntityID     string            `json:"entity_id,omitempty"`
	EntityQuery  string            `json:"entity_query,omitempty"`
	TimeText     string            `json:"time_text,omitempty"`
	TimeCleared  bool              `json:"time_cleared,omitempty"`
	Overrides    SessionOverrides  `json:"overrides,omitempty"`
	Filters      map[string]string `json:"filters,omitempty"`
	Breakdown    *BreakdownSpec    `json:"breakdown,omitempty"`
	UpdatedAt    time.Time         `json:"updated_at"`
}

func (s SQLSessionState) EffectiveOverrides() SessionOverrides {
	ov := s.Overrides
	if s.TimeCleared {
		ov.TimeCleared = true
	}
	return ov
}

func ScopeKey(tenant, workspace string) string {
	t := strings.TrimSpace(tenant)
	w := strings.TrimSpace(workspace)
	if w == "" {
		w = "default"
	}
	return t + ":" + w
}

type SQLSessionStore struct {
	mu    sync.RWMutex
	items map[string]map[string]SQLSessionState
}

func NewSQLSessionStore() *SQLSessionStore {
	return &SQLSessionStore{items: make(map[string]map[string]SQLSessionState)}
}

func (s *SQLSessionStore) Get(tenant, sessionID string) (SQLSessionState, bool) {
	if s == nil || strings.TrimSpace(sessionID) == "" {
		return SQLSessionState{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	m := s.items[tenant]
	if m == nil {
		return SQLSessionState{}, false
	}
	st, ok := m[sessionID]
	return st, ok
}

func (s *SQLSessionStore) Save(tenant string, st SQLSessionState) {
	if s == nil || strings.TrimSpace(st.SessionID) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.items[tenant] == nil {
		s.items[tenant] = make(map[string]SQLSessionState)
	}
	s.items[tenant][st.SessionID] = st
}

func (s *SQLSessionStore) Delete(tenant, sessionID string) {
	if s == nil || strings.TrimSpace(sessionID) == "" {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if m := s.items[tenant]; m != nil {
		delete(m, sessionID)
	}
}

func AppendSessionTurn(history []SessionTurn, userQ, assistantSQL, status string) []SessionTurn {
	out := append(append([]SessionTurn(nil), history...), SessionTurn{User: strings.TrimSpace(userQ), AssistantSQL: strings.TrimSpace(assistantSQL), Status: status})
	if len(out) > MaxSessionTurns {
		out = out[len(out)-MaxSessionTurns:]
	}
	return out
}

func BuildSessionQuestion(prev SQLSessionState, current string) string {
	cur := strings.TrimSpace(current)
	if len(prev.History) == 0 {
		return MergeSessionQuestion(prev.LastQuestion, cur)
	}
	startIdx := 0
	if len(prev.History) > maxPromptHistoryTurns {
		startIdx = len(prev.History) - maxPromptHistoryTurns
	}
	lastSQLIdx := -1
	for i := len(prev.History) - 1; i >= startIdx; i-- {
		if prev.History[i].AssistantSQL != "" {
			lastSQLIdx = i
			break
		}
	}
	var sb strings.Builder
	sb.WriteString("CONVERSATION_HISTORY:\n")
	for i := startIdx; i < len(prev.History); i++ {
		t := prev.History[i]
		fmt.Fprintf(&sb, "- Turn %d User: %s", i+1, truncateRunes(t.User, 150))
		if i == lastSQLIdx {
			fmt.Fprintf(&sb, "\n  Last Assistant SQL: %s", compactSQLForPrompt(t.AssistantSQL))
		} else if t.AssistantSQL != "" {
			sb.WriteString(" [SQL generated]")
		}
		sb.WriteByte('\n')
	}
	if ovTxt := FormatActiveOverrides(prev.EffectiveOverrides(), prev.Breakdown); ovTxt != "" {
		sb.WriteString(ovTxt)
	}
	sb.WriteString("CURRENT_USER_REQUEST: " + cur)
	return sb.String()
}

func compactSQLForPrompt(sqlText string) string {
	s := strings.Join(strings.Fields(strings.TrimSpace(sqlText)), " ")
	const prefix = "SELECT * FROM ("
	if strings.HasPrefix(strings.ToUpper(s), prefix) {
		if idx := strings.LastIndex(strings.ToLower(s), ") as _eais_ro_query"); idx > len(prefix) {
			s = strings.TrimSpace(s[len(prefix):idx])
		}
	}
	return s
}

func truncateRunes(s string, max int) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= max {
		return string(r)
	}
	return string(r[:max]) + "..."
}

func MergeSessionQuestion(prevLast, current string) string {
	cur, prev := strings.TrimSpace(current), strings.TrimSpace(prevLast)
	if prev == "" || strings.EqualFold(prev, cur) {
		return cur
	}
	if idx := strings.Index(prev, "\nFOLLOW_UP: "); idx > 0 {
		prev = strings.TrimSpace(prev[:idx])
	}
	if len(prev) > 350 {
		prev = prev[:350]
	}
	return prev + "\nFOLLOW_UP: " + cur
}

func matchingBreakdownDims(spec *BreakdownSpec, q string, snap SchemaSnapshot) []string {
	if spec == nil || len(spec.Dimensions) == 0 || hasAnyPhrase(foldVietnameseASCII(q), noBreakdownPhrases) {
		return nil
	}
	low := strings.ToLower(q)
	if tgt := strings.ToLower(strings.TrimSpace(spec.Table)); tgt != "" && len(snap.Tables) > 0 {
		found := false
		for _, tbl := range snap.Tables {
			if strings.EqualFold(tbl.Name, tgt) {
				found = true
				break
			}
		}
		if !found {
			return nil
		}
	}
	var explicit, allCols []string
	for _, d := range spec.Dimensions {
		col := strings.TrimSpace(d.Column)
		if col == "" {
			continue
		}
		allCols = append(allCols, col)
		if strings.Contains(low, strings.ToLower(col)) || (d.Label != "" && strings.Contains(low, strings.ToLower(d.Label))) {
			explicit = append(explicit, col)
		}
	}
	if len(explicit) > 0 {
		return explicit
	}
	return allCols
}

func BuildBreakdownClarification(spec *BreakdownSpec, question string, filters map[string]string) *ClarificationQuestion {
	if spec == nil || len(spec.Dimensions) == 0 || len(filters) > 0 {
		return nil
	}
	low := strings.ToLower(strings.TrimSpace(question))
	for _, kw := range []string{"tất cả", "tat ca", "tìm hết", "tim het", "toàn bộ", "toan bo", "phân nhóm", "phan nhom", "chi tiết", "chi tiet", "từng loại"} {
		if strings.Contains(low, kw) {
			return nil
		}
	}
	for _, dim := range spec.Dimensions {
		if col := strings.ToLower(strings.TrimSpace(dim.Column)); col != "" && (strings.Contains(low, col) || strings.Contains(low, "theo "+col)) {
			return nil
		}
		if lbl := strings.ToLower(strings.TrimSpace(dim.Label)); lbl != "" && strings.Contains(low, "theo "+lbl) {
			return nil
		}
		for k, v := range dim.Values {
			if (k != "" && strings.Contains(low, strings.ToLower(k))) || (v != "" && strings.Contains(low, strings.ToLower(v))) {
				return nil
			}
		}
	}
	var dimLabels []string
	options := make([]string, 0, 8)
	for _, dim := range spec.Dimensions {
		lbl := strings.TrimSpace(dim.Label)
		if lbl == "" {
			lbl = dim.Column
		}
		dimLabels = append(dimLabels, lbl)
		keys := make([]string, 0, len(dim.Values))
		for k := range dim.Values {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			options = append(options, fmt.Sprintf("%s=%s (%s)", dim.Column, k, dim.Values[k]))
		}
	}
	allOpt := "Tất cả (phân nhóm theo " + strings.Join(dimLabels, " & ") + ")"
	options = append([]string{allOpt}, options...)
	target := strings.TrimSpace(spec.Label)
	if target == "" {
		target = spec.Table
	}
	return &ClarificationQuestion{
		Slot:     "breakdown_scope",
		Question: fmt.Sprintf("Bạn muốn thống kê %s theo phạm vi nào (tất cả phân nhóm, hay lọc theo %s)?", target, strings.Join(dimLabels, ", ")),
		Options:  options,
	}
}
