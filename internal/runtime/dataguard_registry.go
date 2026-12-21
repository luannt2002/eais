package runtime

import (
	"fmt"

	"github.com/luannt2002/eais/execution/dataguard"
	"github.com/luannt2002/eais/execution/dataguard/mongodb"
	"github.com/luannt2002/eais/execution/dataguard/mysql"
	"github.com/luannt2002/eais/execution/dataguard/postgres"
)

func NewDefaultDriverRegistry() *dataguard.DriverRegistry {
	reg := dataguard.NewDriverRegistry()
	_ = reg.Register(postgres.NewDriver(nil))
	_ = reg.Register(mysql.NewDriver(nil))
	_ = reg.Register(mongodb.NewDriver(nil))
	return reg
}

func ValidateQueryForEngine(reg *dataguard.DriverRegistry, engine dataguard.EngineKind, rawQuery string, policy dataguard.QueryPolicy) (dataguard.GuardResult, error) {
	if reg == nil {
		reg = NewDefaultDriverRegistry()
	}
	drv, err := reg.Get(engine)
	if err != nil {
		return dataguard.GuardResult{Allowed: false, Reason: err.Error()}, fmt.Errorf("runtime: %w", err)
	}
	return drv.ValidateQuery(rawQuery, policy)
}
