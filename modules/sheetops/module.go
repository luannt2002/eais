package sheetops

import (
	"context"
	"io/fs"
	"net/http"

	"github.com/luannt2002/eais/core/module"
	sheetopshttp "github.com/luannt2002/eais/modules/sheetops/http"
	"github.com/luannt2002/eais/modules/sheetops/migrations"
)

const (
	CapUse    = sheetopshttp.CapUse
	CapManage = sheetopshttp.CapManage
)

type Module struct{}

func New() *Module {
	return &Module{}
}

func (m *Module) Name() string {
	return module.NameSheetOps
}

func (m *Module) Capabilities() []string {
	return []string{CapUse, CapManage}
}

func (m *Module) Migrations() fs.FS {
	return migrations.FS
}

func (m *Module) Manifest() module.Manifest {
	return module.Manifest{
		Name:  module.NameSheetOps,
		Label: "Xử lý Bảng tính",
		Routes: []string{
			"/v1/plugins/sheetops/profiles",
			"/v1/plugins/sheetops/audit",
			"/v1/plugins/sheetops/solve",
			"/v1/plugins/sheetops/export",
			"/v1/plugins/sheetops/diff",
			"/v1/plugins/sheetops/merge",
			"/v1/plugins/sheetops/aggregate",
			"/v1/plugins/sheetops/assist",
		},
		NavItems: []module.NavItem{
			{
				ID:           "sheetops",
				Label:        "Bảng tính",
				Path:         "/sheetops",
				Icon:         "FileSpreadsheet",
				RequiredCaps: []string{CapUse, CapManage},
			},
		},
		RequiredCaps: []string{CapUse, CapManage},
	}
}

func (m *Module) RegisterRoutes(mux *http.ServeMux, deps module.CoreDeps) error {
	sheetopshttp.NewHandler(deps).RegisterRoutes(mux)
	return nil
}

func (m *Module) HealthCheck(_ context.Context) error {
	return nil
}

var _ module.Module = (*Module)(nil)
