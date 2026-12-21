package auth

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
)

const DefaultTablePrefix = "eais_"

func (s *AuthRepo) TablePrefix() string {
	if s != nil && s.tablePrefix != "" {
		return s.tablePrefix
	}
	if p := strings.TrimSpace(os.Getenv("EAIS_TABLE_PREFIX")); p != "" && validTablePrefix(p) {
		return p
	}
	return DefaultTablePrefix
}

func (s *AuthRepo) SetTablePrefix(prefix string) error {
	if !validTablePrefix(prefix) {
		return contracts.Errorf(contracts.FaultInput, fmt.Sprintf("invalid table prefix %q: allowed [a-z0-9_]", prefix))
	}
	s.tablePrefix = prefix
	return nil
}

func validTablePrefix(p string) bool {
	if p == "" {
		return false
	}
	for i := 0; i < len(p); i++ {
		c := p[i]
		isLower := c >= 'a' && c <= 'z'
		isDigit := c >= '0' && c <= '9'
		if !isLower && !isDigit && c != '_' {
			return false
		}
	}
	return true
}

func (s *AuthRepo) tenantsTable() string     { return s.TablePrefix() + "tenants" }
func (s *AuthRepo) membersTable() string     { return s.TablePrefix() + "tenant_members" }
func (s *AuthRepo) delegationsTable() string { return s.TablePrefix() + "delegations" }
func (s *AuthRepo) auditLogsTable() string   { return s.TablePrefix() + "audit_logs" }

var (
	_ auth.MemberLookup    = (*AuthRepo)(nil)
	_ auth.MemberLister    = (*AuthRepo)(nil)
	_ auth.DelegationStore = (*AuthRepo)(nil)
)

func (s *AuthRepo) LookupMember(ctx context.Context, subject string, tenantHint contracts.TenantID) (auth.MemberRecord, bool, error) {
	sub := strings.TrimSpace(subject)
	if sub == "" {
		return auth.MemberRecord{}, false, nil
	}
	var hintArg any
	if h := strings.TrimSpace(string(tenantHint)); h != "" {
		hintArg = h
	}
	var (
		rec      auth.MemberRecord
		status   string
		rolesRaw []byte
	)
	err := s.db.Pool().QueryRow(ctx, `
		SELECT tenant_id, workspace_id, sso_sub, roles, entity_scope, status
		FROM public.eais_lookup_member($1, $2)
	`, sub, hintArg).Scan(
		&rec.TenantID, &rec.WorkspaceID, &rec.Subject, &rolesRaw, &rec.EntityScope, &status,
	)
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.MemberRecord{}, false, nil
	}
	if err != nil {
		if pgtx.SQLState(err) == "P0001" && strings.Contains(err.Error(), "ambiguous_tenant") {
			return auth.MemberRecord{}, false, contracts.Errorf(contracts.FaultPolicy, "tài khoản thuộc nhiều tenant, cần chỉ định tenant_hint")
		}
		return auth.MemberRecord{}, false, pgtx.ClassifyPGError(err)
	}
	if len(rolesRaw) > 0 {
		if err := json.Unmarshal(rolesRaw, &rec.Roles); err != nil {
			return auth.MemberRecord{}, false, contracts.Label(contracts.FaultCode, err)
		}
	}
	rec.Active = status == "active"
	return rec, true, nil
}

