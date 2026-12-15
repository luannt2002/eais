package pgstore

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

type ReportRecordView struct {
	UnitKey     string `json:"unit_key"`
	Channel     string `json:"channel"`
	SenderID    string `json:"sender_id"`
	OccurredOn  string `json:"occurred_on,omitempty"`
	Entity      string `json:"entity"`
	Metric      string `json:"metric"`
	ValueNumber string `json:"value_number"`
	ValueUnit   string `json:"value_unit"`
	Kind        string `json:"kind"`
	Disposition string `json:"disposition"`
	Reason      string `json:"reason,omitempty"`
	Detail      string `json:"detail,omitempty"`
}

type DiscrepancyTicketView struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	SubjectKey  string `json:"subject_key"`
	Metric      string `json:"metric"`
	Day         string `json:"day"`
	LeftMetric  string `json:"left_metric"`
	LeftValue   string `json:"left_value"`
	LeftUnit    string `json:"left_unit"`
	RightMetric string `json:"right_metric"`
	RightValue  string `json:"right_value"`
	RightUnit   string `json:"right_unit"`
	Diff        string `json:"diff"`
	Formula     string `json:"formula"`
	CreatedBy   string `json:"created_by"`
	CreatedAt   string `json:"created_at"`
}

type ReportRecordsResponse struct {
	ByDisposition map[string]int     `json:"by_disposition"`
	Records       []ReportRecordView `json:"records"`
}

