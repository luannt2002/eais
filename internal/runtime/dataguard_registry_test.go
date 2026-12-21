package runtime

import (
	"testing"

	"github.com/luannt2002/eais/execution/dataguard"
)

func TestDefaultDriverRegistryCoversAllThreeEngines(t *testing.T) {
	reg := NewDefaultDriverRegistry()
	engines := reg.Engines()
	if len(engines) != 3 {
		t.Fatalf("expected 3 registered engines, got %v", engines)
	}

	pgRes, err := ValidateQueryForEngine(reg, dataguard.EnginePostgres, "SELECT id FROM deals LIMIT 10", dataguard.QueryPolicy{DefaultLimit: 50, MaxLimit: 100})
	if err != nil || !pgRes.Allowed {
		t.Fatalf("postgres valid query failed: res=%+v err=%v", pgRes, err)
	}

	if _, err := ValidateQueryForEngine(reg, dataguard.EngineMySQL, "SELECT SLEEP(5)", dataguard.QueryPolicy{}); err == nil {
		t.Fatalf("mysql SLEEP should be blocked")
	}

	mongoRes, err := ValidateQueryForEngine(reg, dataguard.EngineMongoDB, `[{"$match":{"module_code":"deals"}},{"$limit":20}]`, dataguard.QueryPolicy{
		MandatoryRowScopes: []dataguard.ScopeFilter{{Column: "module_code", Value: "deals"}},
	})
	if err != nil || !mongoRes.Allowed {
		t.Fatalf("mongodb valid pipeline failed: res=%+v err=%v", mongoRes, err)
	}
	if _, err := ValidateQueryForEngine(reg, dataguard.EngineMongoDB, `[{"$out":"evil"}]`, dataguard.QueryPolicy{}); err == nil {
		t.Fatalf("mongodb $out should be blocked")
	}
}
