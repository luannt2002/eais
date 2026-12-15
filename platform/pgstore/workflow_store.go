package pgstore

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/luannt2002/eais/core/contracts"
)

const (
	DefaultInputPer1MUSD     = 0.15
	DefaultCacheReadPer1MUSD = 0.015
	DefaultOutputPer1MUSD    = 0.60
	DefaultFXVNDPerUSD       = 25500.0
)

type WorkflowStatus string

const (
	WorkflowRunning        WorkflowStatus = "running"
	WorkflowPausedApproval WorkflowStatus = "paused_approval"
	WorkflowResumed        WorkflowStatus = "resumed"
	WorkflowRejected       WorkflowStatus = "rejected"
	WorkflowCompleted      WorkflowStatus = "completed"
	WorkflowFailed         WorkflowStatus = "failed"
)

func (w WorkflowStatus) Valid() bool {
	switch w {
	case WorkflowRunning, WorkflowPausedApproval, WorkflowResumed, WorkflowRejected, WorkflowCompleted, WorkflowFailed:
		return true
	default:
		return false
	}
}

type WorkflowRun struct {
	RunID      string             `json:"run_id"`
	TenantID   contracts.TenantID `json:"tenant_id"`
	GraphID    string             `json:"graph_id"`
	Status     string             `json:"status"`
	Checkpoint map[string]any     `json:"checkpoint,omitempty"`
	ApprovalID string             `json:"approval_id,omitempty"`
	ErrorText  string             `json:"error_text,omitempty"`
	CreatedAt  time.Time          `json:"created_at"`
	UpdatedAt  time.Time          `json:"updated_at"`
}

func (s *Store) SaveWorkflowRun(ctx context.Context, run WorkflowRun) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(run.RunID) == "" || strings.TrimSpace(run.GraphID) == "" {
		return contracts.Errorf(contracts.FaultInput, "thiếu run_id hoặc graph_id")
	}
	raw, err := json.Marshal(run.Checkpoint)
	if err != nil {
		return err
	}
	if len(raw) == 0 || string(raw) == "null" {
		raw = []byte("{}")
	}
	return runTenantTx(ctx, s, run.TenantID, func(tx pgx.Tx) error {
		_, err := tx.Exec(ctx, `
			INSERT INTO eais_workflow_runs (run_id, tenant_id, graph_id, status, checkpoint_json, approval_id, error_text)
			VALUES ($1, $2, $3, $4, $5::jsonb, $6, $7)
			ON CONFLICT (run_id) DO UPDATE
			SET status = EXCLUDED.status,
			    checkpoint_json = EXCLUDED.checkpoint_json,
			    approval_id = EXCLUDED.approval_id,
			    error_text = EXCLUDED.error_text,
			    updated_at = now()`,
			run.RunID, string(run.TenantID), run.GraphID, run.Status, string(raw), run.ApprovalID, run.ErrorText)
		return err
	})
}

func (s *Store) GetWorkflowRunByApproval(ctx context.Context, tenantID contracts.TenantID, approvalID string) (WorkflowRun, bool, error) {
	if s == nil || s.pool == nil {
		return WorkflowRun{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var out WorkflowRun
	var found bool
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		var raw []byte
		err := tx.QueryRow(ctx, `
			SELECT run_id, tenant_id, graph_id, status, checkpoint_json, approval_id, error_text, created_at, updated_at
			FROM eais_workflow_runs
			WHERE tenant_id = $1 AND approval_id = $2
			LIMIT 1`,
			string(tenantID), strings.TrimSpace(approvalID)).Scan(
			&out.RunID, &out.TenantID, &out.GraphID, &out.Status, &raw,
			&out.ApprovalID, &out.ErrorText, &out.CreatedAt, &out.UpdatedAt,
		)
		if err == pgx.ErrNoRows {
			return nil
		}
		if err != nil {
			return err
		}
		if len(raw) > 0 {
			_ = json.Unmarshal(raw, &out.Checkpoint)
		}
		found = true
		return nil
	})
	return out, found, err
}

type ModelPricing struct {
	ModelID        string    `json:"model_id"`
	InputPer1MUSD  float64   `json:"input_per_1m_usd"`
	OutputPer1MUSD float64   `json:"output_per_1m_usd"`
	CacheReadPer1M float64   `json:"cache_read_per_1m_usd"`
	FXVNDPerUSD    float64   `json:"fx_vnd_usd"`
	UpdatedAt      time.Time `json:"updated_at"`
}

