package nl2sql

import (
	"context"
	"time"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

type SQLDiagnostic struct {
	SelectedTables    []string `json:"selected_tables,omitempty"`
	AppliedRulesCount int      `json:"applied_rules_count"`
	Attempts          int      `json:"attempts"`
	MatchedTemplateID string   `json:"matched_template_id,omitempty"`
	LLMDurationMs     int64    `json:"llm_ms"`
	DBDurationMs      int64    `json:"db_ms"`
	Tokens            int      `json:"tokens,omitempty"`
	CostUSD           string   `json:"cost_usd,omitempty"`
	BlockReason       string   `json:"block_reason,omitempty"`
}

type timedReadOnlyRunner struct {
	inner sqlguard.ReadOnlyRunner
	dbMs  int64
}

func (r *timedReadOnlyRunner) QueryReadOnly(ctx context.Context, sql string) ([]string, []map[string]any, error) {
	t0 := time.Now()
	cols, rows, err := r.inner.QueryReadOnly(ctx, sql)
	r.dbMs += time.Since(t0).Milliseconds()
	return cols, rows, err
}
