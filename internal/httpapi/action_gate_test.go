package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/execution/toolcalling/catalog"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
)

type fakeToolCatalogMemStore struct {
	runtime.Store
	tpls     map[string]catalog.Template
	bindings map[contracts.TenantID][]catalog.Binding
	pricing  map[string]pgstore.ModelPricing
}

func (f *fakeToolCatalogMemStore) ListToolTemplates(_ context.Context) ([]catalog.Template, error) {
	out := make([]catalog.Template, 0, len(f.tpls))
	for _, t := range f.tpls {
		out = append(out, t)
	}
	return out, nil
}

func (f *fakeToolCatalogMemStore) GetToolTemplate(_ context.Context, name string) (catalog.Template, bool, error) {
	t, ok := f.tpls[name]
	return t, ok, nil
}

func (f *fakeToolCatalogMemStore) UpsertToolTemplate(_ context.Context, tpl catalog.Template) (catalog.Template, error) {
	f.tpls[tpl.Name] = tpl
	return tpl, nil
}

func (f *fakeToolCatalogMemStore) DeleteToolTemplate(_ context.Context, name string) error {
	delete(f.tpls, name)
	return nil
}

func (f *fakeToolCatalogMemStore) ListTenantToolBindings(_ context.Context, tenantID contracts.TenantID) ([]catalog.Binding, error) {
	return f.bindings[tenantID], nil
}

func (f *fakeToolCatalogMemStore) UpsertTenantToolBinding(_ context.Context, tenantID contracts.TenantID, b catalog.Binding) (catalog.Binding, error) {
	f.bindings[tenantID] = append(f.bindings[tenantID], b)
	return b, nil
}

func (f *fakeToolCatalogMemStore) DeleteTenantToolBinding(_ context.Context, tenantID contracts.TenantID, toolName string) error {
	return nil
}

func (f *fakeToolCatalogMemStore) GetModelPricing(_ context.Context, modelID string) (pgstore.ModelPricing, bool, error) {
	p, ok := f.pricing[modelID]
	return p, ok, nil
}

func TestToolBindingExecuteOneEyeConfirmAndExecuteAtomic(t *testing.T) {
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"*"}, Scope: "all"})
	secret := bytes.Repeat([]byte("k"), 32)
	confirmSvc, err := approvals.NewConfirmService(secret, 5*time.Minute, nil, nil)
	if err != nil {
		t.Fatal(err)
	}
	st := &fakeToolCatalogMemStore{
		tpls: map[string]catalog.Template{
			"notify_tpl": {Name: "notify_tpl", Kind: "webhook", Config: map[string]any{"requires_confirmation": true}},
		},
		bindings: map[contracts.TenantID][]catalog.Binding{
			"t1": {{ToolName: "notify_ops", TemplateName: "notify_tpl", Enabled: true}},
		},
		pricing: map[string]pgstore.ModelPricing{
			"sql-model-fast": {ModelID: "sql-model-fast", InputPer1MUSD: 0.25, OutputPer1MUSD: 1.00},
		},
	}
	chain := traces.NewMemoryAuditChainStore(64)
	s := &server{
		runtimeState: runtimeState{
			app: &runtime.App{RT: &packloader.Runtime{Policy: pol, Meta: meta.Meta{Tenant: "t1"}}},
			st:  st,
		},
		govState: govState{
			confirm:    confirmSvc,
			auditChain: chain,
		},
	}
	admin := contracts.Principal{ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}

	resolved := s.resolveSQLPricing(context.Background(), "sql-model-fast")
	if resolved.promptPer1M != "0.25" || resolved.completionPer1M != "1" {
		t.Fatalf("expected pricing table override, got %+v", resolved)
	}

	req1 := httptest.NewRequest(http.MethodPost, "/v1/tools/execute/notify_ops", strings.NewReader(`{"arguments":"{\"msg\":\"hi\"}","dry_run":true}`))
	req1.SetPathValue("tool_name", "notify_ops")
	rec1 := httptest.NewRecorder()
	s.toolBindingExecute(rec1, req1, admin)
	if rec1.Code != http.StatusAccepted {
		t.Fatalf("expected 202 CONFIRMATION_REQUIRED, got %d (%s)", rec1.Code, rec1.Body.String())
	}
	var issued struct {
		Status       string `json:"status"`
		ConfirmToken string `json:"confirm_token"`
	}
	if err := json.Unmarshal(rec1.Body.Bytes(), &issued); err != nil || issued.Status != "CONFIRMATION_REQUIRED" || issued.ConfirmToken == "" {
		t.Fatalf("unexpected confirmation challenge: %s", rec1.Body.String())
	}

	tamperedBody := `{"arguments":"{\"msg\":\"tampered\"}","dry_run":true,"confirm_token":"` + issued.ConfirmToken + `"}`
	reqTamper := httptest.NewRequest(http.MethodPost, "/v1/tools/execute/notify_ops", strings.NewReader(tamperedBody))
	reqTamper.SetPathValue("tool_name", "notify_ops")
	recTamper := httptest.NewRecorder()
	s.toolBindingExecute(recTamper, reqTamper, admin)
	if recTamper.Code != http.StatusConflict {
		t.Fatalf("expected 409 ErrParamsChanged on tampered args, got %d (%s)", recTamper.Code, recTamper.Body.String())
	}

	req2 := httptest.NewRequest(http.MethodPost, "/v1/tools/execute/notify_ops", strings.NewReader(`{"arguments":"{\"msg\":\"hi\"}","dry_run":true}`))
	req2.SetPathValue("tool_name", "notify_ops")
	rec2 := httptest.NewRecorder()
	s.toolBindingExecute(rec2, req2, admin)
	if err := json.Unmarshal(rec2.Body.Bytes(), &issued); err != nil || issued.ConfirmToken == "" {
		t.Fatalf("re-issue failed: %s", rec2.Body.String())
	}

	okBody := `{"arguments":"{\"msg\":\"hi\"}","dry_run":true,"confirm_token":"` + issued.ConfirmToken + `"}`
	reqExec := httptest.NewRequest(http.MethodPost, "/v1/tools/execute/notify_ops", strings.NewReader(okBody))
	reqExec.SetPathValue("tool_name", "notify_ops")
	recExec := httptest.NewRecorder()
	s.toolBindingExecute(recExec, reqExec, admin)
	if recExec.Code != http.StatusOK || !strings.Contains(recExec.Body.String(), `"EXECUTED"`) {
		t.Fatalf("expected 200 EXECUTED via ConfirmAndExecute, got %d (%s)", recExec.Code, recExec.Body.String())
	}

	reqReplay := httptest.NewRequest(http.MethodPost, "/v1/tools/execute/notify_ops", strings.NewReader(okBody))
	reqReplay.SetPathValue("tool_name", "notify_ops")
	recReplay := httptest.NewRecorder()
	s.toolBindingExecute(recReplay, reqReplay, admin)
	if recReplay.Code != http.StatusNotFound {
		t.Fatalf("expected 404 ErrUnknown on token replay, got %d (%s)", recReplay.Code, recReplay.Body.String())
	}
}