func (s *Store) ListReportRecords(ctx context.Context, tenantID contracts.TenantID, disposition string, limit int) (ReportRecordsResponse, error) {
	if s == nil || s.pool == nil {
		return ReportRecordsResponse{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := ReportRecordsResponse{
		ByDisposition: map[string]int{},
		Records:       make([]ReportRecordView, 0),
	}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		cRows, cerr := tx.Query(ctx, `SELECT disposition, COUNT(*)::int FROM eais_report_records GROUP BY disposition`)
		if cerr != nil {
			return cerr
		}
		for cRows.Next() {
			var d string
			var cnt int
			if serr := cRows.Scan(&d, &cnt); serr == nil {
				out.ByDisposition[d] = cnt
			}
		}
		cRows.Close()

		rows, qerr := tx.Query(ctx, `
			SELECT unit_key, channel, sender_id, COALESCE(occurred_on::text, ''), entity, metric,
				value_number, value_unit, kind, disposition, reason, detail
			FROM eais_report_records
			WHERE ($1 = '' OR disposition = $1)
			ORDER BY occurred_on DESC NULLS LAST, unit_key DESC
			LIMIT $2`,
			strings.ToUpper(strings.TrimSpace(disposition)), limit)
		if qerr != nil {
			return qerr
		}
		defer rows.Close()
		for rows.Next() {
			var r ReportRecordView
			if serr := rows.Scan(&r.UnitKey, &r.Channel, &r.SenderID, &r.OccurredOn, &r.Entity, &r.Metric,
				&r.ValueNumber, &r.ValueUnit, &r.Kind, &r.Disposition, &r.Reason, &r.Detail); serr != nil {
				return serr
			}
			out.Records = append(out.Records, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) ListDiscrepancyTickets(ctx context.Context, tenantID contracts.TenantID, status string, limit int) ([]DiscrepancyTicketView, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	out := make([]DiscrepancyTicketView, 0)
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, qerr := tx.Query(ctx, `
			SELECT id, status, subject_key, metric, day::text,
				left_metric, left_value::text, left_unit,
				right_metric, right_value::text, right_unit,
				diff::text, formula, created_by, created_at
			FROM eais_discrepancy_tickets
			WHERE ($1 = '' OR status = $1)
			ORDER BY created_at DESC
			LIMIT $2`,
			strings.ToUpper(strings.TrimSpace(status)), limit)
		if qerr != nil {
			return qerr
		}
		defer rows.Close()
		for rows.Next() {
			var t DiscrepancyTicketView
			var createdAt time.Time
			if serr := rows.Scan(&t.ID, &t.Status, &t.SubjectKey, &t.Metric, &t.Day,
				&t.LeftMetric, &t.LeftValue, &t.LeftUnit,
				&t.RightMetric, &t.RightValue, &t.RightUnit,
				&t.Diff, &t.Formula, &t.CreatedBy, &createdAt); serr != nil {
				return serr
			}
			t.CreatedAt = createdAt.UTC().Format(time.RFC3339)
			out = append(out, t)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) ResolveDiscrepancyTicket(ctx context.Context, tenantID contracts.TenantID, ticketID string) (bool, error) {
	if s == nil || s.pool == nil {
		return false, fmt.Errorf("pgstore: store is not initialized")
	}
	id := strings.TrimSpace(ticketID)
	if id == "" {
		return false, contracts.Errorf(contracts.FaultInput, "ticket_id không được để trống")
	}
	updated := false
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, uerr := tx.Exec(ctx, `
			UPDATE eais_discrepancy_tickets
			SET status = 'RESOLVED'
			WHERE id = $1 AND status <> 'RESOLVED'`, id)
		if uerr != nil {
			return uerr
		}
		updated = tag.RowsAffected() > 0
		return nil
	})
	return updated, err
}

type ReconcilePersistInput struct {
	RecordKey   string
	TicketID    string
	Actor       string
	Unit        string
	LeftValue   string
	RightValue  string
	Diff        string
	Tolerance   string
	Disposition string
	PackVersion string
	CodeVersion string
}

func (s *Store) PersistReconcileOutcome(ctx context.Context, tenantID contracts.TenantID, in ReconcilePersistInput) (string, error) {
	if s == nil || s.pool == nil {
		return "", fmt.Errorf("pgstore: store is not initialized")
	}
	now := time.Now().UTC()
	day := now.Format("2006-01-02")
	unit := strings.TrimSpace(in.Unit)
	if unit == "" {
		unit = "unit"
	}
	ticketID := ""
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		detail := fmt.Sprintf("left=%s right=%s diff=%s tol=%s %s", in.LeftValue, in.RightValue, in.Diff, in.Tolerance, unit)
		reason := ""
		recipient := ""
		if in.Disposition == "HELD" {
			reason = "number_reading_uncertain"
			recipient = in.Actor
		}
		sum := sha256.Sum256([]byte(detail))
		digest := hex.EncodeToString(sum[:])
		if _, err := tx.Exec(ctx, `
			INSERT INTO eais_report_records (
				tenant_id, unit_key, channel, source_type, sender_id, sent_at, occurred_on,
				entity, metric, value_number, value_unit, kind, raw, disposition, reason, detail, recipient,
				version, pack_version, fingerprint, content_sha256
			) VALUES ($1, $2, 'console', 'reconcile', $3, $4, $5::date, 'manual-reconcile', 'delta', $6, $7, 'OCCURRED', $8, $9, $10, $11, $12, 1, $13, $14, $14)`,
			string(tenantID), in.RecordKey, in.Actor, now, day, in.Diff, unit, []byte(detail), in.Disposition, reason, detail, recipient, in.PackVersion, digest,
		); err != nil {
			return err
		}
		if in.Disposition == "HELD" {
			ticketID = in.TicketID
			if _, err := tx.Exec(ctx, `
				INSERT INTO eais_discrepancy_tickets (
					tenant_id, id, status, entity_id, subject_key, metric, day,
					left_metric, left_value, left_unit, right_metric, right_value, right_unit,
					diff, approx, formula, evidence, created_by, created_at, pack_version, code_version, command_id
				) VALUES (
					$1, $2, 'OPEN', 'manual-reconcile', $3, 'delta', $4::date,
					'source_a', $5::numeric, $6, 'source_b', $7::numeric, $6,
					$8::numeric, false, 'left - right (big.Rat)', '[]'::jsonb, $9, $10, $11, $12, $2
				)`,
				string(tenantID), ticketID, in.RecordKey, day,
				in.LeftValue, unit, in.RightValue, in.Diff,
				in.Actor, now, in.PackVersion, in.CodeVersion,
			); err != nil {
				return err
			}
		}
		return nil
	})
	return ticketID, err
}

var reportDecisionDisposition = map[string]string{
	"KEEP_BOTH": "ACCEPTED",
	"APPLY":     "ACCEPTED",
	"REJECT":    "REJECTED",
}

func (s *Store) DecideReportRecord(ctx context.Context, tenantID contracts.TenantID, unitKey, decision, actor string) (string, bool, error) {
	if s == nil || s.pool == nil {
		return "", false, fmt.Errorf("pgstore: store is not initialized")
	}
	key := strings.TrimSpace(unitKey)
	dec := strings.ToUpper(strings.TrimSpace(decision))
	nextDisp, ok := reportDecisionDisposition[dec]
	if key == "" || !ok {
		return "", false, contracts.Errorf(contracts.FaultInput, "unit_key hoặc decision không hợp lệ (hỗ trợ KEEP_BOTH, APPLY, REJECT)")
	}
	now := time.Now().UTC()
	updated := false
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, uerr := tx.Exec(ctx, `
			UPDATE eais_report_records
			SET disposition = $1, decision = $2, decided_by = $3, decided_at = $4,
				reason = CASE WHEN $1 = 'ACCEPTED' THEN '' ELSE reason END
			WHERE unit_key = $5`,
			nextDisp, dec, strings.TrimSpace(actor), now, key)
		if uerr != nil {
			return uerr
		}
		updated = tag.RowsAffected() > 0
		return nil
	})
	return nextDisp, updated, err
}
