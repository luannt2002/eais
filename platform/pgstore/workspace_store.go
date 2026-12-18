package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

func isValidWorkspaceSlug(s string) bool {
	if len(s) < 3 || len(s) > 50 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isAlnum := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9')
		if i == 0 || i == len(s)-1 {
			if !isAlnum {
				return false
			}
			continue
		}
		if !isAlnum && c != '-' && c != '_' {
			return false
		}
	}
	return true
}

type WorkspaceRow struct {
	TenantID       contracts.TenantID `json:"tenant_id"`
	WorkspaceID    string             `json:"workspace_id"`
	Name           string             `json:"name"`
	Description    string             `json:"description,omitempty"`
	OwnerOrgPath   string             `json:"owner_org_path,omitempty"`
	OwnerRoleLevel int                `json:"owner_role_level"`
	CreatorRoles   []string           `json:"-"`
	Status         string             `json:"status"`
	CreatedBy      string             `json:"created_by,omitempty"`
	GrantedBy      string             `json:"granted_by,omitempty"`
	CreatedAt      time.Time          `json:"created_at"`
	UpdatedAt      time.Time          `json:"updated_at"`
}

func (s *Store) LookupMemberOrgPath(ctx context.Context, tenantID contracts.TenantID, subject string) (string, error) {
	if s == nil || s.pool == nil {
		return "", nil
	}
	sub := strings.TrimSpace(subject)
	if sub == "" {
		return "", nil
	}
	var path string
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT org_unit_path
			FROM eais_tenant_members
			WHERE tenant_id = $1 AND sso_sub = $2`, string(tenantID), sub).Scan(&path)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		return err
	})
	return strings.TrimSpace(path), err
}

func (s *Store) ListVisibleWorkspaces(ctx context.Context, tenantID contracts.TenantID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) ([]WorkspaceRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	sub := strings.TrimSpace(subject)
	orgPath := strings.TrimSpace(actorOrgPath)
	out := []WorkspaceRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT
				w.tenant_id, w.workspace_id, w.name, w.description, w.owner_org_path,
				w.owner_role_level, w.status, w.created_by, w.created_at, w.updated_at,
				CASE
					WHEN $2 = true THEN 'SCOPE_ALL'
					WHEN w.created_by = $3 THEN 'OWNER'
					WHEN EXISTS (
						SELECT 1 FROM eais_workspace_members wm
						WHERE wm.tenant_id = w.tenant_id AND wm.workspace_id = w.workspace_id
						  AND wm.sso_sub = $3 AND wm.status = 'active'
					) THEN 'WORKSPACE_MEMBER'
					WHEN $5 > w.owner_role_level THEN 'ROLE_LEVEL_HIERARCHY'
					WHEN $4 <> '' AND w.owner_org_path <> ''
					  AND length(w.owner_org_path) > length($4)
					  AND w.owner_org_path LIKE $4 || '%' THEN 'ORG_HIERARCHY'
					ELSE 'MANUAL_SHARE'
				END AS granted_by
			FROM eais_workspaces w
			WHERE w.tenant_id = $1
			  AND (
				$2 = true
				OR w.created_by = $3
				OR EXISTS (
					SELECT 1 FROM eais_workspace_members wm
					WHERE wm.tenant_id = w.tenant_id AND wm.workspace_id = w.workspace_id
					  AND wm.sso_sub = $3 AND wm.status = 'active'
				)
				OR $5 > w.owner_role_level
				OR (
					$4 <> '' AND w.owner_org_path <> ''
					AND length(w.owner_org_path) > length($4)
					AND w.owner_org_path LIKE $4 || '%'
				)
				OR EXISTS (
					SELECT 1 FROM eais_resource_shares rs
					WHERE rs.tenant_id = w.tenant_id AND rs.resource_type = 'workspace'
					  AND rs.resource_id = w.workspace_id AND rs.grantee_sub = $3
					  AND (rs.expires_at IS NULL OR rs.expires_at > now())
				)
			  )
			ORDER BY w.workspace_id ASC`, string(tenantID), fullScope, sub, orgPath, actorRoleLevel)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r WorkspaceRow
			if err := rows.Scan(&r.TenantID, &r.WorkspaceID, &r.Name, &r.Description, &r.OwnerOrgPath, &r.OwnerRoleLevel, &r.Status, &r.CreatedBy, &r.CreatedAt, &r.UpdatedAt, &r.GrantedBy); err != nil {
				return err
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertWorkspace(ctx context.Context, tenantID contracts.TenantID, w WorkspaceRow) (WorkspaceRow, error) {
	if s == nil || s.pool == nil {
		return WorkspaceRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(w.WorkspaceID))
	if !isValidWorkspaceSlug(wid) {
		return WorkspaceRow{}, contracts.Errorf(contracts.FaultInput, "workspace_id phải gồm chữ thường, số, gạch ngang hoặc gạch dưới (3-50 ký tự)")
	}
	name := strings.TrimSpace(w.Name)
	if name == "" {
		return WorkspaceRow{}, contracts.Errorf(contracts.FaultInput, "tên workspace không được rỗng")
	}
	status := strings.TrimSpace(w.Status)
	switch status {
	case "", "active":
		status = "active"
	case "archived":
	default:
		return WorkspaceRow{}, contracts.Errorf(contracts.FaultInput, "trạng thái workspace không hợp lệ (chỉ chấp nhận active hoặc archived)")
	}
	orgPath := strings.TrimSpace(w.OwnerOrgPath)
	if orgPath != "" {
		norm, err := policy.NormalizeOrgPath(orgPath)
		if err != nil {
			return WorkspaceRow{}, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("owner_org_path không hợp lệ: %v", err))
		}
		orgPath = norm
	}
	ownerLevel := w.OwnerRoleLevel
	if ownerLevel <= 0 {
		ownerLevel = policy.DefaultRoleLevel
	}
	createdBy := strings.TrimSpace(w.CreatedBy)
	if createdBy == "" {
		createdBy = "system"
	}
	creatorRoles := w.CreatorRoles
	if creatorRoles == nil {
		creatorRoles = []string{}
	}
	rawCreatorRoles, err := json.Marshal(creatorRoles)
	if err != nil {
		return WorkspaceRow{}, err
	}
	var createdAt, updatedAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `
			INSERT INTO eais_workspaces (tenant_id, workspace_id, name, description, owner_org_path, owner_role_level, status, created_by, created_at, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, now(), now())
			ON CONFLICT (tenant_id, workspace_id) DO UPDATE
			SET name = EXCLUDED.name,
			    description = EXCLUDED.description,
			    owner_org_path = EXCLUDED.owner_org_path,
			    status = EXCLUDED.status,
			    updated_at = now()
			RETURNING created_at, updated_at`,
			string(tenantID), wid, name, strings.TrimSpace(w.Description), orgPath, ownerLevel, status, createdBy).Scan(&createdAt, &updatedAt); err != nil {
			return err
		}
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_workspace_members (tenant_id, workspace_id, sso_sub, roles, role_level, crud_rights, entity_scope, org_unit_path, status, updated_by, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, '["create","read","update","delete","export"]'::jsonb, '*', $6, 'active', $3, now())
			ON CONFLICT (tenant_id, workspace_id, sso_sub) DO NOTHING`,
			string(tenantID), wid, createdBy, string(rawCreatorRoles), ownerLevel, orgPath)
		return err
	})
	if err != nil {
		return WorkspaceRow{}, err
	}
	w.TenantID = tenantID
	w.WorkspaceID = wid
	w.Name = name
	w.OwnerOrgPath = orgPath
	w.OwnerRoleLevel = ownerLevel
	w.Status = status
	w.CreatedBy = createdBy
	w.CreatedAt = createdAt
	w.UpdatedAt = updatedAt
	return w, nil
}

func (s *Store) DeleteWorkspace(ctx context.Context, tenantID contracts.TenantID, workspaceID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	if wid == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "workspace_id không được rỗng")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM eais_workspaces WHERE tenant_id = $1 AND workspace_id = $2`, string(tenantID), wid)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) CanAccessWorkspace(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) (bool, error) {
	if s == nil || s.pool == nil {
		return false, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	if wid == "" || !isValidWorkspaceSlug(wid) {
		return false, nil
	}
	sub := strings.TrimSpace(subject)
	orgPath := strings.TrimSpace(actorOrgPath)
	var allowed bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			WITH actor AS (
				SELECT CASE
					WHEN $5 <> '' THEN $5
					ELSE COALESCE((
						SELECT org_unit_path FROM eais_tenant_members
						WHERE tenant_id = $1 AND sso_sub = $4
						LIMIT 1
					), '')
				END AS org_path
			)
			SELECT EXISTS (
				SELECT 1 FROM eais_workspaces w, actor a
				WHERE w.tenant_id = $1 AND w.workspace_id = $2
				  AND (
					$3 = true
					OR w.created_by = $4
					OR EXISTS (
						SELECT 1 FROM eais_workspace_members wm
						WHERE wm.tenant_id = w.tenant_id AND wm.workspace_id = w.workspace_id
						  AND wm.sso_sub = $4 AND wm.status = 'active'
					)
					OR $6 > w.owner_role_level
					OR (
						a.org_path <> '' AND w.owner_org_path <> ''
						AND length(w.owner_org_path) > length(a.org_path)
						AND w.owner_org_path LIKE a.org_path || '%'
					)
					OR EXISTS (
						SELECT 1 FROM eais_resource_shares rs
						WHERE rs.tenant_id = w.tenant_id AND rs.resource_type = 'workspace'
						  AND rs.resource_id = w.workspace_id AND rs.grantee_sub = $4
						  AND (rs.expires_at IS NULL OR rs.expires_at > now())
					)
				  )
			)`, string(tenantID), wid, fullScope, sub, orgPath, actorRoleLevel).Scan(&allowed)
	})
	return allowed, err
}
