package traces

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func FormatPrometheus(tenantID string, snap MetricsSnapshot) string {
	var b strings.Builder
	tid := escapePromLabel(tenantID)
	fmt.Fprintf(&b, "# HELP eais_requests_total Total handled requests for tenant.\n")
	fmt.Fprintf(&b, "# TYPE eais_requests_total counter\n")
	fmt.Fprintf(&b, "eais_requests_total{tenant=\"%s\"} %d\n", tid, snap.TotalRequests)
	fmt.Fprintf(&b, "# HELP eais_errors_total Total errored requests for tenant.\n")
	fmt.Fprintf(&b, "# TYPE eais_errors_total counter\n")
	fmt.Fprintf(&b, "eais_errors_total{tenant=\"%s\"} %d\n", tid, snap.ErrorCount)
	fmt.Fprintf(&b, "# HELP eais_latency_ms Request latency percentiles in milliseconds.\n")
	fmt.Fprintf(&b, "# TYPE eais_latency_ms gauge\n")
	fmt.Fprintf(&b, "eais_latency_ms{tenant=\"%s\",quantile=\"0.5\"} %.3f\n", tid, snap.P50LatencyMs)
	fmt.Fprintf(&b, "eais_latency_ms{tenant=\"%s\",quantile=\"0.95\"} %.3f\n", tid, snap.P95LatencyMs)
	if len(snap.ByOutcome) > 0 {
		keys := make([]string, 0, len(snap.ByOutcome))
		for k := range snap.ByOutcome {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		fmt.Fprintf(&b, "# HELP eais_outcomes_total Requests by outcome for tenant.\n")
		fmt.Fprintf(&b, "# TYPE eais_outcomes_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "eais_outcomes_total{tenant=\"%s\",outcome=\"%s\"} %d\n", tid, escapePromLabel(k), snap.ByOutcome[k])
		}
	}
	return b.String()
}

var promLabelReplacer = strings.NewReplacer("\\", "\\\\", "\n", " ", "\r", " ", "\"", "\\\"")

func escapePromLabel(s string) string {
	return promLabelReplacer.Replace(s)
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
		Payload:   clonePayload(payload),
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
	row.Payload = clonePayload(row.Payload)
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
		r.Payload = clonePayload(r.Payload)
		out[i] = r
	}
	return out, nil
}

func clonePayload(in map[string]any) map[string]any {
	if in == nil {
		return nil
	}
	raw, err := json.Marshal(in)
	if err != nil {
		out := make(map[string]any, len(in))
		for k, v := range in {
			out[k] = v
		}
		return out
	}
	var out map[string]any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil
	}
	return out
}
