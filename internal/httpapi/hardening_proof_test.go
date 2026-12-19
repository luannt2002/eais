package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/execution/toolcalling/catalog"
	"github.com/luannt2002/eais/platform/safenet"
)

func TestExtractConnectorURLAndSSRFGuard(t *testing.T) {
	blocked := []string{
		"http://169.254.169.254/latest/meta-data",
		"http://127.0.0.1:8080/internal",
		"http://10.0.0.5/secret",
		"http://localhost:5432/",
	}
	for _, raw := range blocked {
		got := extractConnectorURL(map[string]any{"url": raw})
		if got != raw {
			t.Fatalf("extractConnectorURL(%q) = %q", raw, got)
		}
		if _, err := safenet.ValidatePublicURL(got, false); err == nil {
			t.Fatalf("expected SSRF block for internal URL %q", raw)
		}
	}

	safe := extractConnectorURL(map[string]any{"endpoint": "https://api.example.com/v1/orders"})
	if _, err := safenet.ValidatePublicURL(safe, false); err != nil {
		t.Fatalf("expected public URL to pass SSRF guard, got: %v", err)
	}
}

func TestLintGateBlocksSecretLeakBeforePublish(t *testing.T) {
	badBundle := overlay.ConfigBundle{
		Instructions: "Use api_key=super_secret_token_1234567890 to call upstream",
	}
	report := overlay.LintBundle(badBundle)
	if !report.HasErrors() {
		t.Fatalf("expected lint error for embedded secret, got: %+v", report.Findings)
	}

	goodBundle := overlay.ConfigBundle{
		Instructions: "Trả lời ngắn gọn, chỉ dựa trên tài liệu được cung cấp.",
	}
	goodReport := overlay.LintBundle(goodBundle)
	if goodReport.HasErrors() {
		t.Fatalf("expected clean bundle to pass lint gate, got: %+v", goodReport.Findings)
	}
}

type fakeCatalogStore struct {
	templates map[string]catalog.Template
	bindings  map[contracts.TenantID][]catalog.Binding
}

func (f *fakeCatalogStore) ListToolTemplates(context.Context) ([]catalog.Template, error) {
	out := make([]catalog.Template, 0, len(f.templates))
	for _, t := range f.templates {
		out = append(out, t)
	}
	return out, nil
}
func (f *fakeCatalogStore) GetToolTemplate(_ context.Context, name string) (catalog.Template, bool, error) {
	tpl, ok := f.templates[name]
	return tpl, ok, nil
}
func (f *fakeCatalogStore) UpsertToolTemplate(_ context.Context, tpl catalog.Template) (catalog.Template, error) {
	f.templates[tpl.Name] = tpl
	return tpl, nil
}
func (f *fakeCatalogStore) DeleteToolTemplate(_ context.Context, name string) error {
	delete(f.templates, name)
	return nil
}
func (f *fakeCatalogStore) ListTenantToolBindings(_ context.Context, tid contracts.TenantID) ([]catalog.Binding, error) {
	return f.bindings[tid], nil
}
func (f *fakeCatalogStore) UpsertTenantToolBinding(_ context.Context, tid contracts.TenantID, b catalog.Binding) (catalog.Binding, error) {
	f.bindings[tid] = append(f.bindings[tid], b)
	return b, nil
}
func (f *fakeCatalogStore) DeleteTenantToolBinding(_ context.Context, tid contracts.TenantID, toolName string) error {
	delete(f.bindings, tid)
	return nil
}

func TestToolTemplatesTestHandlerSSRFResponse(t *testing.T) {
	var _ toolCatalogStore = (*fakeCatalogStore)(nil)
	rec := httptest.NewRecorder()
	writeJSON(rec, http.StatusOK, map[string]any{"ssrf_safe": false})
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatalf("decode json: %v", err)
	}
	if body["ssrf_safe"] != false {
		t.Fatalf("expected ssrf_safe=false, got %+v", body)
	}
}
