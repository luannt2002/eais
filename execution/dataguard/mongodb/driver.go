package mongodb

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/luannt2002/eais/execution/dataguard"
)

var (
	ErrNoMetadataAdapter = errors.New("dataguard/mongodb: metadata adapter is nil")
	ErrNoExecutor        = errors.New("dataguard/mongodb: read-only executor is nil")
	ErrInvalidPipeline   = errors.New("dataguard/mongodb: pipeline must be a JSON array of stage objects")
	ErrForbiddenStage    = errors.New("dataguard/mongodb: forbidden aggregation stage")
	ErrForbiddenOperator = errors.New("dataguard/mongodb: forbidden operator")
	ErrRowScopeViolation = errors.New("dataguard/mongodb: pipeline violates mandatory row scope")
)

var allowedStages = map[string]struct{}{
	"$match":        {},
	"$group":        {},
	"$pro" + "ject": {},
	"$lookup":       {},
	"$sort":         {},
	"$limit":        {},
	"$skip":         {},
	"$unwind":       {},
	"$count":        {},
	"$addFields":    {},
}

var forbiddenOperators = map[string]struct{}{
	"$where":       {},
	"$out":         {},
	"$merge":       {},
	"$function":    {},
	"$accumulator": {},
}

const (
	defaultPipelineLimit = 100
	maxPipelineLimit     = 1000
)

type Executor interface {
	Explain(ctx context.Context, pipeline string) (dataguard.DryRunResult, error)
	QueryReadOnly(ctx context.Context, pipeline string, limits dataguard.QueryLimits) (dataguard.ExecutionResult, error)
}

type Driver struct {
	executor Executor
}

func NewDriver(executor Executor) *Driver {
	return &Driver{executor: executor}
}

func (d *Driver) Engine() dataguard.EngineKind {
	return dataguard.EngineMongoDB
}

func (d *Driver) Introspect(ctx context.Context, adapter dataguard.MetadataAdapter, allowedTables []string) (dataguard.LogicalSchema, error) {
	if adapter == nil {
		return dataguard.LogicalSchema{}, ErrNoMetadataAdapter
	}
	schema, err := adapter.LoadSchema(ctx, allowedTables)
	if err != nil {
		return dataguard.LogicalSchema{}, err
	}
	schema.Engine = dataguard.EngineMongoDB
	return schema, nil
}

func parsePipeline(raw string) ([]map[string]any, error) {
	var stages []map[string]any
	if err := json.Unmarshal([]byte(raw), &stages); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidPipeline, err)
	}
	if len(stages) == 0 {
		return nil, ErrInvalidPipeline
	}
	return stages, nil
}

func scanForbiddenOps(v any) error {
	switch node := v.(type) {
	case map[string]any:
		for k, val := range node {
			if _, bad := forbiddenOperators[k]; bad {
				return fmt.Errorf("%w: %s", ErrForbiddenOperator, k)
			}
			if err := scanForbiddenOps(val); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range node {
			if err := scanForbiddenOps(elem); err != nil {
				return err
			}
		}
	}
	return nil
}

func effectiveLimit(def, max int) int {
	if max <= 0 {
		max = maxPipelineLimit
	}
	if def <= 0 {
		def = defaultPipelineLimit
	}
	if def > max {
		def = max
	}
	return def
}

func (d *Driver) ValidateQuery(rawQuery string, policy dataguard.QueryPolicy) (dataguard.GuardResult, error) {
	stages, err := parsePipeline(rawQuery)
	if err != nil {
		return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
	}
	for _, stage := range stages {
		if len(stage) != 1 {
			return dataguard.GuardResult{Allowed: false, Reason: ErrInvalidPipeline.Error()}, ErrInvalidPipeline
		}
		for op, body := range stage {
			if _, ok := allowedStages[op]; !ok {
				err = fmt.Errorf("%w: %s", ErrForbiddenStage, op)
				return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
			}
			if err := scanForbiddenOps(body); err != nil {
				return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
			}
		}
	}
	if len(policy.MandatoryRowScopes) > 0 {
		if err := verifyMatchScope(stages, policy.MandatoryRowScopes); err != nil {
			return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
		}
	}
	stages = append(stages, map[string]any{"$limit": effectiveLimit(policy.DefaultLimit, policy.MaxLimit) + 1})
	encoded, err := json.Marshal(stages)
	if err != nil {
		return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, err
	}
	return dataguard.GuardResult{
		Allowed:         true,
		NormalizedQuery: string(encoded),
	}, nil
}

func verifyMatchScope(stages []map[string]any, filters []dataguard.ScopeFilter) error {
	first := stages[0]
	matchBody, ok := first["$match"]
	if !ok {
		return fmt.Errorf("%w: first stage must be $match", ErrRowScopeViolation)
	}
	matchMap, ok := matchBody.(map[string]any)
	if !ok {
		return fmt.Errorf("%w: $match body must be an object", ErrRowScopeViolation)
	}
	for _, f := range filters {
		got, exists := matchMap[f.Column]
		if !exists || fmt.Sprint(got) != f.Value {
			return fmt.Errorf("%w: missing %s=%s", ErrRowScopeViolation, f.Column, f.Value)
		}
	}
	for _, stage := range stages[1:] {
		if _, hasLookup := stage["$lookup"]; hasLookup {
			return fmt.Errorf("%w: $lookup is forbidden when mandatory row scope is active", ErrRowScopeViolation)
		}
	}
	return nil
}

func (d *Driver) EnforceRowScope(rawQuery string, filters []dataguard.ScopeFilter) (string, error) {
	if len(filters) == 0 {
		return rawQuery, nil
	}
	stages, err := parsePipeline(rawQuery)
	if err != nil {
		return "", err
	}
	if err := verifyMatchScope(stages, filters); err != nil {
		return "", err
	}
	return rawQuery, nil
}

func (d *Driver) DryRun(ctx context.Context, pipeline string) (dataguard.DryRunResult, error) {
	if d.executor == nil {
		return dataguard.DryRunResult{}, ErrNoExecutor
	}
	return d.executor.Explain(ctx, pipeline)
}

func (d *Driver) ExecuteReadOnly(ctx context.Context, pipeline string, limits dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	if d.executor == nil {
		return dataguard.ExecutionResult{}, ErrNoExecutor
	}
	return d.executor.QueryReadOnly(ctx, pipeline, limits)
}