func (s *AuthRepo) ListMemberships(ctx context.Context, subject string) ([]auth.MemberRecord, error) {
	sub := strings.TrimSpace(subject)
	if sub == "" {
		return nil, nil
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT tenant_id, workspace_id, sso_sub, roles, entity_scope, status
		FROM public.eais_list_memberships($1)
	`, sub)
	if err != nil {
		return nil, pgtx.ClassifyPGError(err)
	}
	defer rows.Close()
	var out []auth.MemberRecord
	for rows.Next() {
		var (
			rec      auth.MemberRecord
			status   string
			rolesRaw []byte
		)
		if err := rows.Scan(&rec.TenantID, &rec.WorkspaceID, &rec.Subject, &rolesRaw, &rec.EntityScope, &status); err != nil {
			return nil, pgtx.ClassifyPGError(err)
		}
		if len(rolesRaw) > 0 {
			if err := json.Unmarshal(rolesRaw, &rec.Roles); err != nil {
				return nil, contracts.Label(contracts.FaultCode, err)
			}
		}
		rec.Active = status == "active"
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, pgtx.ClassifyPGError(err)
	}
	return out, nil
}

func (s *AuthRepo) TenantActive(ctx context.Context, tenantID contracts.TenantID) (bool, error) {
	if tenantID == "" {
		return false, nil
	}
	var status string
	err := s.db.InTenant(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT status FROM %s WHERE tenant_id = $1
		`, s.tenantsTable()), string(tenantID)).Scan(&status)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	return status == "active", nil
}

func (s *AuthRepo) SaveDelegation(ctx context.Context, rec auth.DelegationRecord) error {
	scopesJSON, err := json.Marshal(rec.Scopes)
	if err != nil {
		return contracts.Label(contracts.FaultCode, err)
	}
	return s.db.InTenant(ctx, rec.TenantID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s (delegation_id, tenant_id, subject_sub, agent_id, scopes, issued_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, s.delegationsTable()),
			rec.ID, string(rec.TenantID), rec.Subject, rec.AgentID, scopesJSON, rec.IssuedAt.UTC(), rec.ExpiresAt.UTC(),
		)
		return execErr
	})
}

func (s *AuthRepo) GetDelegation(ctx context.Context, delegationID string) (auth.DelegationRecord, error) {
	tenantID, ok := contracts.TenantFrom(ctx)
	if !ok || tenantID == "" {
		return auth.DelegationRecord{}, contracts.Errorf(contracts.FaultPolicy, "thiếu ngữ cảnh tenant khi tra cứu ủy quyền")
	}
	var (
		rec       auth.DelegationRecord
		scopesRaw []byte
		revokedAt *time.Time
	)
	err := s.db.InTenant(ctx, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, fmt.Sprintf(`
			SELECT delegation_id, tenant_id, subject_sub, agent_id, scopes, issued_at, expires_at, revoked_at
			FROM %s
			WHERE delegation_id = $1
		`, s.delegationsTable()), delegationID).Scan(
			&rec.ID, &rec.TenantID, &rec.Subject, &rec.AgentID, &scopesRaw, &rec.IssuedAt, &rec.ExpiresAt, &revokedAt,
		)
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return auth.DelegationRecord{}, auth.ErrUnauthenticated
	}
	if err != nil {
		return auth.DelegationRecord{}, err
	}
	if len(scopesRaw) > 0 {
		if err := json.Unmarshal(scopesRaw, &rec.Scopes); err != nil {
			return auth.DelegationRecord{}, contracts.Label(contracts.FaultCode, err)
		}
	}
	if revokedAt != nil {
		rec.RevokedAt = *revokedAt
	}
	return rec, nil
}

func (s *AuthRepo) RevokeDelegation(ctx context.Context, tenantID contracts.TenantID, delegationID string) error {
	return s.db.InTenant(ctx, tenantID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, fmt.Sprintf(`
			UPDATE %s SET revoked_at = now()
			WHERE delegation_id = $1 AND tenant_id = $2 AND revoked_at IS NULL
		`, s.delegationsTable()), delegationID, string(tenantID))
		return execErr
	})
}

func (s *AuthRepo) RecordAudit(ctx context.Context, ev auth.AuditEvent) error {
	return s.db.InTenant(ctx, ev.TenantID, func(tx pgx.Tx) error {
		_, execErr := tx.Exec(ctx, fmt.Sprintf(`
			INSERT INTO %s (id, tenant_id, actor_id, actor_kind, action, target, reason)
			VALUES ($1, $2, $3, $4, $5, $6, $7)
		`, s.auditLogsTable()),
			uuid.NewString(), string(ev.TenantID), ev.ActorID, ev.ActorKind, ev.Action, ev.Target, ev.Reason,
		)
		return execErr
	})
}
