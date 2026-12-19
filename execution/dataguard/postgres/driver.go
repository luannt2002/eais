package postgres

import (
	"context"
	"errors"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/sqlguard"
)

var (
	ErrNoMetadataAdapter = errors.New("dataguard/postgres: metadata adapter is nil")
	ErrNoExecutor        = errors.New("dataguard/postgres: read-only executor is nil")
)

type Executor interface {
	Explain(ctx context.Context, query string) (dataguard.DryRunResult, error)
	QueryReadOnly(ctx context.Context, query string, limits dataguard.QueryLimits) (dataguard.ExecutionResult, error)
}

type Driver struct {
	executor Executor
}

func NewDriver(executor Executor) *Driver {
	return &Driver{executor: executor}
}

func (d *Driver) Engine() dataguard.EngineKind {
	return dataguard.EnginePostgres
}

func (d *Driver) Introspect(ctx context.Context, adapter dataguard.MetadataAdapter, allowedTables []string) (dataguard.LogicalSchema, error) {
	if adapter == nil {
		return dataguard.LogicalSchema{}, ErrNoMetadataAdapter
	}
	schema, err := adapter.LoadSchema(ctx, allowedTables)
	if err != nil {
		return dataguard.LogicalSchema{}, err
	}
	schema.Engine = dataguard.EnginePostgres
	return schema, nil
}

func (d *Driver) ValidateQuery(rawQuery string, policy dataguard.QueryPolicy) (dataguard.GuardResult, error) {
	prepared, err := sqlguard.Prepare(rawQuery, sqlguard.Options{
		BlockedTables: policy.BlockedTables,
		DefaultLimit:  policy.DefaultLimit,
		MaxLimit:      policy.MaxLimit,
	})
	if err != nil {
		return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
	}
	if prepared.HasStar && len(policy.SensitiveByTable) > 0 {
		if err := sqlguard.CheckStarAgainstTables(prepared.Tables, policy.SensitiveByTable); err != nil {
			return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
		}
	}
	if len(policy.MandatoryRowScopes) > 0 {
		if _, err := d.EnforceRowScope(prepared.SQL, policy.MandatoryRowScopes); err != nil {
			return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
		}
	}
	limited := sqlguard.WrapReadOnlyLimit(prepared.SQL, policy.DefaultLimit, policy.MaxLimit)
	return dataguard.GuardResult{
		Allowed:         true,
		NormalizedQuery: limited,
		Tables:          prepared.Tables,
		HasStar:         prepared.HasStar,
	}, nil
}

func (d *Driver) EnforceRowScope(rawQuery string, filters []dataguard.ScopeFilter) (string, error) {
	if len(filters) == 0 {
		return rawQuery, nil
	}
	scopeMap := make(map[string]string, len(filters))
	for _, f := range filters {
		scopeMap[f.Column] = f.Value
	}
	if err := sqlguard.VerifyRowScope(rawQuery, scopeMap); err != nil {
		return "", err
	}
	return rawQuery, nil
}

func (d *Driver) DryRun(ctx context.Context, query string) (dataguard.DryRunResult, error) {
	if d.executor == nil {
		return dataguard.DryRunResult{}, ErrNoExecutor
	}
	return d.executor.Explain(ctx, query)
}

func (d *Driver) ExecuteReadOnly(ctx context.Context, query string, limits dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	if d.executor == nil {
		return dataguard.ExecutionResult{}, ErrNoExecutor
	}
	return d.executor.QueryReadOnly(ctx, query, limits)
}
