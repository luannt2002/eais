package httpapi

import (
	"io"
	"log/slog"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

func newMinimalInspectorServer(t *testing.T, enabled bool) *server {
	t.Helper()
	pol := &policy.Policy{}
	pol.SetRole("admin", policy.RoleDef{
		Scope:        policy.ScopeAll,
		Capabilities: []string{policy.CapMetricsRead},
	})
	pol.SetRole("viewer", policy.RoleDef{
		Scope: policy.ScopeAttribute,
	})
	pol.Compile()
	rt := &packloader.Runtime{Policy: *pol}
	rt.Meta.Tenant = "t1"
	a := &runtime.App{RT: rt}
	principals := map[string]contracts.Principal{
		"dev-t1-admin": {
			ID:       "u-admin",
			TenantID: "t1",
			Kind:     contracts.PrincipalUser,
			Roles:    []string{"admin"},
		},
		"dev-t1-viewer": {
			ID:       "u-viewer",
			TenantID: "t1",
			Kind:     contracts.PrincipalUser,
			Roles:    []string{"viewer"},
		},
	}
	srv := newServer(a, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.inspectorEnabled = enabled
	return srv
}
