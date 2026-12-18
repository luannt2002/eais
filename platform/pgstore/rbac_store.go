package pgstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

type OrgUnitRow struct {
	TenantID          contracts.TenantID `json:"tenant_id"`
	UnitID            string             `json:"unit_id"`
	Name              string             `json:"name"`
	ParentID          string             `json:"parent_id,omitempty"`
	MaterializedPath  string             `json:"materialized_path"`
	SubordinateAccess string             `json:"subordinate_access"`
	UpdatedBy         string             `json:"updated_by,omitempty"`
	UpdatedAt         time.Time          `json:"updated_at"`
}

type ResourceShareRow struct {
	TenantID     contracts.TenantID `json:"tenant_id"`
	ShareID      string             `json:"share_id"`
	ResourceType string             `json:"resource_type"`
	ResourceID   string             `json:"resource_id"`
	GranteeSub   string             `json:"grantee_sub"`
	AccessLevel  string             `json:"access_level"`
	ExpiresAt    *time.Time         `json:"expires_at,omitempty"`
	GrantedBy    string             `json:"granted_by"`
	Reason       string             `json:"reason,omitempty"`
	CreatedAt    time.Time          `json:"created_at"`
}

var validShareResourceTypes = map[string]struct{}{
	"document":  {},
	"workspace": {},
	"report":    {},
}

func (s *Store) ListOrgUnits(ctx context.Context, tenantID contracts.TenantID) ([]OrgUnitRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []OrgUnitRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, unit_id, name, parent_id, materialized_path, subordinate_access, updated_by, updated_at
			FROM eais_org_units
			WHERE tenant_id = $1
			ORDER BY materialized_path ASC`, string(tenantID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r OrgUnitRow
			if err := rows.Scan(&r.TenantID, &r.UnitID, &r.Name, &r.ParentID, &r.MaterializedPath, &r.SubordinateAccess, &r.UpdatedBy, &r.UpdatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertOrgUnit(ctx context.Context, tenantID contracts.TenantID, u OrgUnitRow) (OrgUnitRow, error) {
	if s == nil || s.pool == nil {
		return OrgUnitRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	unitID := strings.TrimSpace(u.UnitID)
	name := strings.TrimSpace(u.Name)
	if unitID == "" || name == "" {
		return OrgUnitRow{}, contracts.Errorf(contracts.FaultInput, "unit_id và name không được rỗng")
	}
	path, err := policy.NormalizeOrgPath(u.MaterializedPath)
	if err != nil {
		return OrgUnitRow{}, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("materialized_path không hợp lệ: %v", err))
	}
	subRaw := strings.TrimSpace(u.SubordinateAccess)
	if subRaw == "" {
		subRaw = string(policy.AccessRead)
	}
	subLvl, ok := policy.ParseAccessLevel(subRaw)
	if !ok {
		return OrgUnitRow{}, contracts.Errorf(contracts.FaultInput, "subordinate_access không hợp lệ (NONE, READ, EDIT, FULL)")
	}
	var updatedAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_org_units (tenant_id, unit_id, name, parent_id, materialized_path, subordinate_access, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now())
			ON CONFLICT (tenant_id, unit_id) DO UPDATE
			SET name = EXCLUDED.name,
			    parent_id = EXCLUDED.parent_id,
			    materialized_path = EXCLUDED.materialized_path,
			    subordinate_access = EXCLUDED.subordinate_access,
			    updated_by = EXCLUDED.updated_by,
			    updated_at = now()
			RETURNING updated_at`,
			string(tenantID), unitID, name, strings.TrimSpace(u.ParentID), path, string(subLvl), strings.TrimSpace(u.UpdatedBy)).Scan(&updatedAt)
	})
	if err != nil {
		return OrgUnitRow{}, err
	}
	u.TenantID = tenantID
	u.UnitID = unitID
	u.Name = name
	u.MaterializedPath = path
	u.SubordinateAccess = string(subLvl)
	u.UpdatedAt = updatedAt
	return u, nil
}

