package org

import (
	"context"
	"fmt"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type SheetOpsRunRow = storecontracts.SheetOpsRunRow
type SheetOpsScenarioRow = storecontracts.SheetOpsScenarioRow

func (s *OrgRepo) RecordSheetOpsRun(ctx context.Context, tenantID contracts.TenantID, row SheetOpsRunRow) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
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
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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

func (s *OrgRepo) ListSheetOpsRuns(ctx context.Context, tenantID contracts.TenantID, limit int) ([]SheetOpsRunRow, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 100 {
		limit = 30
	}
	out := make([]SheetOpsRunRow, 0)
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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
			var r SheetOpsRunRow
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

func (s *OrgRepo) ListSheetOpsScenarios(ctx context.Context, tenantID contracts.TenantID, limit int) ([]SheetOpsScenarioRow, error) {
	if s == nil || !s.db.Ready() {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	out := make([]SheetOpsScenarioRow, 0)
	err := s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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
			var r SheetOpsScenarioRow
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

func (s *OrgRepo) UpsertSheetOpsScenario(ctx context.Context, tenantID contracts.TenantID, row SheetOpsScenarioRow) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	status := strings.TrimSpace(row.Status)
	if status == "" {
		status = "draft"
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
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
			strings.TrimSpace(row.Mode), string(row.PayloadJSON), string(row.ResultJSON),
			status, strings.TrimSpace(row.UpdatedBy),
		)
		return err
	})
}

func (s *OrgRepo) DeleteSheetOpsScenario(ctx context.Context, tenantID contracts.TenantID, id string) error {
	if s == nil || !s.db.Ready() {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.db.RunTenantTx(ctx, tenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			DELETE FROM eais_sheetops_scenarios
			WHERE tenant_id = $1 AND id = $2`,
			string(tenantID), strings.TrimSpace(id),
		)
		return err
	})
}
