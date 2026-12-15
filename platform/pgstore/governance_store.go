package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/observability/traces"
)

type PGApprovalStore struct {
	store *Store
}

func NewPGApprovalStore(st *Store) (*PGApprovalStore, error) {
	if st == nil || st.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	return &PGApprovalStore{store: st}, nil
}

func (p *PGApprovalStore) Submit(ctx context.Context, tenantID contracts.TenantID, requestedBy, action, summary string, payload map[string]any) (approvals.Record, error) {
	if tenantID == "" || strings.TrimSpace(requestedBy) == "" || strings.TrimSpace(action) == "" || strings.TrimSpace(summary) == "" {
		return approvals.Record{}, approvals.ErrInvalidInput
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return approvals.Record{}, err
	}
	if len(payload) == 0 {
		rawPayload = []byte("{}")
	}
	rec := approvals.Record{
		ID:          "apr-" + uuid.NewString()[:8],
		TenantID:    tenantID,
		Action:      strings.TrimSpace(action),
		Summary:     strings.TrimSpace(summary),
		Payload:     payload,
		RequestedBy: strings.TrimSpace(requestedBy),
		Status:      approvals.StatusPending,
		CreatedAt:   time.Now().UTC(),
	}
	err = runTenantTx(ctx, p.store, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_approvals (tenant_id, id, action, summary, payload, requested_by, status)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6, 'pending')
			RETURNING created_at`,
			string(tenantID), rec.ID, rec.Action, rec.Summary, string(rawPayload), rec.RequestedBy,
		).Scan(&rec.CreatedAt)
	})
	return rec, err
}

func (p *PGApprovalStore) List(ctx context.Context, tenantID contracts.TenantID, statusFilter string) ([]approvals.Record, error) {
	if tenantID == "" {
		return nil, approvals.ErrInvalidInput
	}
	filter := strings.ToLower(strings.TrimSpace(statusFilter))
	out := make([]approvals.Record, 0)
	err := runTenantTx(ctx, p.store, tenantID, func(tx pgx.Tx) error {
		rows, qErr := tx.Query(ctx, `
			SELECT id, action, summary, payload, requested_by, status, decided_by, reason, created_at, decided_at
			FROM eais_approvals
			WHERE tenant_id = $1 AND ($2 = '' OR status = $2)
			ORDER BY created_at DESC
			LIMIT 200`,
			string(tenantID), filter,
		)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var rec approvals.Record
			var rawPayload []byte
			var statusStr string
			if sErr := rows.Scan(&rec.ID, &rec.Action, &rec.Summary, &rawPayload, &rec.RequestedBy, &statusStr, &rec.DecidedBy, &rec.Reason, &rec.CreatedAt, &rec.DecidedAt); sErr != nil {
				return sErr
			}
			rec.TenantID = tenantID
			rec.Status = approvals.Status(statusStr)
			if len(rawPayload) > 0 {
				_ = json.Unmarshal(rawPayload, &rec.Payload)
			}
			out = append(out, rec)
		}
		return rows.Err()
	})
	return out, err
}

func (p *PGApprovalStore) Decide(ctx context.Context, tenantID contracts.TenantID, id, approverID string, approve bool, reason string) (approvals.Record, error) {
	if tenantID == "" || strings.TrimSpace(id) == "" || strings.TrimSpace(approverID) == "" {
		return approvals.Record{}, approvals.ErrInvalidInput
	}
	var rec approvals.Record
	err := runTenantTx(ctx, p.store, tenantID, func(tx pgx.Tx) error {
		var rawPayload []byte
		var statusStr string
		err := tx.QueryRow(ctx, `
			SELECT id, action, summary, payload, requested_by, status, decided_by, reason, created_at, decided_at
			FROM eais_approvals
			WHERE tenant_id = $1 AND id = $2
			FOR UPDATE`,
			string(tenantID), strings.TrimSpace(id),
		).Scan(&rec.ID, &rec.Action, &rec.Summary, &rawPayload, &rec.RequestedBy, &statusStr, &rec.DecidedBy, &rec.Reason, &rec.CreatedAt, &rec.DecidedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return approvals.ErrNotFound
		}
		if err != nil {
			return err
		}
		rec.TenantID = tenantID
		rec.Status = approvals.Status(statusStr)
		if len(rawPayload) > 0 {
			_ = json.Unmarshal(rawPayload, &rec.Payload)
		}
		if rec.Status != approvals.StatusPending {
			return approvals.ErrAlreadyDecided
		}
		if strings.TrimSpace(approverID) == rec.RequestedBy {
			return approvals.ErrSelfApproval
		}
		nextStatus := approvals.StatusRejected
		if approve {
			nextStatus = approvals.StatusApproved
		}
		var decidedAt time.Time
		if err := tx.QueryRow(ctx, `
			UPDATE eais_approvals
			SET status = $3, decided_by = $4, reason = $5, decided_at = now()
			WHERE tenant_id = $1 AND id = $2
			RETURNING decided_at`,
			string(tenantID), rec.ID, string(nextStatus), strings.TrimSpace(approverID), strings.TrimSpace(reason),
		).Scan(&decidedAt); err != nil {
			return err
		}
		rec.Status = nextStatus
		rec.DecidedBy = strings.TrimSpace(approverID)
		rec.Reason = strings.TrimSpace(reason)
		rec.DecidedAt = &decidedAt
		return nil
	})
	return rec, err
}

type PGAuditChainStore struct {
	store   *Store
	anchors sync.Map
}

func (a *PGAuditChainStore) AnchorPrevHash(tenantID contracts.TenantID) string {
	if a == nil {
		return ""
	}
	if v, ok := a.anchors.Load(tenantID); ok {
		if s, ok := v.(string); ok {
			return s
		}
	}
	return ""
}

func NewPGAuditChainStore(st *Store) (*PGAuditChainStore, error) {
	if st == nil || st.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	return &PGAuditChainStore{store: st}, nil
}

func (a *PGAuditChainStore) Append(ctx context.Context, tenantID contracts.TenantID, traceID, action string, payload map[string]any, at time.Time) (traces.AuditChainRow, error) {
	if tenantID == "" || strings.TrimSpace(traceID) == "" {
		return traces.AuditChainRow{}, nil
	}
	if at.IsZero() {
		at = time.Now().UTC()
	}
	if payload == nil {
		payload = map[string]any{}
	}
	rawPayload, err := json.Marshal(payload)
	if err != nil {
		return traces.AuditChainRow{}, err
	}
	var row traces.AuditChainRow
	err = runTenantTx(ctx, a.store, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", scopedLockKey("eais.audit_chain:", tenantID)); err != nil {
			return err
		}
		var prevHash string
		err := tx.QueryRow(ctx, `
			SELECT row_hash FROM eais_audit_chain
			WHERE tenant_id = $1
			ORDER BY seq DESC LIMIT 1`,
			string(tenantID),
		).Scan(&prevHash)
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		row = traces.AuditChainRow{
			ID:        strings.TrimSpace(traceID),
			TenantID:  string(tenantID),
			Action:    strings.TrimSpace(action),
			Payload:   payload,
			CreatedAt: at.UTC().Truncate(time.Microsecond),
			PrevHash:  prevHash,
		}
		row.RowHash = traces.ComputeAuditRowHash(row)
		_, err = tx.Exec(ctx, `
			INSERT INTO eais_audit_chain (tenant_id, row_id, action, payload, prev_hash, row_hash, created_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7)`,
			string(tenantID), row.ID, row.Action, string(rawPayload), row.PrevHash, row.RowHash, row.CreatedAt,
		)
		return err
	})
	return row, err
}

func (a *PGAuditChainStore) Rows(ctx context.Context, tenantID contracts.TenantID) ([]traces.AuditChainRow, error) {
	if tenantID == "" {
		return []traces.AuditChainRow{}, nil
	}
	out := make([]traces.AuditChainRow, 0)
	anchor := ""
	err := runTenantTx(ctx, a.store, tenantID, func(tx pgx.Tx) error {
		rows, qErr := tx.Query(ctx, `
			SELECT row_id, action, payload, prev_hash, row_hash, created_at
			FROM (
				SELECT seq, row_id, action, payload, prev_hash, row_hash, created_at
				FROM eais_audit_chain
				WHERE tenant_id = $1
				ORDER BY seq DESC
				LIMIT 2001
			) sub
			ORDER BY seq ASC`,
			string(tenantID),
		)
		if qErr != nil {
			return qErr
		}
		defer rows.Close()
		for rows.Next() {
			var r traces.AuditChainRow
			var rawPayload []byte
			if sErr := rows.Scan(&r.ID, &r.Action, &rawPayload, &r.PrevHash, &r.RowHash, &r.CreatedAt); sErr != nil {
				return sErr
			}
			r.TenantID = string(tenantID)
			if len(rawPayload) > 0 {
				_ = json.Unmarshal(rawPayload, &r.Payload)
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	if err == nil {
		if len(out) > 2000 {
			anchor = out[0].RowHash
			out = out[1:]
		}
		a.anchors.Store(tenantID, anchor)
	}
	return out, err
}

var (
	_ approvals.Store        = (*PGApprovalStore)(nil)
	_ traces.AuditChainStore = (*PGAuditChainStore)(nil)
)
