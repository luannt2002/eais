package sqlagent

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/toolcalling/catalog"
)

func (s *SQLRepo) ListToolTemplates(ctx context.Context) ([]catalog.Template, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	rows, err := s.db.Pool().Query(ctx, `
		SELECT
			t.name, t.kind, t.description, t.config, t.version, t.updated_at,
			(SELECT COUNT(*)::int FROM eais_tenant_tool_bindings b WHERE b.template_name = t.name)
		FROM eais_tool_templates t
		ORDER BY t.kind, t.name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]catalog.Template, 0)
	for rows.Next() {
		var tpl catalog.Template
		var kind string
		var raw []byte
		var updatedAt time.Time
		if err := rows.Scan(&tpl.Name, &kind, &tpl.Description, &raw, &tpl.Version, &updatedAt, &tpl.Bindings); err != nil {
			return nil, err
		}
		tpl.Kind = catalog.ToolKind(kind)
		tpl.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		_ = json.Unmarshal(raw, &tpl.Config)
		out = append(out, tpl)
	}
	return out, rows.Err()
}

func (s *SQLRepo) GetToolTemplate(ctx context.Context, name string) (catalog.Template, bool, error) {
	if s == nil || !s.db.Ready() {
		return catalog.Template{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var tpl catalog.Template
	var kind string
	var raw []byte
	var updatedAt time.Time
	err := s.db.Pool().QueryRow(ctx, `
		SELECT name, kind, description, config, version, updated_at
		FROM eais_tool_templates WHERE name = $1`, name).Scan(&tpl.Name, &kind, &tpl.Description, &raw, &tpl.Version, &updatedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return catalog.Template{}, false, nil
	}
	if err != nil {
		return catalog.Template{}, false, err
	}
	tpl.Kind = catalog.ToolKind(kind)
	tpl.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	_ = json.Unmarshal(raw, &tpl.Config)
	return tpl, true, nil
}

func (s *SQLRepo) UpsertToolTemplate(ctx context.Context, tpl catalog.Template) (catalog.Template, error) {
	if s == nil || !s.db.Ready() {
		return catalog.Template{}, fmt.Errorf("pgstore: store is not initialized")
	}
	raw, err := json.Marshal(tpl.Config)
	if err != nil {
		return catalog.Template{}, err
	}
	var ver int
	var updatedAt time.Time
	err = s.db.Pool().QueryRow(ctx, `
		INSERT INTO eais_tool_templates (name, kind, description, config, version, updated_at)
		VALUES ($1, $2, $3, $4::jsonb, 1, now())
		ON CONFLICT (name)
		DO UPDATE SET kind = EXCLUDED.kind, description = EXCLUDED.description, config = EXCLUDED.config,
			version = eais_tool_templates.version + 1, updated_at = now()
		RETURNING version, updated_at`,
		tpl.Name, string(tpl.Kind), tpl.Description, string(raw)).Scan(&ver, &updatedAt)
	if err != nil {
		return catalog.Template{}, err
	}
	tpl.Version = ver
	tpl.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
	return tpl, nil
}

func (s *SQLRepo) DeleteToolTemplate(ctx context.Context, name string) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	var cnt int
	if err := s.db.Pool().QueryRow(ctx, `SELECT COUNT(*)::int FROM eais_tenant_tool_bindings WHERE template_name = $1`, name).Scan(&cnt); err != nil {
		return err
	}
	if cnt > 0 {
		return catalog.ErrInUse
	}
	tag, err := s.db.Pool().Exec(ctx, `DELETE FROM eais_tool_templates WHERE name = $1`, name)
	if err != nil {
		return err
	}
	if tag.RowsAffected() == 0 {
		return catalog.ErrNotFound
	}
	return nil
}

func (s *SQLRepo) ListTenantToolBindings(ctx context.Context, tenantID contracts.TenantID) ([]catalog.Binding, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	out := make([]catalog.Binding, 0)
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		rows, qerr := tx.Query(ctx, `
			SELECT b.tool_name, b.template_name, t.kind, b.enabled, b.override_config, b.updated_at
			FROM eais_tenant_tool_bindings b
			JOIN eais_tool_templates t ON t.name = b.template_name
			ORDER BY b.tool_name`)
		if qerr != nil {
			return qerr
		}
		defer rows.Close()
		for rows.Next() {
			var b catalog.Binding
			var kind string
			var raw []byte
			var updatedAt time.Time
			if serr := rows.Scan(&b.ToolName, &b.TemplateName, &kind, &b.Enabled, &raw, &updatedAt); serr != nil {
				return serr
			}
			b.Kind = catalog.ToolKind(kind)
			b.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
			_ = json.Unmarshal(raw, &b.OverrideConfig)
			out = append(out, b)
		}
		return rows.Err()
	})
	return out, err
}

func (s *SQLRepo) UpsertTenantToolBinding(ctx context.Context, tenantID contracts.TenantID, b catalog.Binding) (catalog.Binding, error) {
	if s == nil || !s.db.Ready() {
		return catalog.Binding{}, fmt.Errorf("pgstore: store is not initialized")
	}
	raw, err := json.Marshal(b.OverrideConfig)
	if err != nil {
		return catalog.Binding{}, err
	}
	err = s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		var updatedAt time.Time
		qerr := tx.QueryRow(ctx, `
			INSERT INTO eais_tenant_tool_bindings (tenant_id, tool_name, template_name, override_config, enabled, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, now())
			ON CONFLICT (tenant_id, tool_name)
			DO UPDATE SET template_name = EXCLUDED.template_name, override_config = EXCLUDED.override_config,
				enabled = EXCLUDED.enabled, updated_at = now()
			RETURNING updated_at`,
			string(tenantID), b.ToolName, b.TemplateName, string(raw), b.Enabled).Scan(&updatedAt)
		if qerr != nil {
			return qerr
		}
		b.UpdatedAt = updatedAt.UTC().Format(time.RFC3339)
		return nil
	})
	return b, err
}

func (s *SQLRepo) DeleteTenantToolBinding(ctx context.Context, tenantID contracts.TenantID, toolName string) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		tag, qerr := tx.Exec(ctx, `DELETE FROM eais_tenant_tool_bindings WHERE tenant_id = $1 AND tool_name = $2`, string(tenantID), toolName)
		if qerr != nil {
			return qerr
		}
		if tag.RowsAffected() == 0 {
			return catalog.ErrNotFound
		}
		return nil
	})
}
