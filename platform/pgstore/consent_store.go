package pgstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

type ConsentRecord struct {
	ID         string             `json:"id"`
	TenantID   contracts.TenantID `json:"tenant_id"`
	Subject    string             `json:"subject"`
	Purpose    string             `json:"purpose"`
	Granted    bool               `json:"granted"`
	Note       string             `json:"note,omitempty"`
	RecordedBy string             `json:"recorded_by,omitempty"`
	RecordedAt time.Time          `json:"recorded_at"`
}

func (s *Store) ListConsents(ctx context.Context, tenantID contracts.TenantID, limit int) ([]ConsentRecord, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	out := []ConsentRecord{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, subject, purpose, granted, note, recorded_by, recorded_at
			FROM eais_consents
			WHERE tenant_id = $1
			ORDER BY recorded_at DESC
			LIMIT $2`, string(tenantID), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ConsentRecord
			if err := rows.Scan(&r.ID, &r.TenantID, &r.Subject, &r.Purpose, &r.Granted, &r.Note, &r.RecordedBy, &r.RecordedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) RecordConsent(ctx context.Context, tenantID contracts.TenantID, rec ConsentRecord) (ConsentRecord, error) {
	if s == nil || s.pool == nil {
		return ConsentRecord{}, fmt.Errorf("pgstore: store is not initialized")
	}
	sub := strings.TrimSpace(rec.Subject)
	purpose := strings.TrimSpace(rec.Purpose)
	if sub == "" || purpose == "" {
		return ConsentRecord{}, contracts.Errorf(contracts.FaultInput, "subject và purpose không được rỗng")
	}
	id := "cns-" + uuid.NewString()[:8]
	var recordedAt time.Time
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_consents (id, tenant_id, subject, purpose, granted, note, recorded_by, recorded_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now())
			RETURNING recorded_at`,
			id, string(tenantID), sub, purpose, rec.Granted, strings.TrimSpace(rec.Note), strings.TrimSpace(rec.RecordedBy)).Scan(&recordedAt)
	})
	if err != nil {
		return ConsentRecord{}, err
	}
	return ConsentRecord{
		ID:         id,
		TenantID:   tenantID,
		Subject:    sub,
		Purpose:    purpose,
		Granted:    rec.Granted,
		Note:       strings.TrimSpace(rec.Note),
		RecordedBy: strings.TrimSpace(rec.RecordedBy),
		RecordedAt: recordedAt,
	}, nil
}
