package approvals

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
)

type Status string

const (
	StatusPending  Status = "pending"
	StatusApproved Status = "approved"
	StatusRejected Status = "rejected"
)

var (
	ErrInvalidInput   = errors.New("approvals: invalid input")
	ErrNotFound       = errors.New("approvals: record not found in tenant")
	ErrAlreadyDecided = errors.New("approvals: record already decided")
	ErrSelfApproval   = errors.New("approvals: requester cannot approve own request")
)

type Record struct {
	ID          string             `json:"id"`
	TenantID    contracts.TenantID `json:"tenant_id"`
	Action      string             `json:"action"`
	Summary     string             `json:"summary"`
	Payload     map[string]any     `json:"payload,omitempty"`
	RequestedBy string             `json:"requested_by"`
	Status      Status             `json:"status"`
	DecidedBy   string             `json:"decided_by,omitempty"`
	Reason      string             `json:"reason,omitempty"`
	CreatedAt   time.Time          `json:"created_at"`
	DecidedAt   *time.Time         `json:"decided_at,omitempty"`
}

type Store interface {
	Submit(ctx context.Context, tenantID contracts.TenantID, requestedBy, action, summary string, payload map[string]any) (Record, error)
	List(ctx context.Context, tenantID contracts.TenantID, statusFilter string) ([]Record, error)
	Decide(ctx context.Context, tenantID contracts.TenantID, id, approverID string, approve bool, reason string) (Record, error)
}

type MemoryStore struct {
	mu      sync.Mutex
	maxSize int
	byID    map[string]Record
	order   []string
}

func NewMemoryStore(maxSize int) *MemoryStore {
	if maxSize <= 0 {
		maxSize = 1024
	}
	return &MemoryStore{
		maxSize: maxSize,
		byID:    make(map[string]Record),
	}
}

func (m *MemoryStore) Submit(_ context.Context, tenantID contracts.TenantID, requestedBy, action, summary string, payload map[string]any) (Record, error) {
	if tenantID == "" || strings.TrimSpace(requestedBy) == "" || strings.TrimSpace(action) == "" || strings.TrimSpace(summary) == "" {
		return Record{}, ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := Record{
		ID:          "apr-" + uuid.NewString(),
		TenantID:    tenantID,
		Action:      strings.TrimSpace(action),
		Summary:     strings.TrimSpace(summary),
		Payload:     clonePayload(payload),
		RequestedBy: strings.TrimSpace(requestedBy),
		Status:      StatusPending,
		CreatedAt:   time.Now().UTC(),
	}
	m.byID[rec.ID] = rec
	m.order = append(m.order, rec.ID)
	if len(m.order) > m.maxSize {
		evict := m.order[0]
		m.order = m.order[1:]
		delete(m.byID, evict)
	}
	rec.Payload = clonePayload(rec.Payload)
	return rec, nil
}

func (m *MemoryStore) List(_ context.Context, tenantID contracts.TenantID, statusFilter string) ([]Record, error) {
	if tenantID == "" {
		return nil, ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	filter := strings.ToLower(strings.TrimSpace(statusFilter))
	out := make([]Record, 0)
	for _, id := range m.order {
		rec, ok := m.byID[id]
		if !ok || rec.TenantID != tenantID {
			continue
		}
		if filter != "" && string(rec.Status) != filter {
			continue
		}
		rec.Payload = clonePayload(rec.Payload)
		out = append(out, rec)
	}
	slices.Reverse(out)
	return out, nil
}

func (m *MemoryStore) Decide(_ context.Context, tenantID contracts.TenantID, id, approverID string, approve bool, reason string) (Record, error) {
	if tenantID == "" || strings.TrimSpace(id) == "" || strings.TrimSpace(approverID) == "" {
		return Record{}, ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.byID[id]
	if !ok || rec.TenantID != tenantID {
		return Record{}, ErrNotFound
	}
	if rec.Status != StatusPending {
		return rec, ErrAlreadyDecided
	}
	if strings.EqualFold(strings.TrimSpace(approverID), rec.RequestedBy) {
		return rec, ErrSelfApproval
	}
	now := time.Now().UTC()
	rec.DecidedBy = strings.TrimSpace(approverID)
	rec.Reason = strings.TrimSpace(reason)
	rec.DecidedAt = &now
	if approve {
		rec.Status = StatusApproved
	} else {
		rec.Status = StatusRejected
	}
	m.byID[id] = rec
	rec.Payload = clonePayload(rec.Payload)
	return rec, nil
}

func clonePayload(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		switch x := v.(type) {
		case map[string]any:
			out[k] = clonePayload(x)
		case []any:
			cp := make([]any, len(x))
			copy(cp, x)
			out[k] = cp
		default:
			out[k] = v
		}
	}
	return out
}
