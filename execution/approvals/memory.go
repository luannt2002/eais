package approvals

import (
	"context"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
)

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

func (m *MemoryStore) Submit(ctx context.Context, tenantID contracts.TenantID, requestedBy, action, summary string, payload map[string]any) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	reqBy, act, sum := strings.TrimSpace(requestedBy), strings.TrimSpace(action), strings.TrimSpace(summary)
	if tenantID == "" || reqBy == "" || act == "" || sum == "" {
		return Record{}, ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec := Record{
		ID:          "apr-" + uuid.NewString(),
		TenantID:    tenantID,
		Action:      act,
		Summary:     sum,
		Payload:     clonePayload(payload),
		RequestedBy: reqBy,
		Status:      StatusPending,
		CreatedAt:   time.Now().UTC(),
	}
	m.byID[rec.ID] = rec
	m.order = append(m.order, rec.ID)
	if len(m.order) > m.maxSize {
		evict := m.order[0]
		copy(m.order, m.order[1:])
		m.order[len(m.order)-1] = ""
		m.order = m.order[:len(m.order)-1]
		delete(m.byID, evict)
	}
	return CloneRecord(rec), nil
}

func (m *MemoryStore) List(ctx context.Context, tenantID contracts.TenantID, statusFilter string) ([]Record, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if tenantID == "" {
		return nil, ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	filter := strings.ToLower(strings.TrimSpace(statusFilter))
	out := make([]Record, 0)
	for i := len(m.order) - 1; i >= 0; i-- {
		rec, ok := m.byID[m.order[i]]
		if !ok || rec.TenantID != tenantID {
			continue
		}
		if filter != "" && string(rec.Status) != filter {
			continue
		}
		out = append(out, CloneRecord(rec))
	}
	return out, nil
}

func (m *MemoryStore) Decide(ctx context.Context, tenantID contracts.TenantID, id, approverID string, approve bool, reason string) (Record, error) {
	if err := ctx.Err(); err != nil {
		return Record{}, err
	}
	id = strings.TrimSpace(id)
	approver := strings.TrimSpace(approverID)
	if tenantID == "" || id == "" || approver == "" {
		return Record{}, ErrInvalidInput
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.byID[id]
	if !ok || rec.TenantID != tenantID {
		return Record{}, ErrNotFound
	}
	if err := ValidateDecision(rec, approver); err != nil {
		return CloneRecord(rec), err
	}
	now := time.Now().UTC()
	rec.DecidedBy = approver
	rec.Reason = strings.TrimSpace(reason)
	rec.DecidedAt = &now
	if approve {
		rec.Status = StatusApproved
	} else {
		rec.Status = StatusRejected
	}
	m.byID[id] = rec
	return CloneRecord(rec), nil
}
