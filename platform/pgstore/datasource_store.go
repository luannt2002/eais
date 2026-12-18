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

type DataSourceRow struct {
	TenantID        contracts.TenantID `json:"tenant_id"`
	WorkspaceID     string             `json:"workspace_id"`
	AgentID         string             `json:"agent_id"`
	SourceID        string             `json:"source_id"`
	Name            string             `json:"name"`
	SourceType      string             `json:"source_type"`
	Engine          string             `json:"engine,omitempty"`
	Config          map[string]any     `json:"config"`
	EncryptedSecret string             `json:"-"`
	HasSecret       bool               `json:"has_secret"`
	Status          string             `json:"status"`
	CreatedBy       string             `json:"created_by"`
	CreatedAt       time.Time          `json:"created_at"`
	UpdatedAt       time.Time          `json:"updated_at"`
}

func (s *Store) ListAgentDataSources(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) ([]DataSourceRow, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	out := []DataSourceRow{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT tenant_id, workspace_id, agent_id, source_id, name, source_type, engine, config, has_secret, status, created_by, created_at, updated_at
			FROM eais_data_sources
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3
			ORDER BY created_at DESC, source_id ASC`, string(tenantID), wid, aid)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r DataSourceRow
			var rawCfg []byte
			if err := rows.Scan(
				&r.TenantID, &r.WorkspaceID, &r.AgentID, &r.SourceID, &r.Name,
				&r.SourceType, &r.Engine, &rawCfg, &r.HasSecret, &r.Status,
				&r.CreatedBy, &r.CreatedAt, &r.UpdatedAt,
			); err != nil {
				return err
			}
			r.Config = map[string]any{}
			if len(rawCfg) > 0 {
				_ = json.Unmarshal(rawCfg, &r.Config)
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) GetAgentDataSourceSecret(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, sourceID string) (DataSourceRow, bool, error) {
	if s == nil || s.pool == nil {
		return DataSourceRow{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	sid := strings.ToLower(strings.TrimSpace(sourceID))
	var out DataSourceRow
	var rawCfg []byte
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		err := tx.QueryRow(ctx, `
			SELECT tenant_id, workspace_id, agent_id, source_id, name, source_type, engine, config, encrypted_secret, has_secret, status, created_by, created_at, updated_at
			FROM eais_data_sources
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3 AND source_id = $4`,
			string(tenantID), wid, aid, sid).Scan(
			&out.TenantID, &out.WorkspaceID, &out.AgentID, &out.SourceID, &out.Name,
			&out.SourceType, &out.Engine, &rawCfg, &out.EncryptedSecret, &out.HasSecret,
			&out.Status, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt,
		)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil
		}
		if err != nil {
			return err
		}
		out.Config = map[string]any{}
		if len(rawCfg) > 0 {
			_ = json.Unmarshal(rawCfg, &out.Config)
		}
		found = true
		return nil
	})
	return out, found, err
}

func (s *Store) UpsertAgentDataSource(ctx context.Context, tenantID contracts.TenantID, ds DataSourceRow) (DataSourceRow, error) {
	if s == nil || s.pool == nil {
		return DataSourceRow{}, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(ds.WorkspaceID))
	if !isValidWorkspaceSlug(wid) {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "mã workspace không hợp lệ")
	}
	aid := strings.ToLower(strings.TrimSpace(ds.AgentID))
	if !isValidWorkspaceSlug(aid) {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "mã Bot không hợp lệ")
	}
	sid := strings.ToLower(strings.TrimSpace(ds.SourceID))
	if !isValidWorkspaceSlug(sid) {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "mã nguồn dữ liệu (source_id) chỉ được gồm a-z, 0-9, '-', '_' và dài 3-50 ký tự")
	}
	name := strings.TrimSpace(ds.Name)
	if name == "" {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "tên nguồn dữ liệu không được rỗng")
	}
	st, ok := policy.ParseSourceType(ds.SourceType)
	if !ok {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "source_type không hợp lệ (chỉ hỗ trợ file, url, database)")
	}
	status := strings.ToLower(strings.TrimSpace(ds.Status))
	if status == "" {
		status = "active"
	}
	if status != "active" && status != "disabled" {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "trạng thái nguồn dữ liệu phải là active hoặc disabled")
	}
	cfg := ds.Config
	if cfg == nil {
		cfg = map[string]any{}
	}
	rawCfg, err := json.Marshal(cfg)
	if err != nil {
		return DataSourceRow{}, err
	}
	actor := strings.TrimSpace(ds.CreatedBy)
	if actor == "" {
		return DataSourceRow{}, contracts.Errorf(contracts.FaultInput, "created_by không được rỗng")
	}
	engine := strings.ToLower(strings.TrimSpace(ds.Engine))
	enc := strings.TrimSpace(ds.EncryptedSecret)
	hasSecret := enc != ""
	var out DataSourceRow
	err = runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		return tx.QueryRow(ctx, `
			INSERT INTO eais_data_sources
				(tenant_id, workspace_id, agent_id, source_id, name, source_type, engine, config, encrypted_secret, has_secret, status, created_by, updated_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8::jsonb, $9, $10, $11, $12, now())
			ON CONFLICT (tenant_id, workspace_id, agent_id, source_id) DO UPDATE
			SET name = EXCLUDED.name,
			    engine = EXCLUDED.engine,
			    config = EXCLUDED.config,
			    encrypted_secret = CASE WHEN EXCLUDED.encrypted_secret <> '' THEN EXCLUDED.encrypted_secret ELSE eais_data_sources.encrypted_secret END,
			    has_secret = CASE WHEN EXCLUDED.encrypted_secret <> '' THEN true ELSE eais_data_sources.has_secret END,
			    status = EXCLUDED.status,
			    updated_at = now()
			RETURNING tenant_id, workspace_id, agent_id, source_id, name, source_type, engine, has_secret, status, created_by, created_at, updated_at`,
			string(tenantID), wid, aid, sid, name, string(st), engine, string(rawCfg), enc, hasSecret, status, actor).
			Scan(&out.TenantID, &out.WorkspaceID, &out.AgentID, &out.SourceID, &out.Name, &out.SourceType, &out.Engine, &out.HasSecret, &out.Status, &out.CreatedBy, &out.CreatedAt, &out.UpdatedAt)
	})
	if err != nil {
		return DataSourceRow{}, err
	}
	out.Config = cfg
	return out, nil
}

func (s *Store) DeleteAgentDataSource(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, sourceID string) (int64, error) {
	if s == nil || s.pool == nil {
		return 0, fmt.Errorf("pgstore: store is not initialized")
	}
	wid := strings.ToLower(strings.TrimSpace(workspaceID))
	aid := strings.ToLower(strings.TrimSpace(agentID))
	sid := strings.ToLower(strings.TrimSpace(sourceID))
	var n int64
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `
			DELETE FROM eais_data_sources
			WHERE tenant_id = $1 AND workspace_id = $2 AND agent_id = $3 AND source_id = $4`,
			string(tenantID), wid, aid, sid)
		if err != nil {
			return err
		}
		n = tag.RowsAffected()
		return nil
	})
	return n, err
}

func ListTablesFromDSN(ctx context.Context, dsn string) (string, string, []string, error) {
	cfg, err := pgx.ParseConfig(strings.TrimSpace(dsn))
	if err != nil {
		return "", "", nil, contracts.Errorf(contracts.FaultInput, "chuỗi kết nối PostgreSQL không hợp lệ")
	}
	conn, err := connectSafeDSN(ctx, dsn, "agent_source_dsn", true)
	if err != nil {
		return "", "", nil, err
	}
	defer conn.Close(ctx)
	rows, err := conn.Query(ctx, `
		SELECT CASE WHEN table_schema = 'public' THEN table_name ELSE table_schema || '.' || table_name END AS qualified_name
		FROM information_schema.tables
		WHERE table_type IN ('BASE TABLE', 'VIEW')
		  AND table_schema NOT IN ('pg_catalog', 'information_schema')
		ORDER BY qualified_name ASC
		LIMIT 500`)
	if err != nil {
		return "", "", nil, contracts.Label(contracts.Infra("postgres"), err)
	}
	defer rows.Close()
	tables := []string{}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return "", "", nil, err
		}
		tables = append(tables, name)
	}
	if err := rows.Err(); err != nil {
		return "", "", nil, err
	}
	return fmt.Sprintf("%s:%d/%s", cfg.Host, cfg.Port, cfg.Database), cfg.User, tables, nil
}
