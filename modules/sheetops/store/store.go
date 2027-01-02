package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
)

type AssetRow struct {
	TenantID     string          `json:"tenant_id"`
	AssetKind    string          `json:"asset_kind"`
	AssetName    string          `json:"asset_name"`
	ContentJSON  json.RawMessage `json:"content_json,omitempty"`
	ContentBytes []byte          `json:"-"`
	UpdatedBy    string          `json:"updated_by,omitempty"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type RunRow struct {
	ID           string          `json:"id"`
	TenantID     string          `json:"tenant_id,omitempty"`
	UserID       string          `json:"user_id,omitempty"`
	Action       string          `json:"action"`
	SourceName   string          `json:"source_name,omitempty"`
	FileSHA256   string          `json:"file_sha256,omitempty"`
	OK           bool            `json:"ok"`
	ErrorCount   int             `json:"error_count"`
	WarningCount int             `json:"warning_count"`
	SummaryJSON  json.RawMessage `json:"summary_json,omitempty"`
	Status       string          `json:"status"`
	CreatedAt    time.Time       `json:"created_at"`
}

type ScenarioRow struct {
	ID          string          `json:"id"`
	TenantID    string          `json:"tenant_id,omitempty"`
	Label       string          `json:"label"`
	Mode        string          `json:"mode"`
	PayloadJSON json.RawMessage `json:"payload_json"`
	ResultJSON  json.RawMessage `json:"result_json,omitempty"`
	Status      string          `json:"status"`
	UpdatedBy   string          `json:"updated_by,omitempty"`
	UpdatedAt   time.Time       `json:"updated_at"`
}

type Store struct {
	db module.TenantTxRunner
}

func New(db module.TenantTxRunner) *Store {
	return &Store{db: db}
}

func (s *Store) Ready() bool {
	return s != nil && s.db != nil && s.db.Ready()
}

func isNoRows(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, sql.ErrNoRows) || strings.Contains(err.Error(), "no rows in result set")
}

func (s *Store) ListAssetNames(ctx context.Context, tenantID contracts.TenantID, kind string) ([]string, error) {
	if !s.Ready() {
		return nil, fmt.Errorf("sheetops store: not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	var out []string
	err := s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		rows, err := tx.Query(ctx, `
			SELECT asset_name
			FROM eais_sheetops_assets
			WHERE tenant_id = $1 AND asset_kind = $2
			ORDER BY asset_name ASC`, string(tenantID), k)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var name string
			if err := rows.Scan(&name); err != nil {
				return err
			}
			out = append(out, name)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) GetAsset(ctx context.Context, tenantID contracts.TenantID, kind, name string) (AssetRow, bool, error) {
	if !s.Ready() {
		return AssetRow{}, false, fmt.Errorf("sheetops store: not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	n := strings.TrimSpace(name)
	var out AssetRow
	found := false
	err := s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		var rawJSON []byte
		err := tx.QueryRow(ctx, `
			SELECT tenant_id, asset_kind, asset_name, content_json, content_bytes, updated_by, updated_at
			FROM eais_sheetops_assets
			WHERE tenant_id = $1 AND asset_kind = $2 AND asset_name = $3`,
			string(tenantID), k, n,
		).Scan(&out.TenantID, &out.AssetKind, &out.AssetName, &rawJSON, &out.ContentBytes, &out.UpdatedBy, &out.UpdatedAt)
		if isNoRows(err) {
			return nil
		}
		if err != nil {
			return err
		}
		if len(rawJSON) > 0 {
			out.ContentJSON = rawJSON
		}
		found = true
		return nil
	})
	return out, found, err
}

func (s *Store) UpsertAsset(ctx context.Context, tenantID contracts.TenantID, row AssetRow) error {
	if !s.Ready() {
		return fmt.Errorf("sheetops store: not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(row.AssetKind))
	n := strings.TrimSpace(row.AssetName)
	if k == "" || n == "" {
		return fmt.Errorf("sheetops store: asset_kind and asset_name are required")
	}
	var jsonArg any
	if len(row.ContentJSON) > 0 {
		jsonArg = string(row.ContentJSON)
	}
	var bytesArg any
	if len(row.ContentBytes) > 0 {
		bytesArg = row.ContentBytes
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sheetops_assets (tenant_id, asset_kind, asset_name, content_json, content_bytes, updated_by, updated_at)
			VALUES ($1, $2, $3, $4::jsonb, $5, $6, now())
			ON CONFLICT (tenant_id, asset_kind, asset_name)
			DO UPDATE SET
				content_json = EXCLUDED.content_json,
				content_bytes = EXCLUDED.content_bytes,
				updated_by = EXCLUDED.updated_by,
				updated_at = now()`,
			string(tenantID), k, n, jsonArg, bytesArg, strings.TrimSpace(row.UpdatedBy),
		)
		return err
	})
}

