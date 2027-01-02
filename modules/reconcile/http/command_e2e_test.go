package reconcilehttp_test

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/httpapi"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/internal/testkit/win/gen"
	reconcilemod "github.com/luannt2002/eais/modules/reconcile"
	_ "github.com/luannt2002/eais/modules/reconcile/commands"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	dir := wd
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			t.Fatal("go.mod not found")
		}
		dir = parent
	}
}

func TestDiscrepancyCommandPackAndHTTPOnPG(t *testing.T) {
	root := repoRoot(t)
	packSrc := filepath.Join(root, "internal/testkit/pack")
	rt, err := packloader.Load(packSrc)
	if err != nil {
		t.Fatalf("packloader.Load: %v", err)
	}
	tools, err := discrepancy.LoadTools(packSrc, rt.Policy, rt.Metrics)
	if err != nil {
		t.Fatalf("LoadTools: %v", err)
	}
	if got := tools.Names(); len(got) != 1 || got[0] != discrepancy.CommandOpenDiscrepancyTicket {
		t.Fatalf("unexpected tools: %v", got)
	}

	admin, appDSN := pgstore.EnvDSN()
	if admin == "" || appDSN == "" {
		t.Skip("EAIS_PG_ADMIN_DSN / EAIS_PG_DSN not set")
	}
	if err := pgstore.Migrate(context.Background(), admin); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	st, err := pgstore.Open(context.Background(), appDSN)
	if err != nil {
		t.Fatalf("open pg: %v", err)
	}
	t.Cleanup(st.Close)

	tn := "rec-mod-" + uuid.NewString()[:8]
	tmp := t.TempDir()
	packDir := filepath.Join(tmp, "pack")
	dataRoot := filepath.Join(tmp, "data")
	seedDir := t.TempDir()
	if err := gen.Generate(filepath.Join(root, "internal/testkit/win/world.json"), seedDir, "functional", 42); err != nil {
		t.Fatalf("gen.Generate: %v", err)
	}
	copyDir(t, packSrc, packDir)
	copyDir(t, filepath.Join(seedDir, "abc-infra"), filepath.Join(dataRoot, tn))
	rawPack, err := os.ReadFile(filepath.Join(packDir, "pack.json"))
	if err != nil {
		t.Fatal(err)
	}
	patched := strings.Replace(string(rawPack), `"tenant": "abc-infra"`, `"tenant": "`+tn+`"`, 1)
	if err := os.WriteFile(filepath.Join(packDir, "pack.json"), []byte(patched), 0o644); err != nil {
		t.Fatal(err)
	}

	ap, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: "2026-10-20T10:00:00+07:00"}, st, slog.New(slog.DiscardHandler))
	if err != nil {
		t.Fatalf("NewApp: %v", err)
	}
	if _, err := ap.Ingest(context.Background()); err != nil {
		t.Fatalf("Ingest: %v", err)
	}
	t.Cleanup(func() {
		_ = st.Load(contracts.WithTenant(context.Background(), contracts.TenantID(tn)), nil, nil, nil)
	})

	principals := map[string]contracts.Principal{
		"tok-dir":    {ID: "u-dir", TenantID: contracts.TenantID(tn), Kind: contracts.PrincipalUser, Roles: []string{"director"}},
		"tok-driver": {ID: "u-drv", TenantID: contracts.TenantID(tn), Kind: contracts.PrincipalUser, Roles: []string{"driver"}},
		"tok-other":  {ID: "u-oth", TenantID: "other-tenant", Kind: contracts.PrincipalUser, Roles: []string{"director"}},
	}
	cfg, err := config.Load(func(string) string { return "" })
	if err != nil {
		t.Fatalf("config.Load: %v", err)
	}
	h, err := httpapi.NewHandlerWithModules(ap, principals, slog.New(slog.DiscardHandler), cfg, []module.Module{reconcilemod.New()})
	if err != nil {
		t.Fatalf("NewHandlerWithModules: %v", err)
	}
	ts := httptest.NewServer(h)
	t.Cleanup(ts.Close)

	postCmd := func(tok string, body any) (*http.Response, discrepancy.Result) {
		b, _ := json.Marshal(body)
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/commands/open_discrepancy_ticket", bytes.NewReader(b))
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", "application/json")
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out discrepancy.Result
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp, out
	}

	cid1 := uuid.NewString()
	req1 := map[string]string{"command_id": cid1, "subject_key": "EX-03", "metric": "issue_vs_measured", "day": "2026-10-19"}
	resp, out := postCmd("tok-dir", req1)
	if resp.StatusCode != 200 || out.Status != discrepancy.StatusDone || out.Ticket == nil {
		t.Fatalf("first command: HTTP %d %+v", resp.StatusCode, out)
	}
	resp2, out2 := postCmd("tok-dir", req1)
	if resp2.StatusCode != 200 || out2.Status != discrepancy.StatusDone || !out2.Replayed {
		t.Fatalf("idempotent replay: HTTP %d %+v", resp2.StatusCode, out2)
	}
	reqDup := map[string]string{"command_id": uuid.NewString(), "subject_key": "EX-03", "metric": "issue_vs_measured", "day": "2026-10-19"}
	respDup, outDup := postCmd("tok-dir", reqDup)
	if respDup.StatusCode != 409 || outDup.ReasonCode != discrepancy.ReasonDuplicateOpenTicket {
		t.Fatalf("duplicate open ticket: HTTP %d %+v", respDup.StatusCode, outDup)
	}
	respDrv, outDrv := postCmd("tok-driver", reqDup)
	if respDrv.StatusCode != 403 || outDrv.ReasonCode != discrepancy.ReasonPermissionDenied {
		t.Fatalf("driver RBAC deny: HTTP %d %+v", respDrv.StatusCode, outDrv)
	}
	respOth, outOth := postCmd("tok-other", reqDup)
	if respOth.StatusCode != 403 || outOth.ReasonCode != discrepancy.ReasonPermissionDenied {
		t.Fatalf("cross-tenant deny: HTTP %d %+v", respOth.StatusCode, outOth)
	}
	_ = time.Second
}

func copyDir(t *testing.T, src, dst string) {
	t.Helper()
	err := filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, path)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
}
