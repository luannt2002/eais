package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type ConfigDraftRecord = storecontracts.ConfigDraftRecord

func (s *GovRepo) GetConfigDraft(ctx context.Context, tenantID contracts.TenantID) (ConfigDraftRecord, bool, error) {
	if s == nil || !s.db.Ready() {
		return ConfigDraftRecord{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var rec ConfigDraftRecord
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *GovRepo) DiscardConfigDraft(ctx context.Context, tenantID contracts.TenantID) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `DELETE FROM eais_config_drafts WHERE tenant_id = $1`, string(tenantID))
		return err
	})
}
