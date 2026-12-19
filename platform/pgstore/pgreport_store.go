package pgstore

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/reconcile"
)

type PGReportStore struct {
	*reconcile.BackendStore
	backend *pgReportBackend
}

func NewPGReportStore(db TenantTxBeginner, opt reconcile.Options) *PGReportStore {
	b := &pgReportBackend{db: db}
	return &PGReportStore{
		BackendStore: reconcile.NewBackendStore(b, opt),
		backend:      b,
	}
}

func (s *PGReportStore) SetHook(fn func(ctx context.Context, tx pgx.Tx, op string) error) {
	s.backend.hook = fn
}

var _ reconcile.Store = (*PGReportStore)(nil)

type pgReportBackend struct {
	db   TenantTxBeginner
	hook func(ctx context.Context, tx pgx.Tx, op string) error
}

const reportRecordCols = `unit_key, channel, source_type, sender_id, sent_at, COALESCE(to_char(occurred_on, 'YYYY-MM-DD'), ''), entity, metric, value_number, value_unit, approx, kind,
	corrects, raw, attachments::text, note, disposition, reason, detail, recipient, duplicate_of, superseded_by, version, decided_by, decided_at, decision, reviewed_pairs,
	pack_version, trace_id, fingerprint, content_sha256`

const (
	sqlInsertReportRecord = `INSERT INTO eais_report_records (tenant_id, unit_key, channel, source_type, sender_id, sent_at, occurred_on, entity, metric, value_number, value_unit, approx, kind,
			corrects, raw, attachments, note, disposition, reason, detail, recipient, duplicate_of, superseded_by, version, decided_by, decided_at, decision, reviewed_pairs,
			pack_version, trace_id, fingerprint, content_sha256)
		VALUES (current_setting('eais.tenant_id'), $1, $2, $3, $4, $5, NULLIF($6::text, '')::date, $7, $8, $9, $10, $11, $12, $13, $14, $15::jsonb, $16, $17, $18, $19, $20, $21, $22, $23, $24, $25,
			$26, $27, $28, $29, $30, $31)
		ON CONFLICT (tenant_id, unit_key) DO NOTHING`

	sqlUpdateReportRecord = `UPDATE eais_report_records SET channel = $2, source_type = $3, sender_id = $4, sent_at = $5, occurred_on = NULLIF($6::text, '')::date, entity = $7, metric = $8,
			value_number = $9, value_unit = $10, approx = $11, kind = $12, corrects = $13, raw = $14, attachments = $15::jsonb, note = $16, disposition = $17, reason = $18, detail = $19,
			recipient = $20, duplicate_of = $21, superseded_by = $22, version = $23, decided_by = $24, decided_at = $25, decision = $26, reviewed_pairs = $27, pack_version = $28,
			trace_id = $29, fingerprint = $30, content_sha256 = $31
		WHERE unit_key = $1`

	sqlInsertReportVersion = `INSERT INTO eais_report_versions (tenant_id, unit_key, version, content_sha256, fingerprint, raw, snapshot)
		VALUES (current_setting('eais.tenant_id'), $1, $2, $3, $4, $5, $6::jsonb)`

	sqlInsertReportHistory = `INSERT INTO eais_report_history (tenant_id, unit_key, seq, at, actor, event, from_disposition, to_disposition, reason, detail, version, duplicate_of, decision, pack_version)
		VALUES (current_setting('eais.tenant_id'), $1, (SELECT coalesce(max(seq), 0) + 1 FROM eais_report_history WHERE unit_key = $1), $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)`

	sqlInsertReportLedger = `INSERT INTO eais_delivery_ledger (tenant_id, batch_id, ordinal, unit_key, outcome, reason, detail, record_ref, pack_version, trace_id, recorded_at)
		VALUES (current_setting('eais.tenant_id'), $1, $2, $3, $4, $5, $6, $7, $8, $9, $10)`
)

func ClassifyReportPG(err error) error {
	if err == nil {
		return nil
	}
	if reconcile.IsRelockError(err) || errors.Is(err, reconcile.ErrKeyRace) || contracts.FaultOf(err) != "" {
		return err
	}
	var pe *pgconn.PgError
	if !errors.As(err, &pe) {
		if errors.Is(err, pgx.ErrNoRows) || errors.Is(err, pgx.ErrTxCommitRollback) {
			return contracts.Label(contracts.FaultCode, err)
		}
		return contracts.Label(contracts.Infra("postgres"), err)
	}
	class := pe.Code
	if len(class) >= 2 {
		class = class[:2]
	}
	switch {
	case class == "08" || class == "40" || class == "53" || class == "57" || class == "58" || pe.Code == "55P03" || pe.Code == "25006" || pe.Code == "25P03" || pe.Code == "25P04":
		return contracts.Label(contracts.Infra("postgres"), err)
	case class == "22" || class == "23":
		return contracts.Label(contracts.FaultData, err)
	default:
		return contracts.Label(contracts.FaultCode, err)
	}
}

