package org

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type SheetOpsAssetRow = storecontracts.SheetOpsAssetRow

func (s *OrgRepo) ListSheetOpsAssetNames(ctx context.Context, tenantID contracts.TenantID, kind string) ([]string, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	var out []string
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT asset_name
			FROM eais_sheetops_assets
			WHERE tenant_id = $1 AND asset_kind = $2
			ORDER BY asset_name ASC`, string(tenantID), k)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			out = append(out, name)
		}
		return rows.Err()
	})
	return out, err
}

func (s *OrgRepo) GetSheetOpsAsset(ctx context.Context, tenantID contracts.TenantID, kind, name string) (SheetOpsAssetRow, bool, error) {
	if s == nil || !s.db.Ready() {
		return SheetOpsAssetRow{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	n := strings.TrimSpace(name)
	var out SheetOpsAssetRow
	found := false
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var rawJSON []byte
		err := tx.QueryRow(ctx, `
			SELECT tenant_id, asset_kind, asset_name, content_json, content_bytes, updated_by, updated_at
			FROM eais_sheetops_assets
			WHERE tenant_id = $1 AND asset_kind = $2 AND asset_name = $3`,
			string(tenantID), k, n,
		).Scan(&out.TenantID, &out.AssetKind, &out.AssetName, &rawJSON, &out.ContentBytes, &out.UpdatedBy, &out.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(rawJSON) > 0 {
			out.ContentJSON = rawJSON
		}
		found = true
		return nil
	})
	return out, found, err
}

func (s *OrgRepo) UpsertSheetOpsAsset(ctx context.Context, tenantID contracts.TenantID, row SheetOpsAssetRow) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(row.AssetKind))
	n := strings.TrimSpace(row.AssetName)
	if k == "" || n == "" {
		return fmt.Errorf("pgstore: asset_kind and asset_name are required")
	}
	var jsonArg any
	if len(row.ContentJSON) > 0 {
		jsonArg = string(row.ContentJSON)
	}
	var bytesArg any
	if len(row.ContentBytes) > 0 {
		bytesArg = row.ContentBytes
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sheetops_assets (tenant_id, asset_kind, asset_name, content_json, content_bytes, updated_by, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, now())
			ON CONFLICT (tenant_id, asset_kind, asset_name)
			DO UPDATE SET
				content_json = EXCLUDED.content_json,
				content_bytes = EXCLUDED.content_bytes,
				updated_by = EXCLUDED.updated_by,
				updated_at = now()`,
			string(tenantID), k, n, jsonArg, bytesArg, strings.TrimSpace(row.UpdatedBy),
		)
		return err
	})
}

func (s *OrgRepo) DeleteSheetOpsAsset(ctx context.Context, tenantID contracts.TenantID, kind, name string) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	n := strings.TrimSpace(name)
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM eais_sheetops_assets
			WHERE tenant_id = $1 AND asset_kind = $2 AND asset_name = $3`,
			string(tenantID), k, n,
		)
		return err
	})
}
