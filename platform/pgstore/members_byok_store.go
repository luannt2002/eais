package pgstore

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
)

type TenantMemberRow struct {
	TenantID    contracts.TenantID `json:"tenant_id"`
	Subject     string             `json:"sso_sub"`
	WorkspaceID string             `json:"workspace_id"`
	Roles       []string           `json:"roles"`
	EntityScope string             `json:"entity_scope"`
	OrgUnitPath string             `json:"org_unit_path,omitempty"`
	Status      string             `json:"status"`
	UpdatedBy   string             `json:"updated_by,omitempty"`
	UpdatedAt   time.Time          `json:"updated_at"`
}

type BYOKKeyMeta struct {
	Provider    string    `json:"provider"`
	Label       string    `json:"label"`
	Last4       string    `json:"last4"`
	Fingerprint string    `json:"fingerprint"`
	UpdatedBy   string    `json:"updated_by,omitempty"`
	UpdatedAt   time.Time `json:"updated_at"`
}

func (s *Store) ListTenantMembers(ctx context.Context, tenantID contracts.TenantID) ([]TenantMemberRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []TenantMemberRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, sso_sub, workspace_id, roles, entity_scope, org_unit_path, status, updated_by, updated_at
			FROM eais_tenant_members
			WHERE tenant_id = $1
			ORDER BY sso_sub ASC`, string(tenantID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r TenantMemberRow
			var rawRoles []byte
			if err := rows.Scan(&r.TenantID, &r.Subject, &r.WorkspaceID, &rawRoles, &r.EntityScope, &r.OrgUnitPath, &r.Status, &r.UpdatedBy, &r.UpdatedAt); err != nil {
				return err
			}
			_ = json.Unmarshal(rawRoles, &r.Roles)
			if r.Roles == nil {
				r.Roles = []string{}
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertTenantMember(ctx context.Context, tenantID contracts.TenantID, m TenantMemberRow) (TenantMemberRow, error) {
	if s == nil || s.pool == nil {
		return TenantMemberRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	sub := strings.TrimSpace(m.Subject)
	if sub == "" {
		return TenantMemberRow{}, contracts.Errorf(contracts.FaultInput, "sso_sub không được rỗng")
	}
	if len(m.Roles) == 0 {
		return TenantMemberRow{}, contracts.Errorf(contracts.FaultInput, "cần ít nhất 1 vai trò (roles)")
	}
	ws := strings.TrimSpace(m.WorkspaceID)
	if ws == "" {
		ws = "default"
	}
	status := strings.TrimSpace(m.Status)
	switch status {
	case "", "active":
		status = "active"
	case "suspended":
	default:
		return TenantMemberRow{}, contracts.Errorf(contracts.FaultInput, "trạng thái thành viên không hợp lệ (chỉ chấp nhận active hoặc suspended)")
	}
	orgPath := strings.TrimSpace(m.OrgUnitPath)
	if orgPath != "" {
		normPath, perr := policy.NormalizeOrgPath(orgPath)
		if perr != nil {
			return TenantMemberRow{}, contracts.Errorf(contracts.FaultInput, fmt.Sprintf("org_unit_path không hợp lệ: %v", perr))
		}
		orgPath = normPath
	}
	rawRoles, err := json.Marshal(m.Roles)
	if err != nil {
		return TenantMemberRow{}, err
	}
	var updatedAt time.Time
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_tenant_members (tenant_id, sso_sub, workspace_id, roles, entity_scope, org_unit_path, status, updated_by, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, $7, $8, now())
			ON CONFLICT (tenant_id, sso_sub) DO UPDATE
			SET workspace_id = EXCLUDED.workspace_id,
			    roles = EXCLUDED.roles,
			    entity_scope = EXCLUDED.entity_scope,
			    org_unit_path = EXCLUDED.org_unit_path,
			    status = EXCLUDED.status,
			    updated_by = EXCLUDED.updated_by,
			    updated_at = now()
			RETURNING updated_at`,
			string(tenantID), sub, ws, string(rawRoles), strings.TrimSpace(m.EntityScope), orgPath, status, strings.TrimSpace(m.UpdatedBy)).Scan(&updatedAt)
	})
	if err != nil {
		return TenantMemberRow{}, err
	}
	m.TenantID = tenantID
	m.Subject = sub
	m.WorkspaceID = ws
	m.OrgUnitPath = orgPath
	m.Status = status
	m.UpdatedAt = updatedAt
	return m, nil
}

func (s *Store) DeleteTenantMember(ctx context.Context, tenantID contracts.TenantID, subject string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	sub := strings.TrimSpace(subject)
	if sub == "" {
		return 0, contracts.Errorf(contracts.FaultInput, "sso_sub không được rỗng")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM eais_tenant_members WHERE tenant_id = $1 AND sso_sub = $2`, string(tenantID), sub)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) ListBYOKKeys(ctx context.Context, tenantID contracts.TenantID) ([]BYOKKeyMeta, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := []BYOKKeyMeta{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT provider, label, last4, fingerprint, updated_by, updated_at
			FROM eais_byok_keys
			WHERE tenant_id = $1
			ORDER BY provider ASC`, string(tenantID))
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var k BYOKKeyMeta
			if err := rows.Scan(&k.Provider, &k.Label, &k.Last4, &k.Fingerprint, &k.UpdatedBy, &k.UpdatedAt); err != nil {
				return err
			}
			out = append(out, k)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertBYOKKey(ctx context.Context, tenantID contracts.TenantID, provider, label, ciphertext, last4, fingerprint, actor string) (BYOKKeyMeta, error) {
	if s == nil || s.pool == nil {
		return BYOKKeyMeta{}, fmt.Errorf("pgstore: store is not initialized")
	}
	var updatedAt time.Time
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_byok_keys (tenant_id, provider, label, ciphertext, last4, fingerprint, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, now())
			ON CONFLICT (tenant_id, provider) DO UPDATE
			SET label = EXCLUDED.label,
			    ciphertext = EXCLUDED.ciphertext,
			    last4 = EXCLUDED.last4,
			    fingerprint = EXCLUDED.fingerprint,
			    updated_by = EXCLUDED.updated_by,
			    updated_at = now()
			RETURNING updated_at`,
			string(tenantID), provider, label, ciphertext, last4, fingerprint, actor).Scan(&updatedAt)
	})
	if err != nil {
		return BYOKKeyMeta{}, err
	}
	return BYOKKeyMeta{
		Provider:    provider,
		Label:       label,
		Last4:       last4,
		Fingerprint: fingerprint,
		UpdatedBy:   actor,
		UpdatedAt:   updatedAt,
	}, nil
}

func (s *Store) DeleteBYOKKey(ctx context.Context, tenantID contracts.TenantID, provider string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM eais_byok_keys WHERE tenant_id = $1 AND provider = $2`, string(tenantID), provider)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func (s *Store) GetBYOKCiphertext(ctx context.Context, tenantID contracts.TenantID, provider string) (string, bool, error) {
	if s == nil || s.pool == nil {
		return "", false, fmt.Errorf("pgstore: store is not initialized")
	}
	var ct string
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT ciphertext
			FROM eais_byok_keys
			WHERE tenant_id = $1 AND provider = $2`,
			string(tenantID), strings.TrimSpace(provider)).Scan(&ct)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return nil
	})
	return ct, found, err
}
