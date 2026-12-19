package multidb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	"github.com/luannt2002/eais/execution/dataguard"
)

type SQLReadOnlyExecutor struct {
	DB             *sql.DB
	DefaultTimeout time.Duration
	DefaultMaxRows int
}

func (e *SQLReadOnlyExecutor) Explain(ctx context.Context, query string) (dataguard.DryRunResult, error) {
	if e == nil || e.DB == nil {
		return dataguard.DryRunResult{}, fmt.Errorf("multidb: sql database handle is nil")
	}
	tctx, cancel := withTimeout(ctx, e.DefaultTimeout)
	defer cancel()
	tx, err := e.DB.BeginTx(tctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return dataguard.DryRunResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(tctx, "EXPLAIN "+strings.TrimSpace(query))
	if err != nil {
		return dataguard.DryRunResult{Valid: false, Message: err.Error()}, err
	}
	defer func() { _ = rows.Close() }()
	cols, _ := rows.Columns()
	var lines []string
	for rows.Next() {
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return dataguard.DryRunResult{}, err
		}
		lines = append(lines, fmt.Sprint(vals...))
	}
	return dataguard.DryRunResult{
		Valid: true,
		Plan:  strings.Join(lines, "\n"),
	}, rows.Err()
}

func (e *SQLReadOnlyExecutor) QueryReadOnly(ctx context.Context, query string, limits dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	if e == nil || e.DB == nil {
		return dataguard.ExecutionResult{}, fmt.Errorf("multidb: sql database handle is nil")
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
	tx, err := e.DB.BeginTx(tctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return dataguard.ExecutionResult{}, err
	}
	defer func() { _ = tx.Rollback() }()

	rows, err := tx.QueryContext(tctx, strings.TrimSpace(query))
	if err != nil {
		return dataguard.ExecutionResult{}, err
	}
	defer func() { _ = rows.Close() }()

	cols, err := rows.Columns()
	if err != nil {
		return dataguard.ExecutionResult{}, err
	}
	out := make([]map[string]any, 0, minInt(maxRows, 64))
	truncated := false
	for rows.Next() {
		if len(out) >= maxRows {
			truncated = true
			break
		}
		vals := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return dataguard.ExecutionResult{}, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			if b, ok := vals[i].([]byte); ok {
				row[c] = string(b)
			} else {
				row[c] = vals[i]
			}
		}
		out = append(out, row)
	}
	return dataguard.ExecutionResult{
		Rows:      out,
		RowCount:  len(out),
		Truncated: truncated,
		Duration:  time.Since(start),
	}, rows.Err()
}

func withTimeout(ctx context.Context, d time.Duration) (context.Context, context.CancelFunc) {
	if d <= 0 {
		d = 10 * time.Second
	}
	return context.WithTimeout(ctx, d)
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