func (s *Store) UpsertModelPricing(ctx context.Context, p ModelPricing) error {
	if s == nil || s.pool == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	if strings.TrimSpace(p.ModelID) == "" {
		return contracts.Errorf(contracts.FaultInput, "model_id không được rỗng")
	}
	if p.FXVNDPerUSD <= 0 {
		p.FXVNDPerUSD = DefaultFXVNDPerUSD
	}
	_, err := s.pool.Exec(ctx, `
		INSERT INTO eais_model_pricing (model_id, input_per_1m_usd, output_per_1m_usd, cache_read_per_1m_usd, fx_vnd_usd, updated_at)
		VALUES ($1, $2, $3, $4, $5, now())
		ON CONFLICT (model_id) DO UPDATE
		SET input_per_1m_usd = EXCLUDED.input_per_1m_usd,
		    output_per_1m_usd = EXCLUDED.output_per_1m_usd,
		    cache_read_per_1m_usd = EXCLUDED.cache_read_per_1m_usd,
		    fx_vnd_usd = EXCLUDED.fx_vnd_usd,
		    updated_at = now()`,
		strings.TrimSpace(p.ModelID), p.InputPer1MUSD, p.OutputPer1MUSD, p.CacheReadPer1M, p.FXVNDPerUSD)
	return err
}

func (s *Store) GetModelPricing(ctx context.Context, modelID string) (ModelPricing, bool, error) {
	if s == nil || s.pool == nil {
		return ModelPricing{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	var p ModelPricing
	err := s.pool.QueryRow(ctx, `
		SELECT model_id, input_per_1m_usd, output_per_1m_usd, cache_read_per_1m_usd, fx_vnd_usd, updated_at
		FROM eais_model_pricing
		WHERE model_id = $1`, strings.TrimSpace(modelID)).Scan(
		&p.ModelID, &p.InputPer1MUSD, &p.OutputPer1MUSD, &p.CacheReadPer1M, &p.FXVNDPerUSD, &p.UpdatedAt,
	)
	if err == pgx.ErrNoRows {
		return ModelPricing{}, false, nil
	}
	if err != nil {
		return ModelPricing{}, false, err
	}
	return p, true, nil
}

func (s *Store) ListModelPricing(ctx context.Context) ([]ModelPricing, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	rows, err := s.pool.Query(ctx, `
		SELECT model_id, input_per_1m_usd, output_per_1m_usd, cache_read_per_1m_usd, fx_vnd_usd, updated_at
		FROM eais_model_pricing
		ORDER BY model_id ASC`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ModelPricing{}
	for rows.Next() {
		var p ModelPricing
		if err := rows.Scan(&p.ModelID, &p.InputPer1MUSD, &p.OutputPer1MUSD, &p.CacheReadPer1M, &p.FXVNDPerUSD, &p.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *Store) ListWorkflowRuns(ctx context.Context, tenantID contracts.TenantID, limit int) ([]WorkflowRun, error) {
	if s == nil || s.pool == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	out := []WorkflowRun{}
	err := runTenantTx(ctx, s, tenantID, func(tx pgx.Tx) error {
		rows, err := tx.Query(ctx, `
			SELECT run_id, tenant_id, graph_id, status, checkpoint_json, approval_id, error_text, created_at, updated_at
			FROM eais_workflow_runs
			WHERE tenant_id = $1
			ORDER BY updated_at DESC
			LIMIT $2`, string(tenantID), limit)
		if err != nil {
			return err
		}
		defer rows.Close()
		for rows.Next() {
			var r WorkflowRun
			var raw []byte
			if err := rows.Scan(&r.RunID, &r.TenantID, &r.GraphID, &r.Status, &raw, &r.ApprovalID, &r.ErrorText, &r.CreatedAt, &r.UpdatedAt); err != nil {
				return err
			}
			if len(raw) > 0 {
				_ = json.Unmarshal(raw, &r.Checkpoint)
			}
			out = append(out, r)
		}
		return rows.Err()
	})
	return out, err
}

func (s *Store) loadPricingMap(ctx context.Context) map[string]ModelPricing {
	items, err := s.ListModelPricing(ctx)
	if err != nil || len(items) == 0 {
		return nil
	}
	m := make(map[string]ModelPricing, len(items))
	for _, p := range items {
		m[strings.ToLower(strings.TrimSpace(p.ModelID))] = p
	}
	return m
}

func estimateCostWithPricing(pricing map[string]ModelPricing, model string, inTok, outTok, cacheRead int64) (float64, int64) {
	key := strings.ToLower(strings.TrimSpace(model))
	if p, ok := pricing[key]; ok {
		uncachedIn := max(int64(0), inTok-cacheRead)
		usd := float64(uncachedIn)*p.InputPer1MUSD/1_000_000.0 +
			float64(cacheRead)*p.CacheReadPer1M/1_000_000.0 +
			float64(outTok)*p.OutputPer1MUSD/1_000_000.0
		usd = math.Round(usd*100000) / 100000
		fx := p.FXVNDPerUSD
		if fx <= 0 {
			fx = DefaultFXVNDPerUSD
		}
		return usd, int64(math.Round(usd * fx))
	}
	usd := estimateTokenCostUSD(model, inTok, outTok, cacheRead)
	return usd, int64(math.Round(usd * DefaultFXVNDPerUSD))
}
