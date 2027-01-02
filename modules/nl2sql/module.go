package nl2sql

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/core/policy"
)

type Module struct{}

func New() *Module {
	return &Module{}
}

func (m *Module) Name() string {
	return module.NameNL2SQL
}

func (m *Module) Capabilities() []string {
	return []string{policy.CapSQLAdmin}
}

func (m *Module) Migrations() fs.FS {
	return nil
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		Name:  module.NameNL2SQL,
		Label: "Truy vấn SQL Có Kiểm Soát",
		Routes: []string{
			"/v1/tools/sql/validate",
			"/v1/tools/sql/introspect",
			"/v1/tools/sql/generate",
			"/v1/tools/sql/plan",
			"/v1/tools/sql/templates",
			"/v1/tools/sql/pack",
			"/v1/tools/sql/connection",
			"/v1/tools/sql/write-preview",
		},
		NavItems: []module.NavItem{
			{
				ID:           "nl2sql",
				Label:        "SQL Agent",
				Path:         "/workspaces",
				Icon:         "Database",
				RequiredCaps: []string{policy.CapSQLAdmin},
			},
		},
		RequiredCaps: []string{policy.CapSQLAdmin},
	}
}

func (m *Module) RegisterRoutes(_ *http.ServeMux, _ module.CoreDeps) error {
	return nil
}

func (m *Module) HealthCheck(_ context.Context) error {
	return nil
}

var _ module.Module = (*Module)(nil)
