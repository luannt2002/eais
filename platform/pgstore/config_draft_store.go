package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
)

type ConfigDraftRecord struct {
	TenantID    contracts.TenantID   `json:"tenant_id"`
	BaseVersion int                  `json:"base_version"`
	Bundle      overlay.ConfigBundle `json:"bundle"`
	UpdatedAt   time.Time            `json:"updated_at"`
}

func (s *Store) GetConfigDraft(ctx context.Context, tenantID contracts.TenantID) (ConfigDraftRecord, bool, error) {
	if s == nil || s.pool == nil {
		return ConfigDraftRecord{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var rec ConfigDraftRecord
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT base_version, bundle, updated_at
			FROM eais_config_drafts
			WHERE tenant_id = $1`, string(tenantID)).Scan(&rec.BaseVersion, &raw, &rec.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &rec.Bundle); err != nil {
			return err
		}
		rec.TenantID = tenantID
		found = true
		return nil
	})
	return rec, found, err
}

func (s *Store) DiscardConfigDraft(ctx context.Context, tenantID contracts.TenantID) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM eais_config_drafts WHERE tenant_id = $1`, string(tenantID))
		return err
	})
}
