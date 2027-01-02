package reconcile

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/core/policy"
	_ "github.com/luannt2002/eais/modules/reconcile/commands"
	reconcilehttp "github.com/luannt2002/eais/modules/reconcile/http"
)

type Module struct{}

func New() *Module {
	return &Module{}
}

func (m *Module) Name() string {
	return module.NameReconcile
}

func (m *Module) Capabilities() []string {
	return []string{policy.CapReportsManage}
}

func (m *Module) Migrations() fs.FS {
	return nil
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		Name:  module.NameReconcile,
		Label: "Đối soát & Sai lệch",
		Routes: []string{
			"/v1/reports/records",
			"/v1/reports/tickets",
			"/v1/reports/reconcile",
			"/v1/reports/reconcile/batch",
			"/v1/commands",
		},
		NavItems: []module.NavItem{
			{
				ID:           "reconcile",
				Label:        "Đối soát",
				Path:         "/governance",
				Icon:         "Scale",
				RequiredCaps: []string{policy.CapReportsManage},
			},
		},
		RequiredCaps: []string{policy.CapReportsManage},
	}
}

func (m *Module) RegisterRoutes(mux *http.ServeMux, deps module.CoreDeps) error {
	reconcilehttp.RegisterRoutes(mux, deps)
	return nil
}

func (m *Module) HealthCheck(_ context.Context) error {
	return nil
}

var _ module.Module = (*Module)(nil)
