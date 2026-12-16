package sqlguard

import (
	"fmt"
	"sort"
	"strconv"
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

type SQLSessionState struct {
	SessionID    string            `json:"session_id"`
	TenantID     string            `json:"tenant_id"`
	LastQuestion string            `json:"last_question"`
	EntityID     string            `json:"entity_id,omitempty"`
	EntityQuery  string            `json:"entity_query,omitempty"`
	TimeText     string            `json:"time_text,omitempty"`
	Filters      map[string]string `json:"filters,omitempty"`
	Breakdown    *BreakdownSpec    `json:"breakdown,omitempty"`
	UpdatedAt    time.Time         `json:"updated_at"`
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

func FormatBreakdownSummary(rows []map[string]any, spec *BreakdownSpec) string {
	if len(rows) == 0 {
		return ""
	}
	total := int64(0)
	var parts []string
	for _, r := range rows {
		cnt := extractRowCount(r)
		total += cnt
		var dims []string
		if spec != nil {
			for _, d := range spec.Dimensions {
				if v, ok := r[d.Column]; ok && v != nil {
					raw := fmt.Sprint(v)
					if lbl, ok := d.Values[raw]; ok && lbl != "" {
						dims = append(dims, fmt.Sprintf("%s=%s (%s)", d.Column, raw, lbl))
					} else {
						dims = append(dims, fmt.Sprintf("%s=%s", d.Column, raw))
					}
				}
			}
		}
		if len(dims) > 0 {
			parts = append(parts, fmt.Sprintf("%s: %d", strings.Join(dims, ", "), cnt))
		}
	}
	if len(parts) == 0 {
		return fmt.Sprintf("Tổng: %d", total)
	}
	return fmt.Sprintf("Tổng: %d | %s", total, strings.Join(parts, "; "))
}

func extractRowCount(r map[string]any) int64 {
	for _, key := range []string{"cnt", "count", "total", "n"} {
		if v, ok := r[key]; ok && v != nil {
			if n, err := strconv.ParseInt(fmt.Sprint(v), 10, 64); err == nil {
				return n
			}
		}
	}
	for k, v := range r {
		low := strings.ToLower(k)
		if strings.Contains(low, "count") || strings.Contains(low, "total") {
			if n, err := strconv.ParseInt(fmt.Sprint(v), 10, 64); err == nil {
				return n
			}
		}
	}
	return 0
}

type cachedSQLPlan struct {
	plan      SQLWorkflowPlan
	expiresAt time.Time
}

type SQLPlanCache struct {
	mu    sync.RWMutex
	ttl   time.Duration
	items map[string]cachedSQLPlan
}

func NewSQLPlanCache(ttl time.Duration) *SQLPlanCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &SQLPlanCache{ttl: ttl, items: make(map[string]cachedSQLPlan)}
}

func (c *SQLPlanCache) Get(scope, question string, now time.Time) (SQLWorkflowPlan, bool) {
	if c == nil {
		return SQLWorkflowPlan{}, false
	}
	key := scope + "::" + strings.Join(strings.Fields(strings.ToLower(question)), " ")
	c.mu.RLock()
	entry, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || now.After(entry.expiresAt) {
		return SQLWorkflowPlan{}, false
	}
	return entry.plan, true
}

func (c *SQLPlanCache) Set(scope, question string, plan SQLWorkflowPlan, now time.Time) {
	if c == nil || (plan.Status != "ready" && plan.Status != "executed") || strings.TrimSpace(plan.SQL) == "" {
		return
	}
	key := scope + "::" + strings.Join(strings.Fields(strings.ToLower(question)), " ")
	c.mu.Lock()
	c.items[key] = cachedSQLPlan{plan: plan, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()
}
