package mysql

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/sqlguard"
)

var (
	ErrNoMetadataAdapter = errors.New("dataguard/mysql: metadata adapter is nil")
	ErrNoExecutor        = errors.New("dataguard/mysql: read-only executor is nil")
	ErrForbiddenMySQLOp  = errors.New("dataguard/mysql: forbidden MySQL directive or function")
)

var forbiddenMySQLTokens = map[string]struct{}{
	"outfile":   {},
	"dumpfile":  {},
	"load_file": {},
	"benchmark": {},
	"sleep":     {},
	"sys_exec":  {},
	"sys_eval":  {},
}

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
	return dataguard.EngineMySQL
}

func (d *Driver) Introspect(ctx context.Context, adapter dataguard.MetadataAdapter, allowedTables []string) (dataguard.LogicalSchema, error) {
	if adapter == nil {
		return dataguard.LogicalSchema{}, ErrNoMetadataAdapter
	}
	schema, err := adapter.LoadSchema(ctx, allowedTables)
	if err != nil {
		return dataguard.LogicalSchema{}, err
	}
	schema.Engine = dataguard.EngineMySQL
	return schema, nil
}

func scanForbiddenMySQL(raw string) error {
	var word strings.Builder
	flush := func() error {
		if word.Len() == 0 {
			return nil
		}
		tok := strings.ToLower(word.String())
		word.Reset()
		if _, bad := forbiddenMySQLTokens[tok]; bad {
			return fmt.Errorf("%w: %s", ErrForbiddenMySQLOp, tok)
		}
		return nil
	}
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		isIdent := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_'
		if isIdent {
			word.WriteByte(c)
			continue
		}
		if err := flush(); err != nil {
			return err
		}
	}
	return flush()
}

func (d *Driver) ValidateQuery(rawQuery string, policy dataguard.QueryPolicy) (dataguard.GuardResult, error) {
	if strings.Contains(rawQuery, "#") || strings.Contains(rawQuery, "/*!") {
		err := fmt.Errorf("%w: MySQL # or conditional comments are forbidden", ErrForbiddenMySQLOp)
		return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
	}
	if err := scanForbiddenMySQL(rawQuery); err != nil {
		return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
	}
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
