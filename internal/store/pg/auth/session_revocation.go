package auth

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

func (s *AuthRepo) RevokeSubjectSessions(ctx context.Context, tenantID contracts.TenantID, subject, revokedBy string) (time.Time, error) {
	if s == nil || !s.db.Ready() {
		return time.Time{}, fmt.Errorf("pgstore: store is not initialized")
	}
	sub := strings.TrimSpace(subject)
	if sub == "" {
		return time.Time{}, contracts.Errorf(contracts.FaultInput, "subject không được để trống")
	}
	now := time.Now().UTC()
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			UPDATE eais_delegations
			SET revoked_at = $1
			WHERE tenant_id = $2 AND subject_sub = $3 AND revoked_at IS NULL`,
			now, string(tenantID), sub); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_subject_revocations (tenant_id, subject, revoked_before, revoked_by, updated_at)
			VALUES ($1, $2, $3, $4, now())
			ON CONFLICT (tenant_id, subject) DO UPDATE
			SET revoked_before = GREATEST(eais_subject_revocations.revoked_before, EXCLUDED.revoked_before),
			    revoked_by = EXCLUDED.revoked_by,
			    updated_at = now()`,
			string(tenantID), sub, now, strings.TrimSpace(revokedBy))
		return err
	})
	return now, err
}

func (s *AuthRepo) SubjectRevokedBefore(ctx context.Context, tenantID contracts.TenantID, subject string) (time.Time, bool, error) {
	if s == nil || !s.db.Ready() {
		return time.Time{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	sub := strings.TrimSpace(subject)
	if sub == "" {
		return time.Time{}, false, nil
	}
	var at time.Time
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT revoked_before
			FROM eais_subject_revocations
			WHERE tenant_id = $1 AND subject = $2`,
			string(tenantID), sub).Scan(&at)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return nil
	})
	return at.UTC(), found, err
}