func (s *Store) DeleteAsset(ctx context.Context, tenantID contracts.TenantID, kind, name string) error {
	if !s.Ready() {
		return fmt.Errorf("sheetops store: not initialized")
	}
	k := strings.ToLower(strings.TrimSpace(kind))
	n := strings.TrimSpace(name)
	return s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM eais_sheetops_assets
			WHERE tenant_id = $1 AND asset_kind = $2 AND asset_name = $3`,
			string(tenantID), k, n,
		)
		return err
	})
}

func (s *Store) RecordRun(ctx context.Context, tenantID contracts.TenantID, row RunRow) error {
	if !s.Ready() {
		return fmt.Errorf("sheetops store: not initialized")
	}
	status := strings.TrimSpace(row.Status)
	if status == "" {
		if row.OK {
			status = "done"
		} else {
			status = "waiting_fix"
		}
	}
	var sumArg any
	if len(row.SummaryJSON) > 0 {
		sumArg = string(row.SummaryJSON)
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sheetops_runs (id, tenant_id, user_id, action, source_name, file_sha256, ok, error_count, warning_count, summary_json, status, created_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10::jsonb, $11, now())
			ON CONFLICT (tenant_id, id)
			DO UPDATE SET
				ok = EXCLUDED.ok,
				error_count = EXCLUDED.error_count,
				warning_count = EXCLUDED.warning_count,
				summary_json = EXCLUDED.summary_json,
				status = EXCLUDED.status`,
			strings.TrimSpace(row.ID), string(tenantID), strings.TrimSpace(row.UserID),
			strings.TrimSpace(row.Action), strings.TrimSpace(row.SourceName), strings.TrimSpace(row.FileSHA256),
			row.OK, row.ErrorCount, row.WarningCount, sumArg, status,
		)
		return err
	})
}

func (s *Store) ListRuns(ctx context.Context, tenantID contracts.TenantID, limit int) ([]RunRow, error) {
	if !s.Ready() {
		return nil, fmt.Errorf("sheetops store: not initialized")
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	out := make([]RunRow, 0)
	err := s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, user_id, action, source_name, file_sha256, ok, error_count, warning_count, summary_json, status, created_at
			FROM eais_sheetops_runs
			WHERE tenant_id = $1
			ORDER BY created_at DESC
			LIMIT $2`, string(tenantID), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r RunRow
			var rawJSON []byte
			if err := rows.Scan(&r.ID, &r.TenantID, &r.UserID, &r.Action, &r.SourceName, &r.FileSHA256, &r.OK, &r.ErrorCount, &r.WarningCount, &rawJSON, &r.Status, &r.CreatedAt); err != nil {
				return err
			}
			if len(rawJSON) > 0 {
				r.SummaryJSON = rawJSON
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) ListScenarios(ctx context.Context, tenantID contracts.TenantID, limit int) ([]ScenarioRow, error) {
	if !s.Ready() {
		return nil, fmt.Errorf("sheetops store: not initialized")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	out := make([]ScenarioRow, 0)
	err := s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		rows, err := tx.Query(ctx, `
			SELECT id, tenant_id, label, mode, payload_json, result_json, status, updated_by, updated_at
			FROM eais_sheetops_scenarios
			WHERE tenant_id = $1
			ORDER BY updated_at DESC
			LIMIT $2`, string(tenantID), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r ScenarioRow
			var pJSON, resJSON []byte
			if err := rows.Scan(&r.ID, &r.TenantID, &r.Label, &r.Mode, &pJSON, &resJSON, &r.Status, &r.UpdatedBy, &r.UpdatedAt); err != nil {
				return err
			}
			r.PayloadJSON = pJSON
			r.ResultJSON = resJSON
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) UpsertScenario(ctx context.Context, tenantID contracts.TenantID, row ScenarioRow) error {
	if !s.Ready() {
		return fmt.Errorf("sheetops store: not initialized")
	}
	status := strings.TrimSpace(row.Status)
	if status == "" {
		status = "draft"
	}
	payloadJSON := strings.TrimSpace(string(row.PayloadJSON))
	if payloadJSON == "" {
		payloadJSON = "{}"
	}
	resultJSON := strings.TrimSpace(string(row.ResultJSON))
	if resultJSON == "" {
		resultJSON = "{}"
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_sheetops_scenarios (id, tenant_id, label, mode, payload_json, result_json, status, updated_by, updated_at)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6::jsonb, $7, $8, now())
			ON CONFLICT (tenant_id, id)
			DO UPDATE SET
				label = EXCLUDED.label,
				mode = EXCLUDED.mode,
				payload_json = EXCLUDED.payload_json,
				result_json = EXCLUDED.result_json,
				status = EXCLUDED.status,
				updated_by = EXCLUDED.updated_by,
				updated_at = now()`,
			strings.TrimSpace(row.ID), string(tenantID), strings.TrimSpace(row.Label),
			strings.TrimSpace(row.Mode), payloadJSON, resultJSON,
			status, strings.TrimSpace(row.UpdatedBy),
		)
		return err
	})
}

func (s *Store) DeleteScenario(ctx context.Context, tenantID contracts.TenantID, id string) error {
	if !s.Ready() {
		return fmt.Errorf("sheetops store: not initialized")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx module.TenantTx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM eais_sheetops_scenarios
			WHERE tenant_id = $1 AND id = $2`,
			string(tenantID), strings.TrimSpace(id),
		)
		return err
	})
}