func (s *Store) DeleteOrgUnit(ctx context.Context, tenantID contracts.TenantID, unitID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	uid := strings.TrimSpace(unitID)
	if uid == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "unit_id không được rỗng")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM eais_org_units WHERE tenant_id = $1 AND unit_id = $2`, string(tenantID), uid)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) ListResourceShares(ctx context.Context, tenantID contracts.TenantID, resourceType, resourceID string) ([]ResourceShareRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []ResourceShareRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, share_id, resource_type, resource_id, grantee_sub, access_level, expires_at, granted_by, reason, created_at
			FROM eais_resource_shares
			WHERE tenant_id = $1
			  AND ($2 = '' OR resource_type = $2)
			  AND ($3 = '' OR resource_id = $3)
			ORDER BY created_at DESC`, string(tenantID), strings.TrimSpace(resourceType), strings.TrimSpace(resourceID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ResourceShareRow
			if err := rows.Scan(&r.TenantID, &r.ShareID, &r.ResourceType, &r.ResourceID, &r.GranteeSub, &r.AccessLevel, &r.ExpiresAt, &r.GrantedBy, &r.Reason, &r.CreatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) ListSharesForGrantee(ctx context.Context, tenantID contracts.TenantID, granteeSub, resourceType, resourceID string) ([]ResourceShareRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []ResourceShareRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, share_id, resource_type, resource_id, grantee_sub, access_level, expires_at, granted_by, reason, created_at
			FROM eais_resource_shares
			WHERE tenant_id = $1
			  AND grantee_sub = $2
			  AND resource_type = $3
			  AND resource_id = $4
			  AND (expires_at IS NULL OR expires_at > now())
			ORDER BY created_at DESC`, string(tenantID), strings.TrimSpace(granteeSub), strings.TrimSpace(resourceType), strings.TrimSpace(resourceID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ResourceShareRow
			if err := rows.Scan(&r.TenantID, &r.ShareID, &r.ResourceType, &r.ResourceID, &r.GranteeSub, &r.AccessLevel, &r.ExpiresAt, &r.GrantedBy, &r.Reason, &r.CreatedAt); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertResourceShare(ctx context.Context, tenantID contracts.TenantID, sh ResourceShareRow) (ResourceShareRow, error) {
	if s == nil || s.pool == nil {
		return ResourceShareRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	rtype := strings.ToLower(strings.TrimSpace(sh.ResourceType))
	if _, ok := validShareResourceTypes[rtype]; !ok {
		return ResourceShareRow{}, contracts.Errorf(contracts.FaultInput, "resource_type không hợp lệ (document, workspace, report)")
	}
	rid := strings.TrimSpace(sh.ResourceID)
	grantee := strings.TrimSpace(sh.GranteeSub)
	grantedBy := strings.TrimSpace(sh.GrantedBy)
	if rid == "" || grantee == "" || grantedBy == "" {
		return ResourceShareRow{}, contracts.Errorf(contracts.FaultInput, "resource_id, grantee_sub và granted_by không được rỗng")
	}
	lvlRaw := strings.TrimSpace(sh.AccessLevel)
	lvl, ok := policy.ParseAccessLevel(lvlRaw)
	if !ok || lvl == policy.AccessNone {
		return ResourceShareRow{}, contracts.Errorf(contracts.FaultInput, "access_level bắt buộc thuộc (READ, EDIT, FULL)")
	}
	shareID := strings.TrimSpace(sh.ShareID)
	if shareID == "" {
		shareID = "shr-" + uuid.NewString()[:12]
	}
	var createdAt time.Time
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_resource_shares (tenant_id, share_id, resource_type, resource_id, grantee_sub, access_level, expires_at, granted_by, reason, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, now())
			ON CONFLICT (tenant_id, share_id) DO UPDATE
			SET access_level = EXCLUDED.access_level,
			    expires_at = EXCLUDED.expires_at,
			    reason = EXCLUDED.reason
			RETURNING created_at`,
			string(tenantID), shareID, rtype, rid, grantee, string(lvl), sh.ExpiresAt, grantedBy, strings.TrimSpace(sh.Reason)).Scan(&createdAt)
	})
	if err != nil {
		return ResourceShareRow{}, err
	}
	sh.TenantID = tenantID
	sh.ShareID = shareID
	sh.ResourceType = rtype
	sh.ResourceID = rid
	sh.GranteeSub = grantee
	sh.AccessLevel = string(lvl)
	sh.GrantedBy = grantedBy
	sh.CreatedAt = createdAt
	return sh, nil
}

func (s *Store) DeleteResourceShare(ctx context.Context, tenantID contracts.TenantID, shareID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	sid := strings.TrimSpace(shareID)
	if sid == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "share_id không được rỗng")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM eais_resource_shares WHERE tenant_id = $1 AND share_id = $2`, string(tenantID), sid)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}
