package runtime

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/toolcalling/catalog"
)

type fakeCatalogStore struct {
	bindings  []catalog.Binding
	templates map[string]catalog.Template
}

func (f fakeCatalogStore) ListTenantToolBindings(_ context.Context, _ contracts.TenantID) ([]catalog.Binding, error) {
	return f.bindings, nil
}

func (f fakeCatalogStore) GetToolTemplate(_ context.Context, name string) (catalog.Template, bool, error) {
	t, ok := f.templates[name]
	return t, ok, nil
}

func TestCatalogToolExecutorGuards(t *testing.T) {
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1"}
	in := contracts.NormalizedInput{Raw: "check status"}
	cases := []struct {
		name      string
		store     fakeCatalogStore
		intent    string
		wantFault string
		wantSub   string
	}{
		{
			name:      "missing_binding",
			store:     fakeCatalogStore{},
			intent:    "order_lookup",
			wantFault: contracts.FaultData,
			wantSub:   "chưa kích hoạt",
		},
		{
			name: "disabled_binding",
			store: fakeCatalogStore{
				bindings: []catalog.Binding{{ToolName: "order_lookup", TemplateName: "tpl", Enabled: false}},
			},
			intent:    "order_lookup",
			wantFault: contracts.FaultData,
			wantSub:   "chưa kích hoạt",
		},
		{
			name: "ssrf_metadata_blocked",
			store: fakeCatalogStore{
				bindings: []catalog.Binding{{ToolName: "ssrf_probe", TemplateName: "tpl_ssrf", Enabled: true}},
				templates: map[string]catalog.Template{
					"tpl_ssrf": {
						Name:   "tpl_ssrf",
						Kind:   catalog.KindWebhook,
						Config: map[string]any{"url": "http://169.254.169.254/latest/meta-data/", "method": "GET"},
					},
				},
			},
			intent:    "ssrf_probe",
			wantFault: contracts.FaultPolicy,
			wantSub:   "SSRF",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exec := &CatalogToolExecutor{st: tc.store}
			plan := contracts.RoutePlan{Intent: contracts.Intent{Name: tc.intent}}
			_, _, err := exec.ExecuteTool(context.Background(), pr, plan, in)
			if err == nil {
				t.Fatalf("expected error, got nil")
			}
			if got := contracts.FaultOf(err); got != tc.wantFault {
				t.Fatalf("fault = %q, want %q (err=%v)", got, tc.wantFault, err)
			}
			if !strings.Contains(err.Error(), tc.wantSub) {
				t.Fatalf("err = %q, want substring %q", err.Error(), tc.wantSub)
			}
		})
	}
	if d := configTimeout(map[string]any{"timeout_ms": 50}, 10*time.Second); d != time.Second {
		t.Fatalf("min clamp = %v, want 1s", d)
	}
	if d := configTimeout(map[string]any{"timeout_ms": 999999}, 10*time.Second); d != 30*time.Second {
		t.Fatalf("max clamp = %v, want 30s", d)
	}
}
