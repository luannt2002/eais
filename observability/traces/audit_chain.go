package traces

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

const auditUnitSep = "\x1f"

type AuditChainRow struct {
	ID        string         `json:"id"`
	TenantID  string         `json:"tenant_id"`
	Action    string         `json:"action"`
	Payload   map[string]any `json:"payload"`
	CreatedAt time.Time      `json:"created_at"`
	PrevHash  string         `json:"prev_hash"`
	RowHash   string         `json:"row_hash"`
}

func ComputeAuditRowHash(row AuditChainRow) string {
	payload := row.Payload
	if payload == nil {
		payload = map[string]any{}
	}
	canonicalPayload, _ := json.Marshal(payload)
	ts := row.CreatedAt.UTC().Truncate(time.Microsecond).Format(time.RFC3339Nano)
	parts := []string{
		strings.TrimSpace(row.PrevHash),
		strings.TrimSpace(row.TenantID),
		strings.TrimSpace(row.ID),
		strings.TrimSpace(row.Action),
		ts,
		string(canonicalPayload),
	}
	sum := sha256.Sum256([]byte(strings.Join(parts, auditUnitSep)))
	return hex.EncodeToString(sum[:])
}

type AuditChainMismatch struct {
	Index    int
	RowID    string
	Reason   string
	Expected string
	Actual   string
}

func VerifyAuditChain(rows []AuditChainRow) []AuditChainMismatch {
	return VerifyAuditChainFrom(rows, "")
}

func VerifyAuditChainFrom(rows []AuditChainRow, anchorPrevHash string) []AuditChainMismatch {
	var mismatches []AuditChainMismatch
	expectedPrev := anchorPrevHash
	for i, r := range rows {
		if r.PrevHash != expectedPrev {
			mismatches = append(mismatches, AuditChainMismatch{
				Index:    i,
				RowID:    r.ID,
				Reason:   "prev_hash_mismatch",
				Expected: expectedPrev,
				Actual:   r.PrevHash,
			})
		}
		computed := ComputeAuditRowHash(r)
		if r.RowHash != computed {
			mismatches = append(mismatches, AuditChainMismatch{
				Index:    i,
				RowID:    r.ID,
				Reason:   "row_hash_mismatch",
				Expected: computed,
				Actual:   r.RowHash,
			})
		}
		expectedPrev = r.RowHash
	}
	return mismatches
}

type AuditChainStore interface {
	Append(ctx context.Context, tenantID contracts.TenantID, traceID, action string, payload map[string]any, at time.Time) (AuditChainRow, error)
	Rows(ctx context.Context, tenantID contracts.TenantID) ([]AuditChainRow, error)
}

type MemoryAuditChainStore struct {
	mu      sync.Mutex
	maxRows int
	chains  map[contracts.TenantID][]AuditChainRow
	anchors map[contracts.TenantID]string
}

func NewMemoryAuditChainStore(maxRows int) *MemoryAuditChainStore {
	if maxRows <= 0 {
		maxRows = 1024
	}
	return &MemoryAuditChainStore{
		maxRows: maxRows,
		chains:  make(map[contracts.TenantID][]AuditChainRow),
		anchors: make(map[contracts.TenantID]string),
	}
}

func (c *MemoryAuditChainStore) Append(_ context.Context, tenantID contracts.TenantID, traceID, action string, payload map[string]any, at time.Time) (AuditChainRow, error) {
	if c == nil || tenantID == "" || strings.TrimSpace(traceID) == "" {
		return AuditChainRow{}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	rows := c.chains[tenantID]
	prevHash := ""
	if n := len(rows); n > 0 {
		prevHash = rows[n-1].RowHash
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	row := AuditChainRow{
		ID:        traceID,
		TenantID:  string(tenantID),
		Action:    action,
		Payload:   cloneAuditPayload(payload),
		CreatedAt: at.UTC(),
		PrevHash:  prevHash,
	}
	row.RowHash = ComputeAuditRowHash(row)
	rows = append(rows, row)
	if len(rows) > c.maxRows {
		rows = append([]AuditChainRow(nil), rows[len(rows)-c.maxRows:]...)
		c.anchors[tenantID] = rows[0].PrevHash
	}
	c.chains[tenantID] = rows
	row.Payload = cloneAuditPayload(row.Payload)
	return row, nil
}

func (c *MemoryAuditChainStore) AnchorPrevHash(tenantID contracts.TenantID) string {
	if c == nil || tenantID == "" {
		return ""
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.anchors[tenantID]
}

func (c *MemoryAuditChainStore) Rows(_ context.Context, tenantID contracts.TenantID) ([]AuditChainRow, error) {
	if c == nil || tenantID == "" {
		return []AuditChainRow{}, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	src := c.chains[tenantID]
	if len(src) == 0 {
		return []AuditChainRow{}, nil
	}
	out := make([]AuditChainRow, len(src))
	for i, r := range src {
		r.Payload = cloneAuditPayload(r.Payload)
		out[i] = r
	}
	return out, nil
}

func cloneAuditPayload(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	out := make(map[string]any, len(in))
	for k, v := range in {
		out[k] = cloneAuditValue(v)
	}
	return out
}

func cloneAuditValue(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return cloneAuditPayload(x)
	case []any:
		cp := make([]any, len(x))
		for i, item := range x {
			cp[i] = cloneAuditValue(item)
		}
		return cp
	default:
		return v
	}
}
