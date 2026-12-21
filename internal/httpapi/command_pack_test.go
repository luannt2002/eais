package httpapi

import (
	"github.com/luannt2002/eais/internal/runtime"
	"log/slog"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

func TestPackThatWithToolCommand(t *testing.T) {
	pack := repoPath("internal/testkit/pack")
	rt, err := packloader.Load(pack)
	if err != nil {
		t.Fatal(err)
	}
	tools, err := discrepancy.LoadTools(pack, rt.Policy, rt.Metrics)
	if err != nil {
		t.Fatalf("tools.yaml của pack thật phải nạp được: %v", err)
	}
	if got := tools.Names(); !slices.Equal(got, []string{discrepancy.CommandOpenDiscrepancyTicket}) {
		t.Fatalf("tool của pack thật = %v, muốn đúng [%s] (Q-P1-3: Phase 1 chỉ một lệnh)", got, discrepancy.CommandOpenDiscrepancyTicket)
	}
	tool, _ := tools.Get(discrepancy.CommandOpenDiscrepancyTicket)
	if tool.Capability != "tickets.create" || !slices.Equal(tool.Metrics, []string{"issue_vs_measured"}) || tool.MinAbsDiff != "0" || tool.Timeout != 0 {
		t.Fatalf("tool %+v: muốn capability tickets.create, metrics [issue_vs_measured] (Q-P1-3), min_abs_diff 0 (Q-P1-2), chưa có timeout", tool)
	}

	for _, role := range rt.Policy.RoleNames() {
		def, _ := rt.Policy.Role(role)
		wantCreate := role == "director" || role == "accountant" || role == "project_manager"
		if got := slices.Contains(def.Capabilities, tool.Capability); got != wantCreate {
			t.Errorf("vai %s: có %s = %v, muốn %v (Q-P1-1)", role, tool.Capability, got, wantCreate)
		}
		if wantCreate && !slices.Contains(def.Capabilities, discrepancy.CapMetricsRead) {
			t.Errorf("vai %s có %s mà thiếu %s", role, tool.Capability, discrepancy.CapMetricsRead)
		}
	}
}

func TestToolsYamlThresholdIsDemoOnly(t *testing.T) {
	b, err := os.ReadFile(repoPath("internal/testkit/pack/tools.json"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), `"min_abs_diff": "0"`) {
		t.Fatal(`tools.json phải giữ min_abs_diff = "0" cho mẫu demo`)
	}
}

func mutatePack(t *testing.T, packDir, file, from, to string) {
	t.Helper()
	p := filepath.Join(packDir, file)
	b, err := os.ReadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), from) {
		t.Fatalf("%s không có %q để sửa", file, from)
	}
	if err := os.WriteFile(p, []byte(strings.Replace(string(b), from, to, 1)), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestNewAppConfigCommandHongNoKhoiLine(t *testing.T) {
	cases := []struct {
		name    string
		file    string
		from    string
		to      string
		wantErr []string
	}{
		{"luật 1: tool không khai capability", "tools.json", `"capability": "tickets.create"`, `"capability": ""`, []string{"open_discrepancy_ticket", "capability"}},
		{"luật 2: vai có tickets.create mà thiếu metrics.read", "policy.json", `"capabilities": []`, `"capabilities": ["tickets.create"]`, []string{"driver", "metrics.read"}},
		{"luật 3: chỉ số của tool không phải chỉ số dẫn xuất", "tools.json", `"issue_vs_measured"`, `"issued_fuel"`, []string{"issued_fuel", "dẫn xuất"}},
		{"luật 3: chỉ số của tool không khai ở metrics.yaml", "tools.json", `"issue_vs_measured"`, `"khong_co"`, []string{"khong_co"}},
		{"khoá lạ (gõ nhầm không được thành giá trị rỗng)", "tools.json", `"capability":`, `"capabilty":`, []string{"capabilty"}},
		{"tên tool chưa cài trong gói", "tools.json", `"name": "open_discrepancy_ticket"`, `"name": "close_ticket"`, []string{"close_ticket", "chưa cài"}},
		{"min_abs_diff âm vô hiệu hoá R4", "tools.json", `"min_abs_diff": "0"`, `"min_abs_diff": "-1"`, []string{"min_abs_diff"}},
		{"timeout âm", "tools.json", `"min_abs_diff": "0"`, `"min_abs_diff": "0", "timeout": "-5s"`, []string{"timeout"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tenantID := uniqTenant("lenh-hong")
			packDir, dataRoot := tenantFixtures(t, tenantID)
			mutatePack(t, packDir, c.file, c.from, c.to)
			a, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.DiscardHandler))
			if err == nil {
				t.Fatal("cấu hình lệnh hỏng mà newApp vẫn dựng được ứng dụng: serve sẽ chạy với lệnh sai quyền")
			}
			if a != nil {
				t.Errorf("lỗi nạp thì không trả app nào, được %v", a)
			}
			for _, w := range c.wantErr {
				if !strings.Contains(err.Error(), w) {
					t.Errorf("lỗi %q thiếu %q", err.Error(), w)
				}
			}
		})
	}
	t.Run("YAML hỏng", func(t *testing.T) {
		packDir, dataRoot := tenantFixtures(t, uniqTenant("lenh-hong"))
		if err := os.WriteFile(filepath.Join(packDir, "tools.json"), []byte("tools: [\n"), 0o644); err != nil {
			t.Fatal(err)
		}
		if _, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.DiscardHandler)); err == nil || !strings.Contains(err.Error(), "tools") {
			t.Fatalf("YAML hỏng phải làm newApp lỗi và nói tên tệp, được %v", err)
		}
	})
	t.Run("đối chứng: pack nguyên vẹn dựng được", func(t *testing.T) {
		packDir, dataRoot := tenantFixtures(t, uniqTenant("lenh-hong"))
		if _, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.DiscardHandler)); err != nil {
			t.Fatalf("pack thật phải dựng được: %v", err)
		}
	})
}

