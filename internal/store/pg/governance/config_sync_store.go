package governance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
)

var (
	_ packloader.ConfigSyncStore    = (*GovRepo)(nil)
	_ packloader.ActiveTenantLister = (*GovRepo)(nil)
)

func (s *GovRepo) ListActiveTenants(ctx context.Context) ([]contracts.TenantID, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	rows, err := s.db.Pool().Query(ctx, `SELECT tenant_id FROM public.eais_list_active_tenants()`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []contracts.TenantID
	for rows.Next() {
		var tid string
		if err := rows.Scan(&tid); err != nil {
			return nil, err
		}
		if tid = strings.TrimSpace(tid); tid != "" {
			out = append(out, contracts.TenantID(tid))
		}
	}
	return out, rows.Err()
}

func (s *GovRepo) LatestConfigVersion(ctx context.Context, tenantID contracts.TenantID) (overlay.VersionSnapshot, bool, error) {
	if s == nil || !s.db.Ready() {
		return overlay.VersionSnapshot{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenantID == "" {
		return overlay.VersionSnapshot{}, false, fmt.Errorf("pgstore: tenant_id is required")
	}
	var snap overlay.VersionSnapshot
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT version, source, bundle, created_at
			FROM eais_config_versions
			WHERE tenant_id = $1
			ORDER BY version DESC
			LIMIT 1`, string(tenantID)).Scan(&snap.Version, &snap.Source, &raw, &snap.CreatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &snap.Bundle); err != nil {
			return err
		}
		found = true
		return nil
	})
	return snap, found, err
}

func (s *GovRepo) SyncPackBundle(ctx context.Context, tenantID contracts.TenantID, bundle overlay.ConfigBundle, source string) (overlay.VersionSnapshot, bool, error) {
	if s == nil || !s.db.Ready() {
		return overlay.VersionSnapshot{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenantID == "" {
		return overlay.VersionSnapshot{}, false, fmt.Errorf("pgstore: tenant_id is required")
	}
	if strings.TrimSpace(source) == "" {
		source = "yaml_sync"
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		return overlay.VersionSnapshot{}, false, err
	}
	var snap overlay.VersionSnapshot
	var changed bool
	err = s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, lockErr := tx.Exec(ctx, "SELECT pg_advisory_xact_lock($1)", pgtx.ScopedLockKey("eais.config_sync:", tenantID)); lockErr != nil {
			return lockErr
		}
		var curVer int
		var curSource string
		var sameBundle bool
		var curAt time.Time
		qErr := tx.QueryRow(ctx, `
			SELECT version, source, (bundle = $2::jsonb), created_at
			FROM eais_config_versions
			WHERE tenant_id = $1
			ORDER BY version DESC
			LIMIT 1`, string(tenantID), string(raw)).Scan(&curVer, &curSource, &sameBundle, &curAt)
		if qErr != nil && !errors.Is(qErr, pgx.ErrNoRows) {
			return qErr
		}
		if len(bundle.PackFiles) > 0 {
			pv, _ := bundle.Extra["pack_version"].(string)
			if _, upErr := tx.Exec(ctx, `SELECT public.eais_upsert_tenant_active($1, $2)`, string(tenantID), pv); upErr != nil {
				return upErr
			}
		}
		if qErr == nil && sameBundle {
			snap = overlay.VersionSnapshot{Version: curVer, Source: curSource, Bundle: bundle.Clone(), CreatedAt: curAt}
			return nil
		}
		nextVer := curVer + 1
		var createdAt time.Time
		if err := tx.QueryRow(ctx, `
			INSERT INTO eais_config_versions (tenant_id, version, source, bundle)
			VALUES ($1, $2, $3, $4::jsonb)
			RETURNING created_at`,
			string(tenantID), nextVer, source, string(raw)).Scan(&createdAt); err != nil {
			return err
		}
		snap = overlay.VersionSnapshot{Version: nextVer, Source: source, Bundle: bundle.Clone(), CreatedAt: createdAt}
		changed = true
		return nil
	})
	return snap, changed, err
}

func (s *GovRepo) ListConfigVersions(ctx context.Context, tenantID contracts.TenantID, limit int) ([]overlay.VersionSnapshot, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenantID == "" {
		return nil, fmt.Errorf("pgstore: tenant_id is required")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var out []overlay.VersionSnapshot
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT version, source, bundle, created_at
			FROM eais_config_versions
			WHERE tenant_id = $1
			ORDER BY version DESC
			LIMIT $2`, string(tenantID), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var snap overlay.VersionSnapshot
			var raw []byte
			if err := rows.Scan(&snap.Version, &snap.Source, &raw, &snap.CreatedAt); err != nil {
				return err
			}
			if err := json.Unmarshal(raw, &snap.Bundle); err != nil {
				return err
			}
			out = append(out, snap)
		}
		return rows.Err()
	})
	return out, err
}

func (s *GovRepo) RollbackConfigVersion(ctx context.Context, tenantID contracts.TenantID, targetVersion int, actor string) (overlay.VersionSnapshot, error) {
	if s == nil || !s.db.Ready() {
		return overlay.VersionSnapshot{}, fmt.Errorf("pgstore: store is not initialized")
	}
	if tenantID == "" || targetVersion <= 0 {
		return overlay.VersionSnapshot{}, overlay.ErrVersionNotFound
	}
	var target overlay.ConfigBundle
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT bundle FROM eais_config_versions
			WHERE tenant_id = $1 AND version = $2`, string(tenantID), targetVersion).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		if err := json.Unmarshal(raw, &target); err != nil {
			return err
		}
		found = true
		return nil
	})
	if err != nil {
		return overlay.VersionSnapshot{}, err
	}
	if !found {
		return overlay.VersionSnapshot{}, overlay.ErrVersionNotFound
	}
	source := fmt.Sprintf("rollback_v%d", targetVersion)
	if a := strings.TrimSpace(actor); a != "" {
		source = fmt.Sprintf("rollback_v%d:%s", targetVersion, a)
	}
	snap, _, err := s.SyncPackBundle(ctx, tenantID, target, source)
	return snap, err
}
