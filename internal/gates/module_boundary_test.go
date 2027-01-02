package eais_test

import (
	"encoding/json"
	"go/parser"
	"go/token"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/httpapi"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

func findRepoRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("cannot locate go.mod root")
		}
		dir = parent
	}
}

func TestCoreAndInternalNeverImportModules(t *testing.T) {
	root := findRepoRoot(t)
	protected := []string{
		"core",
		"pkg",
		"data",
		"intelligence",
		"reliability",
		"observability",
		"execution",
		"internal",
	}
	fset := token.NewFileSet()
	for _, dir := range protected {
		base := filepath.Join(root, dir)
		err := filepath.WalkDir(base, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if d.IsDir() || !strings.HasSuffix(path, ".go") {
				return nil
			}
			f, perr := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if perr != nil {
				t.Errorf("parse %s: %v", path, perr)
				return nil
			}
			rel, _ := filepath.Rel(root, path)
			for _, imp := range f.Imports {
				unquoted := strings.Trim(imp.Path.Value, `"`)
				if strings.Contains(unquoted, "/modules/") || strings.HasSuffix(unquoted, "/modules") ||
					strings.Contains(unquoted, "/plugins/") || strings.HasSuffix(unquoted, "/plugins") {
					t.Errorf("[%s] imports forbidden package %q -> Core and internal/ must NEVER import modules/* or plugins/*", filepath.ToSlash(rel), unquoted)
				}
			}
			return nil
		})
		if err != nil {
			t.Fatalf("walk %s: %v", dir, err)
		}
	}
}

func TestCoreBuildsWithZeroModules(t *testing.T) {
	cfg, err := config.Load(func(k string) string {
		switch k {
		case "EAIS_MODULES":
			return "none"
		case "EAIS_ENABLE_PLUGINS":
			return "none"
		case "EAIS_ENABLE_EVAL_API":
			return "false"
		default:
			return ""
		}
	})
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	if len(cfg.Features.EnabledModules) != 0 {
		t.Fatalf("expected 0 enabled modules for EAIS_MODULES=none, got %v", cfg.Features.EnabledModules)
	}

	pr := contracts.Principal{TenantID: "t-zero", ID: "u-admin", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	rt := &packloader.Runtime{
		Meta:   meta.Meta{Tenant: "t-zero"},
		Policy: policy.New(map[string]policy.RoleDef{"admin": {Scope: policy.ScopeAll, Level: 100}}),
	}
	app := &runtime.App{RT: rt}
	h, err := httpapi.NewHandlerWithModules(app, map[string]contracts.Principal{"tok-admin": pr}, nil, cfg, nil)
	if err != nil {
		t.Fatalf("NewHandlerWithModules: %v", err)
	}

	liveRec := httptest.NewRecorder()
	h.ServeHTTP(liveRec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if liveRec.Code != http.StatusOK {
		t.Fatalf("GET /livez = %d, want 200", liveRec.Code)
	}

	meReq := httptest.NewRequest(http.MethodGet, "/v1/auth/me", nil)
	meReq.Header.Set("Authorization", "Bearer tok-admin")
	meRec := httptest.NewRecorder()
	h.ServeHTTP(meRec, meReq)
	if meRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/auth/me = %d, want 200 (%s)", meRec.Code, meRec.Body.String())
	}

	capReq := httptest.NewRequest(http.MethodGet, "/v1/capabilities", nil)
	capReq.Header.Set("Authorization", "Bearer tok-admin")
	capRec := httptest.NewRecorder()
	h.ServeHTTP(capRec, capReq)
	if capRec.Code != http.StatusOK {
		t.Fatalf("GET /v1/capabilities = %d, want 200 (%s)", capRec.Code, capRec.Body.String())
	}
	var capResp struct {
		EnabledModules []string `json:"enabled_modules"`
		Modules        []any    `json:"modules"`
	}
	if err := json.Unmarshal(capRec.Body.Bytes(), &capResp); err != nil {
		t.Fatalf("decode /v1/capabilities: %v", err)
	}
	if len(capResp.EnabledModules) != 0 || len(capResp.Modules) != 0 {
		t.Fatalf("expected empty enabled_modules and modules, got %+v", capResp)
	}

	disabledRoutes := []struct{ method, path string }{
		{http.MethodGet, "/v1/plugins/sheetops/profiles"},
		{http.MethodPost, "/v1/tools/sql/validate"},
		{http.MethodGet, "/v1/reports/records"},
		{http.MethodGet, "/v1/commands"},
		{http.MethodPost, "/v1/ask"},
	}
	for _, rt := range disabledRoutes {
		req := httptest.NewRequest(rt.method, rt.path, nil)
		req.Header.Set("Authorization", "Bearer tok-admin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Errorf("%s %s with EAIS_MODULES=none returned %d, want 404", rt.method, rt.path, rec.Code)
		}
	}
}
