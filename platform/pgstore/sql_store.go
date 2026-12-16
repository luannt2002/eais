package pgstore

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
)

func normWorkspace(ws contracts.WorkspaceID) string {
	w := strings.TrimSpace(string(ws))
	if w == "" {
		return "default"
	}
	return w
}

func (s *Store) SaveSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack sqlguard.SQLPack) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	raw, err := json.Marshal(pack)
	if err != nil {
		return err
	}
	return runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sql_packs (tenant_id, workspace_id, pack, updated_at)
			VALUES ($1, $2, $3::jsonb, now())
			ON CONFLICT (tenant_id, workspace_id)
			DO UPDATE SET pack = EXCLUDED.pack, updated_at = now()`,
			string(tenantID), normWorkspace(ws), string(raw),
		)
		return err
	})
}

func (s *Store) GetSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) (sqlguard.SQLPack, bool, error) {
	if s == nil || s.pool == nil {
		return sqlguard.SQLPack{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var pack sqlguard.SQLPack
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT pack FROM eais_sql_packs WHERE tenant_id = $1 AND workspace_id = $2`,
			string(tenantID), normWorkspace(ws),
		).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return json.Unmarshal(raw, &pack)
	})
	return pack, found, err
}

func (s *Store) SaveSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, tpl sqlguard.SQLReportTemplate) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(tpl.ID) == "" || strings.TrimSpace(tpl.SQLTemplate) == "" {
		return errors.New("sqlguard: template id and sql_template are required")
	}
	raw, err := json.Marshal(tpl)
	if err != nil {
		return err
	}
	return runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sql_templates (tenant_id, workspace_id, template_id, template, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, now())
			ON CONFLICT (tenant_id, workspace_id, template_id)
			DO UPDATE SET template = EXCLUDED.template, updated_at = now()`,
			string(tenantID), normWorkspace(ws), tpl.ID, string(raw),
		)
		return err
	})
}

func (s *Store) ListSQLTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) ([]sqlguard.SQLReportTemplate, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	var out []sqlguard.SQLReportTemplate
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT template FROM eais_sql_templates WHERE tenant_id = $1 AND workspace_id = $2 ORDER BY template_id`,
			string(tenantID), normWorkspace(ws),
		)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var raw []byte
			if err := rows.Scan(&raw); err != nil {
				return err
			}
			var tpl sqlguard.SQLReportTemplate
			if err := json.Unmarshal(raw, &tpl); err != nil {
				return err
			}
			out = append(out, tpl)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) GetSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, id string) (sqlguard.SQLReportTemplate, bool, error) {
	if s == nil || s.pool == nil {
		return sqlguard.SQLReportTemplate{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var tpl sqlguard.SQLReportTemplate
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT template FROM eais_sql_templates WHERE tenant_id = $1 AND workspace_id = $2 AND template_id = $3`,
			string(tenantID), normWorkspace(ws), id,
		).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return json.Unmarshal(raw, &tpl)
	})
	return tpl, found, err
}

func (s *Store) SaveSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, st sqlguard.SQLSessionState) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(st.SessionID) == "" {
		return nil
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sql_sessions (tenant_id, workspace_id, session_id, state, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, now())
			ON CONFLICT (tenant_id, workspace_id, session_id)
			DO UPDATE SET state = EXCLUDED.state, updated_at = now()`,
			string(tenantID), normWorkspace(ws), st.SessionID, string(raw),
		)
		return err
	})
}

func (s *Store) GetSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, sessionID string) (sqlguard.SQLSessionState, bool, error) {
	if s == nil || s.pool == nil {
		return sqlguard.SQLSessionState{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var st sqlguard.SQLSessionState
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT state FROM eais_sql_sessions WHERE tenant_id = $1 AND workspace_id = $2 AND session_id = $3`,
			string(tenantID), normWorkspace(ws), sessionID,
		).Scan(&raw)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		found = true
		return json.Unmarshal(raw, &st)
	})
	return st, found, err
}
