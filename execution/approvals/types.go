package approvals

import (
	"context"
	"errors"
	"strings"
	"time"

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

func ValidateDecision(rec Record, approverID string) error {
	if rec.Status != StatusPending {
		return ErrAlreadyDecided
	}
	if strings.EqualFold(strings.TrimSpace(approverID), strings.TrimSpace(rec.RequestedBy)) {
		return ErrSelfApproval
	}
	return nil
}

func CloneRecord(rec Record) Record {
	rec.Payload = clonePayload(rec.Payload)
	if rec.DecidedAt != nil {
		t := *rec.DecidedAt
		rec.DecidedAt = &t
	}
	return rec
}

func clonePayload(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = cloneValue(v)
	}
	return out
}

func cloneValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return clonePayload(x)
	case []any:
		cp := make([]any, len(x))
		for i, item := range x {
			cp[i] = cloneValue(item)
		}
		return cp
	case []string:
		cp := make([]string, len(x))
		copy(cp, x)
		return cp
	default:
		return v
	}
}
