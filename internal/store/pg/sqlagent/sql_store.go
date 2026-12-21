package sqlagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

func normWorkspace(ws contracts.WorkspaceID) string {
	w := strings.TrimSpace(string(ws))
	if w == "" {
		return "default"
	}
	return w
}

func (s *SQLRepo) SaveSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack nl2sql.SQLPack) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	raw, err := json.Marshal(pack)
	if err != nil {
		return err
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *SQLRepo) SaveSQLPackWithTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack nl2sql.SQLPack) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if err := pack.Validate(); err != nil {
		return err
	}
	rawPack, err := json.Marshal(pack)
	if err != nil {
		return err
	}
	wsName := normWorkspace(ws)
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `
			INSERT INTO eais_sql_packs (tenant_id, workspace_id, pack, updated_at)
			VALUES ($1, $2, $3::jsonb, now())
			ON CONFLICT (tenant_id, workspace_id)
			DO UPDATE SET pack = EXCLUDED.pack, updated_at = now()`,
			string(tenantID), wsName, string(rawPack),
		); err != nil {
			return err
		}
		for _, tpl := range pack.SQLTemplates {
			rawTpl, err := json.Marshal(tpl)
			if err != nil {
				return err
			}
			if _, err := tx.Exec(ctx, `
				INSERT INTO eais_sql_templates (tenant_id, workspace_id, template_id, template, updated_at)
				VALUES ($1, $2, $3, $4::jsonb, now())
				ON CONFLICT (tenant_id, workspace_id, template_id)
				DO UPDATE SET template = EXCLUDED.template, updated_at = now()`,
				string(tenantID), wsName, tpl.ID, string(rawTpl),
			); err != nil {
				return err
			}
		}
		return nil
	})
}

func (s *SQLRepo) GetSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) (nl2sql.SQLPack, bool, error) {
	if s == nil || !s.db.Ready() {
		return nl2sql.SQLPack{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var pack nl2sql.SQLPack
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *SQLRepo) SaveSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, tpl nl2sql.SQLReportTemplate) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(tpl.ID) == "" || strings.TrimSpace(tpl.SQLTemplate) == "" {
		return errors.New("sqlguard: template id and sql_template are required")
	}
	raw, err := json.Marshal(tpl)
	if err != nil {
		return err
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *SQLRepo) ListSQLTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	var out []nl2sql.SQLReportTemplate
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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
			var tpl nl2sql.SQLReportTemplate
			if err := json.Unmarshal(raw, &tpl); err != nil {
				return err
			}
			out = append(out, tpl)
		}
		return rows.Err()
	})
	return out, err
}

func (s *SQLRepo) GetSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, id string) (nl2sql.SQLReportTemplate, bool, error) {
	if s == nil || !s.db.Ready() {
		return nl2sql.SQLReportTemplate{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var tpl nl2sql.SQLReportTemplate
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *SQLRepo) SaveSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, st nl2sql.SQLSessionState) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(st.SessionID) == "" {
		return nil
	}
	raw, err := json.Marshal(st)
	if err != nil {
		return err
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *SQLRepo) GetSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, sessionID string) (nl2sql.SQLSessionState, bool, error) {
	if s == nil || !s.db.Ready() {
		return nl2sql.SQLSessionState{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var st nl2sql.SQLSessionState
	var found bool
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func ExecApprovedWriteSQL(ctx context.Context, envName, rawSQL string, allowedTables []string, args ...any) (int64, error) {
	if err := sqlguard.ValidateApprovedWriteSQL(rawSQL, allowedTables...); err != nil {
		return 0, err
	}
	conn, err := pgtx.ConnectSafeFromEnv(ctx, envName, false)
	if err != nil {
		return 0, err
	}
	defer conn.Close(ctx)
	return execApprovedWriteWithConn(ctx, conn, rawSQL, args...)
}

func ExecApprovedWriteSQLFromDSN(ctx context.Context, directDSN, rawSQL string, allowedTables []string, args ...any) (int64, error) {
	if err := sqlguard.ValidateApprovedWriteSQL(rawSQL, allowedTables...); err != nil {
		return 0, err
	}
	conn, err := pgtx.ConnectSafeDSN(ctx, directDSN, "vault_dsn", false)
	if err != nil {
		return 0, err
	}
	defer conn.Close(ctx)
	return execApprovedWriteWithConn(ctx, conn, rawSQL, args...)
}

func execApprovedWriteWithConn(ctx context.Context, conn *pgx.Conn, rawSQL string, args ...any) (int64, error) {
	var affected int64
	err := pgx.BeginTxFunc(ctx, conn, pgx.TxOptions{}, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, rawSQL, args...)
		if err != nil {
			return err
		}
		affected = tag.RowsAffected()
		return nil
	})
	return affected, err
}