func TestApprovalsDecideVaultSQLWriteFailFastAndAuditChain(t *testing.T) {
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"*"}, Scope: "all"})
	packs := nl2sql.NewSQLPackStore()
	packs.Save(nl2sql.ScopeKey("t1", ""), nl2sql.SQLPack{
		Tenant:        "t1",
		AllowedTables: []string{"orders"},
		EncryptedDSN:  "v1:invalid-ciphertext",
	})
	chain := traces.NewMemoryAuditChainStore(64)
	s := &server{
		runtimeState: runtimeState{app: &runtime.App{RT: &packloader.Runtime{Policy: pol, Meta: meta.Meta{Tenant: "t1"}}}},
		govState: govState{
			approvals:  approvals.NewMemoryStore(16),
			auditChain: chain,
		},
		sqlState: sqlState{sqlPacks: packs},
	}
	t.Setenv("EAIS_BYOK_KEK", "")

	rec, err := s.approvals.Submit(context.Background(), "t1", "u-maker", "sql.write:upd_order", "Update order", map[string]any{
		"rendered_write":  "UPDATE orders SET status = $1 WHERE id = $2",
		"write_args":      []any{"active", int64(42)},
		"allowed_tables":  []string{"orders"},
		"connection_mode": "vault",
	})
	if err != nil {
		t.Fatal(err)
	}
	approver := contracts.Principal{ID: "u-checker", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	req := httptest.NewRequest(http.MethodPost, "/v1/approvals/"+rec.ID+"/decide", strings.NewReader(`{"decision":"approve","reason":"verified"}`))
	req.SetPathValue("id", rec.ID)
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	s.approvalsDecide(w, req, approver)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), "execution_error") {
		t.Fatalf("expected fail-fast vault decrypt execution_error, got %d (%s)", w.Code, w.Body.String())
	}
	entries, err := chain.Rows(context.Background(), "t1")
	if err != nil || len(entries) < 2 {
		t.Fatalf("expected SHA-256 audit chain entries for approval and sql.write_after_approval, got %d err=%v", len(entries), err)
	}
	if mismatches := traces.VerifyAuditChain(entries); len(mismatches) != 0 {
		t.Fatalf("expected SHA-256 audit chain valid, got mismatches=%+v", mismatches)
	}
}
