package module_test

import (
	"context"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/core/policy"
)

type stubModule struct {
	name   string
	caps   []string
	routes []string
	health error
}

func (m stubModule) Name() string           { return m.name }
func (m stubModule) Capabilities() []string { return m.caps }
func (m stubModule) Migrations() fs.FS      { return nil }
func (m stubModule) Manifest() module.Manifest {
	return module.Manifest{
		Name:         m.name,
		Label:        m.name,
		Routes:       m.routes,
		NavItems:     []module.NavItem{{ID: m.name, Label: m.name, Path: "/" + m.name, RequiredCaps: m.caps}},
		RequiredCaps: m.caps,
	}
}
func (m stubModule) RegisterRoutes(mux *http.ServeMux, _ module.CoreDeps) error {
	for _, rt := range m.routes {
		mux.HandleFunc(rt, func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusOK)
		})
	}
	return nil
}
func (m stubModule) HealthCheck(_ context.Context) error { return m.health }

type fakeTxRunner struct {
	lastTenant contracts.TenantID
}

func (f *fakeTxRunner) Ready() bool { return true }
func (f *fakeTxRunner) RunTenantTx(_ context.Context, tenantID contracts.TenantID, fn func(module.TenantTx) error) error {
	f.lastTenant = tenantID
	return fn(nil)
}

func TestParseEnabledSpec(t *testing.T) {
	known := module.AllKnownNames()
	all, err := module.ParseEnabledSpec("", known)
	if err != nil || len(all) != len(known) {
		t.Fatalf("empty spec = (%v, %v), want all %v", all, err, known)
	}
	none, err := module.ParseEnabledSpec("none", known)
	if err != nil || len(none) != 0 {
		t.Fatalf("none spec = (%v, %v), want empty", none, err)
	}
	sel, err := module.ParseEnabledSpec("chatbot, sheetops", known)
	if err != nil || len(sel) != 2 || sel[0] != "chatbot" || sel[1] != "sheetops" {
		t.Fatalf("list spec = (%v, %v)", sel, err)
	}
	for _, bad := range []string{"unknown", "none,chatbot", "all,sheetops", "chatbot,"} {
		if _, err := module.ParseEnabledSpec(bad, known); err == nil {
			t.Errorf("expected error for invalid spec %q", bad)
		}
	}
}

func TestRegistryMountsOnlyEnabledModulesAndCapabilities(t *testing.T) {
	mA := stubModule{name: "sheetops", caps: []string{"sheetops.testcap"}, routes: []string{"GET /v1/test-sheet"}}
	mB := stubModule{name: "reconcile", caps: []string{"reconcile.testcap"}, routes: []string{"GET /v1/test-rec"}}
	reg, err := module.NewRegistry([]module.Module{mA, mB}, []string{"sheetops"})
	if err != nil {
		t.Fatal(err)
	}
	if !reg.Enabled("sheetops") || reg.Enabled("reconcile") {
		t.Fatalf("unexpected enabled state: %v", reg.Names())
	}
	mux := http.NewServeMux()
	runner := &fakeTxRunner{}
	if err := reg.RegisterAll(mux, module.CoreDeps{DB: runner}); err != nil {
		t.Fatal(err)
	}
	rec1 := httptest.NewRecorder()
	mux.ServeHTTP(rec1, httptest.NewRequest(http.MethodGet, "/v1/test-sheet", nil))
	if rec1.Code != http.StatusOK {
		t.Fatalf("enabled module route status = %d, want 200", rec1.Code)
	}
	rec2 := httptest.NewRecorder()
	mux.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/v1/test-rec", nil))
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("disabled module route status = %d, want 404", rec2.Code)
	}
	if len(reg.Manifests()) != 1 || reg.Manifests()[0].Name != "sheetops" {
		t.Fatalf("unexpected manifests: %+v", reg.Manifests())
	}
	caps := policy.AllAdminCapabilities()
	found := false
	for _, c := range caps {
		if c == "sheetops.testcap" {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("expected dynamically registered capability in AllAdminCapabilities: %v", caps)
	}
	policy.UnregisterCapabilities("sheetops.testcap")
}