func TestNewAppWithoutToolCommandThenWarning(t *testing.T) {
	for _, c := range []struct {
		name string
		edit func(t *testing.T, packDir string)
	}{
		{"xoá tools.json", func(t *testing.T, d string) {
			if err := os.Remove(filepath.Join(d, "tools.json")); err != nil {
				t.Fatal(err)
			}
		}},
		{"đổi tên thành tools.yml", func(t *testing.T, d string) {
			if err := os.Rename(filepath.Join(d, "tools.json"), filepath.Join(d, "tools.yml")); err != nil {
				t.Fatal(err)
			}
		}},
		{"tools rỗng", func(t *testing.T, d string) {
			if err := os.WriteFile(filepath.Join(d, "tools.json"), []byte(`{"tools": []}`), 0o644); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			packDir, dataRoot := tenantFixtures(t, uniqTenant("lenh-trong"))
			c.edit(t, packDir)
			var buf syncBuffer
			if _, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.NewTextHandler(&buf, nil))); err != nil {
				t.Fatalf("pack không có tool lệnh vẫn phải dựng được: %v", err)
			}
			if log := buf.String(); !strings.Contains(log, "level=WARN") || !strings.Contains(log, "không có tool lệnh") {
				t.Errorf("thiếu cảnh báo khi pack không có tool lệnh: %q", log)
			}
		})
	}
	packDir, dataRoot := tenantFixtures(t, uniqTenant("lenh-co"))
	var buf syncBuffer
	if _, err := runtime.NewApp(runtime.Config{Pack: packDir, Data: dataRoot, Now: clockForTest}, newMemStore(), slog.New(slog.NewTextHandler(&buf, nil))); err != nil {
		t.Fatal(err)
	}
	if log := buf.String(); strings.Contains(log, "không có tool lệnh") || !strings.Contains(log, "open_discrepancy_ticket") {
		t.Errorf("pack có tool: không cảnh báo và phải liệt kê tool đã nạp, được %q", log)
	}
}

func TestServeConfigCommandBrokenDoesNotStart(t *testing.T) {
	st, _ := openPG(t)
	t.Setenv("EAIS_SSO_SIGNING_KEY", "0123456789abcdef0123456789abcdef")
	t.Setenv("EAIS_SSO_ISSUER", "https://sso.test.local")
	packDir, _ := tenantFixtures(t, uniqTenant("lenh-hong"))
	mutatePack(t, packDir, "tools.yaml", "capability: tickets.create", `capability: ""`)
	files, err := packloader.ReadPackFiles(packDir)
	if err != nil {
		t.Fatalf("ReadPackFiles: %v", err)
	}
	rt, err := packloader.Load(packDir)
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if _, _, err := st.SyncPackBundle(t.Context(), contracts.TenantID(rt.Meta.Tenant), packloader.BuildFullConfigBundle(rt, files), "test_broken"); err != nil {
		t.Fatalf("SyncPackBundle: %v", err)
	}

	rc, stdout, stderr := runCLIFor(30*time.Second, "serve", "-addr", "127.0.0.1:0")
	if rc != 1 || !strings.Contains(stderr, "tools.yaml") || strings.Contains(stdout, "đang nghe") {
		t.Fatalf("muốn mã 1, lý do nêu tools.yaml và KHÔNG nghe cổng; được rc=%d stdout=%q stderr=%q", rc, stdout, stderr)
	}
}
