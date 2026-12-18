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

type WorkspaceMemberRow struct {
	TenantID    contracts.TenantID `json:"tenant_id"`
	WorkspaceID string             `json:"workspace_id"`
	Subject     string             `json:"sso_sub"`
	Roles       []string           `json:"roles"`
	RoleLevel   int                `json:"role_level"`
	CRUDRights  []string           `json:"crud_rights"`
	EntityScope string             `json:"entity_scope"`
	OrgUnitPath string             `json:"org_unit_path,omitempty"`
	Status      string             `json:"status"`
	UpdatedBy   string             `json:"updated_by,omitempty"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

func (s *Store) ListWorkspaceMembers(ctx context.Context, tenantID contracts.TenantID, workspaceID string) ([]WorkspaceMemberRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []WorkspaceMemberRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, workspace_id, sso_sub, roles, role_level, crud_rights, entity_scope, org_unit_path, status, updated_by, updated_at
			FROM eais_workspace_members
			WHERE tenant_id = $1 AND workspace_id = $2
			ORDER BY role_level DESC, sso_sub ASC`, string(tenantID), strings.TrimSpace(workspaceID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r WorkspaceMemberRow
			var rawRoles, rawCRUD []byte
			if err := rows.Scan(&r.TenantID, &r.WorkspaceID, &r.Subject, &rawRoles, &r.RoleLevel, &rawCRUD, &r.EntityScope, &r.OrgUnitPath, &r.Status, &r.UpdatedBy, &r.UpdatedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(rawRoles, &r.Roles)
			_ = json.Unmarshal(rawCRUD, &r.CRUDRights)
			if r.Roles == nil {
				r.Roles = []string{}
			}
			if r.CRUDRights == nil {
				r.CRUDRights = []string{"read"}
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertWorkspaceMember(ctx context.Context, tenantID contracts.TenantID, workspaceID string, m WorkspaceMemberRow) (WorkspaceMemberRow, error) {
	if s == nil || s.pool == nil {
		return WorkspaceMemberRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	sub := strings.TrimSpace(m.Subject)
	if wid == "" || sub == "" {
		return WorkspaceMemberRow{}, contracts.Errorf(contracts.FaultInput, "workspace_id và sso_sub không được rỗng")
	}
	crudRights, err := policy.ValidateCRUDRights(m.CRUDRights)
	if err != nil {
		return WorkspaceMemberRow{}, contracts.Errorf(contracts.FaultInput, err.Error())
	}
	status := strings.TrimSpace(m.Status)
	switch status {
	case "", "active":
		status = "active"
	case "suspended":
	default:
		return WorkspaceMemberRow{}, contracts.Errorf(contracts.FaultInput, "trạng thái thành viên workspace không hợp lệ (active hoặc suspended)")
	}
	orgPath := strings.TrimSpace(m.OrgUnitPath)
	if orgPath != "" {
		norm, perr := policy.NormalizeOrgPath(orgPath)
		if perr != nil {
			return WorkspaceMemberRow{}, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("org_unit_path không hợp lệ: %v", perr))
		}
		orgPath = norm
	}
	roleLevel := m.RoleLevel
	if roleLevel <= 0 {
		roleLevel = policy.DefaultRoleLevel
	}
	rawRoles, err := json.Marshal(m.Roles)
	if err != nil {
		return WorkspaceMemberRow{}, err
	}
	rawCRUD, err := json.Marshal(crudRights)
	if err != nil {
		return WorkspaceMemberRow{}, err
	}
	var updatedAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_workspace_members (tenant_id, workspace_id, sso_sub, roles, role_level, crud_rights, entity_scope, org_unit_path, status, updated_by, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6::jsonb, $7, $8, $9, $10, now())
			ON CONFLICT (tenant_id, workspace_id, sso_sub) DO UPDATE
			SET roles = EXCLUDED.roles,
			    role_level = EXCLUDED.role_level,
			    crud_rights = EXCLUDED.crud_rights,
			    entity_scope = EXCLUDED.entity_scope,
			    org_unit_path = EXCLUDED.org_unit_path,
			    status = EXCLUDED.status,
			    updated_by = EXCLUDED.updated_by,
			    updated_at = now()
			RETURNING updated_at`,
			string(tenantID), wid, sub, string(rawRoles), roleLevel, string(rawCRUD), strings.TrimSpace(m.EntityScope), orgPath, status, strings.TrimSpace(m.UpdatedBy)).Scan(&updatedAt)
	})
	if err != nil {
		return WorkspaceMemberRow{}, err
	}
	m.TenantID = tenantID
	m.WorkspaceID = wid
	m.Subject = sub
	m.RoleLevel = roleLevel
	m.CRUDRights = crudRights
	m.OrgUnitPath = orgPath
	m.Status = status
	m.UpdatedAt = updatedAt
	return m, nil
}

func (s *Store) DeleteWorkspaceMember(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM eais_workspace_members
			WHERE tenant_id = $1 AND workspace_id = $2 AND sso_sub = $3`,
			string(tenantID), strings.ToLower(strings.TrimSpace(workspaceID)), strings.TrimSpace(subject))
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) GetWorkspaceMember(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string) (WorkspaceMemberRow, bool, error) {
	if s == nil || s.pool == nil {
		return WorkspaceMemberRow{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var (
		r        WorkspaceMemberRow
		rawRoles []byte
		rawCRUD  []byte
		found    bool
	)
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT tenant_id, workspace_id, sso_sub, roles, role_level, crud_rights, entity_scope, org_unit_path, status, updated_by, updated_at
			FROM eais_workspace_members
			WHERE tenant_id = $1 AND workspace_id = $2 AND sso_sub = $3`,
			string(tenantID), strings.ToLower(strings.TrimSpace(workspaceID)), strings.TrimSpace(subject)).
			Scan(&r.TenantID, &r.WorkspaceID, &r.Subject, &rawRoles, &r.RoleLevel, &rawCRUD, &r.EntityScope, &r.OrgUnitPath, &r.Status, &r.UpdatedBy, &r.UpdatedAt)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		_ = json.Unmarshal(rawRoles, &r.Roles)
		_ = json.Unmarshal(rawCRUD, &r.CRUDRights)
		if r.Roles == nil {
			r.Roles = []string{}
		}
		if r.CRUDRights == nil {
			r.CRUDRights = []string{"read"}
		}
		return nil
	})
	return r, found, err
}

func (s *Store) GetWorkspaceStatus(ctx context.Context, tenantID contracts.TenantID, workspaceID string) (string, bool, error) {
	if s == nil || s.pool == nil {
		return "", false, fmt.Errorf("pgstore: store is not initialized")
	}
	var (
		status string
		found  bool
	)
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT status
			FROM eais_workspaces
			WHERE tenant_id = $1 AND workspace_id = $2`,
			string(tenantID), strings.ToLower(strings.TrimSpace(workspaceID))).Scan(&status)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return nil
	})
	return status, found, err
}
