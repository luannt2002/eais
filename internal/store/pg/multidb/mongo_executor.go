package multidb

import (
	"context"
	"fmt"
	"time"

	"github.com/luannt2002/eais/execution/dataguard"
)

type MongoPipelineRunner interface {
	ExplainPipeline(ctx context.Context, pipeline string) (string, error)
	Aggregate(ctx context.Context, pipeline string, maxRows int) ([]map[string]any, error)
}

type MongoReadOnlyExecutor struct {
	Runner         MongoPipelineRunner
	DefaultTimeout time.Duration
	DefaultMaxRows int
}

func (e *MongoReadOnlyExecutor) Explain(ctx context.Context, pipeline string) (dataguard.DryRunResult, error) {
	if e == nil || e.Runner == nil {
		return dataguard.DryRunResult{}, fmt.Errorf("multidb: mongodb runner is nil")
	}
	tctx, cancel := withTimeout(ctx, e.DefaultTimeout)
	defer cancel()
	plan, err := e.Runner.ExplainPipeline(tctx, pipeline)
	if err != nil {
		return dataguard.DryRunResult{Valid: false, Message: err.Error()}, err
	}
	return dataguard.DryRunResult{Valid: true, Plan: plan}, nil
}

func (e *MongoReadOnlyExecutor) QueryReadOnly(ctx context.Context, pipeline string, limits dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	if e == nil || e.Runner == nil {
		return dataguard.ExecutionResult{}, fmt.Errorf("multidb: mongodb runner is nil")
	}
	timeout := limits.Timeout
	if timeout <= 0 {
		timeout = e.DefaultTimeout
	}
	maxRows := limits.MaxRows
	if maxRows <= 0 {
		maxRows = e.DefaultMaxRows
	}
	if maxRows <= 0 {
		maxRows = 100
	}
	tctx, cancel := withTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	rows, err := e.Runner.Aggregate(tctx, pipeline, maxRows+1)
	if err != nil {
		return dataguard.ExecutionResult{}, err
	}
	truncated := false
	if len(rows) > maxRows {
		rows = rows[:maxRows]
		truncated = true
	}
	return dataguard.ExecutionResult{
		Rows:      rows,
		RowCount:  len(rows),
		Truncated: truncated,
		Duration:  time.Since(start),
	}, nil
}