func (b *pgReportBackend) RunTx(ctx context.Context, tenant string, fn func(tx reconcile.Txn) (bool, error)) error {
	tx, err := b.db.BeginTenantTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	commit, err := fn(&pgReportTx{ctx: ctx, tx: tx, tenant: tenant, b: b})
	if commit {
		if cerr := tx.Commit(ctx); cerr != nil {
			return ClassifyReportPG(cerr)
		}
	}
	return ClassifyReportPG(err)
}

func (b *pgReportBackend) read(ctx context.Context, tenant string, fn func(x *pgReportTx) error) error {
	tx, err := b.db.BeginTenantTx(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(context.WithoutCancel(ctx)) }()
	return ClassifyReportPG(fn(&pgReportTx{ctx: ctx, tx: tx, tenant: tenant, b: b}))
}

func (b *pgReportBackend) ReadRecord(ctx context.Context, tenant, key string) (reconcile.Record, bool, error) {
	var out reconcile.Record
	var ok bool
	err := b.read(ctx, tenant, func(x *pgReportTx) error {
		r, err := x.GetRecord(key)
		if r != nil {
			out, ok = *r, true
		}
		return err
	})
	return out, ok, err
}

func (b *pgReportBackend) ReadRecords(ctx context.Context, tenant string) ([]reconcile.Record, error) {
	var out []reconcile.Record
	err := b.read(ctx, tenant, func(x *pgReportTx) error {
		rows, err := x.tx.Query(x.ctx, `SELECT `+reportRecordCols+` FROM eais_report_records ORDER BY unit_key COLLATE "C"`)
		if err != nil {
			return err
		}
		rs, err := x.scanRecords(rows)
		for _, r := range rs {
			out = append(out, *r)
		}
		return err
	})
	return out, err
}

func (b *pgReportBackend) ReadLedger(ctx context.Context, tenant, batchID string) ([]reconcile.DeliveryEntry, error) {
	var out []reconcile.DeliveryEntry
	err := b.read(ctx, tenant, func(x *pgReportTx) error {
		rows, err := x.tx.Query(x.ctx, `SELECT batch_id, ordinal, unit_key, outcome, reason, detail, record_ref, pack_version, trace_id, recorded_at
			FROM eais_delivery_ledger WHERE ($1 = '' OR batch_id = $1) ORDER BY batch_id COLLATE "C", ordinal`, batchID)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			e := reconcile.DeliveryEntry{Tenant: x.tenant}
			var outcome, reason string
			var ord int32
			var at time.Time
			if err := rows.Scan(&e.BatchID, &ord, &e.Key, &outcome, &reason, &e.Detail, &e.RecordRef, &e.PackVersion, &e.TraceID, &at); err != nil {
				return err
			}
			e.Ordinal, e.Outcome, e.Reason, e.RecordedAt = int(ord), reconcile.Outcome(outcome), reconcile.Reason(reason), at.UTC()
			out = append(out, e)
		}
		return rows.Err()
	})
	return out, err
}

func (b *pgReportBackend) ReadHistory(ctx context.Context, tenant, key string) ([]reconcile.HistoryEntry, error) {
	var out []reconcile.HistoryEntry
	err := b.read(ctx, tenant, func(x *pgReportTx) error {
		rows, err := x.tx.Query(x.ctx, `SELECT unit_key, seq, at, actor, event, from_disposition, to_disposition, reason, detail, version, duplicate_of, decision, pack_version
			FROM eais_report_history WHERE unit_key = $1 ORDER BY seq`, key)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			h := reconcile.HistoryEntry{Tenant: x.tenant}
			var seq, ver int32
			var at time.Time
			var from, to, reason, dec string
			if err := rows.Scan(&h.Key, &seq, &at, &h.Actor, &h.Event, &from, &to, &reason, &h.Detail, &ver, &h.DuplicateOf, &dec, &h.PackVersion); err != nil {
				return err
			}
			h.Seq, h.At, h.From, h.To, h.Reason, h.Version, h.Decision = int(seq), at.UTC(), reconcile.Disposition(from), reconcile.Disposition(to), reconcile.Reason(reason), int(ver), reconcile.Decision(dec)
			out = append(out, h)
		}
		return rows.Err()
	})
	return out, err
}
