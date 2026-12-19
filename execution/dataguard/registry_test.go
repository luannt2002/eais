package dataguard_test

import (
	"context"
	"errors"
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
)

type stubDriver struct {
	engine dataguard.EngineKind
}

func (s stubDriver) Engine() dataguard.EngineKind { return s.engine }

func (s stubDriver) Introspect(_ context.Context, adapter dataguard.MetadataAdapter, allowed []string) (dataguard.LogicalSchema, error) {
	if adapter == nil {
		return dataguard.LogicalSchema{Engine: s.engine}, nil
	}
	return adapter.LoadSchema(context.Background(), allowed)
}

func (s stubDriver) ValidateQuery(raw string, _ dataguard.QueryPolicy) (dataguard.GuardResult, error) {
	return dataguard.GuardResult{Allowed: true, NormalizedQuery: raw}, nil
}

func (s stubDriver) EnforceRowScope(raw string, _ []dataguard.ScopeFilter) (string, error) {
	return raw, nil
}

func (s stubDriver) DryRun(_ context.Context, _ string) (dataguard.DryRunResult, error) {
	return dataguard.DryRunResult{Valid: true}, nil
}

func (s stubDriver) ExecuteReadOnly(_ context.Context, _ string, _ dataguard.QueryLimits) (dataguard.ExecutionResult, error) {
	return dataguard.ExecutionResult{}, nil
}

func TestDriverRegistryLifecycle(t *testing.T) {
	reg := dataguard.NewDriverRegistry()

	if err := reg.Register(nil); !errors.Is(err, dataguard.ErrNilDriver) {
		t.Fatalf("expected ErrNilDriver, got %v", err)
	}
	if err := reg.Register(stubDriver{engine: dataguard.EngineKind("sqlite")}); !errors.Is(err, dataguard.ErrInvalidEngine) {
		t.Fatalf("expected ErrInvalidEngine, got %v", err)
	}
	if _, err := reg.Get(dataguard.EnginePostgres); !errors.Is(err, dataguard.ErrUnknownDriver) {
		t.Fatalf("expected ErrUnknownDriver, got %v", err)
	}

	if err := reg.Register(stubDriver{engine: dataguard.EnginePostgres}); err != nil {
		t.Fatalf("register postgres failed: %v", err)
	}
	if err := reg.Register(stubDriver{engine: dataguard.EngineMongoDB}); err != nil {
		t.Fatalf("register mongodb failed: %v", err)
	}
	if err := reg.Register(stubDriver{engine: dataguard.EnginePostgres}); !errors.Is(err, dataguard.ErrDuplicateDriver) {
		t.Fatalf("expected ErrDuplicateDriver, got %v", err)
	}

	got := reg.Engines()
	if len(got) != 2 || got[0] != dataguard.EngineMongoDB || got[1] != dataguard.EnginePostgres {
		t.Fatalf("unexpected sorted engines: %v", got)
	}

	driver, err := reg.Get(dataguard.EnginePostgres)
	if err != nil || driver.Engine() != dataguard.EnginePostgres {
		t.Fatalf("expected postgres driver, got %v err=%v", driver, err)
	}
}
