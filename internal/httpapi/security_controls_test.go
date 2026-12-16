package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"go/ast"
	"go/parser"
	"go/token"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/pipeline"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant"
	"github.com/luannt2002/eais/core/tenant/meta"
	evalrag "github.com/luannt2002/eais/evals/rag"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
)

func buildMinimalTenantApp(t *testing.T, tenantID string, st *memStore) *runtime.App {
	t.Helper()
	pol := policy.New(map[string]policy.RoleDef{
		"admin": {
			Capabilities: []string{policy.CapMetricsRead, "knowledge.read"},
			Scope:        policy.ScopeAll,
		},
		"member": {
			Capabilities: []string{"knowledge.read"},
			Scope:        policy.ScopeAttribute,
		},
	})
	rt := &tenant.Runtime{
		Meta:        meta.Meta{Tenant: tenantID, Timezone: "Asia/Ho_Chi_Minh"},
		Policy:      pol,
		Location:    time.UTC,
		PackVersion: "v1-" + tenantID,
	}
	a := &runtime.App{
		RT:       rt,
		Store:    st,
		DataRoot: t.TempDir(),
		Log:      slog.New(slog.NewTextHandler(io.Discard, nil)),
	}
	a.SetAsk("data-v1-" + tenantID)
	return a
}

func TestMultiTenantRoutingAndIsolation(t *testing.T) {
	st := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", st)
	appB := buildMinimalTenantApp(t, "tenant-beta", st)

	principals := map[string]contracts.Principal{
		"tok-a": {ID: "user-a", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"admin"}},
		"tok-b": {ID: "user-b", Kind: contracts.PrincipalUser, TenantID: "tenant-beta", Roles: []string{"member"}},
		"tok-x": {ID: "user-x", Kind: contracts.PrincipalUser, TenantID: "tenant-unknown", Roles: []string{"admin"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	if err := srv.tenants.Register(appB); err != nil {
		t.Fatalf("register tenant-beta: %v", err)
	}
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	for _, tc := range []struct {
		name       string
		token      string
		wantStatus int
		wantTenant string
		wantScope  bool
	}{
		{"tenant-alpha admin", "tok-a", http.StatusOK, "tenant-alpha", true},
		{"tenant-beta member", "tok-b", http.StatusOK, "tenant-beta", false},
		{"unknown tenant rejected", "tok-x", http.StatusForbidden, "", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			req, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/auth/me", nil)
			req.Header.Set("Authorization", "Bearer "+tc.token)
			resp, err := http.DefaultClient.Do(req)
			if err != nil {
				t.Fatalf("GET /v1/auth/me: %v", err)
			}
			defer resp.Body.Close()
			if resp.StatusCode != tc.wantStatus {
				t.Fatalf("status = %d, want %d", resp.StatusCode, tc.wantStatus)
			}
			if tc.wantStatus == http.StatusOK {
				var body map[string]any
				if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
					t.Fatalf("decode: %v", err)
				}
				if got := body["active_tenant"]; got != tc.wantTenant {
					t.Fatalf("active_tenant = %v, want %s", got, tc.wantTenant)
				}
				if got := body["scope_all"]; got != tc.wantScope {
					t.Fatalf("scope_all = %v, want %v", got, tc.wantScope)
				}
			}
		})
	}
}

func TestHITLApprovalsInboxAndFourEyes(t *testing.T) {
	st := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", st)
	principals := map[string]contracts.Principal{
		"tok-req":  {ID: "staff-1", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"member"}},
		"tok-adm1": {ID: "admin-1", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"admin"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	submitReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/approvals",
		strings.NewReader(`{"action":"delete_doc","summary":"Remove obsolete SOP v1"}`))
	submitReq.Header.Set("Authorization", "Bearer tok-req")
	submitReq.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(submitReq)
	if err != nil {
		t.Fatalf("submit approval: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("submit status = %d, want 201", resp.StatusCode)
	}
	var created approvals.Record
	if err := json.NewDecoder(resp.Body).Decode(&created); err != nil {
		t.Fatalf("decode created: %v", err)
	}
	if created.ID == "" || created.Status != approvals.StatusPending {
		t.Fatalf("unexpected created record: %+v", created)
	}

	selfReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/approvals",
		strings.NewReader(`{"action":"export_all","summary":"Self approval test"}`))
	selfReq.Header.Set("Authorization", "Bearer tok-adm1")
	selfReq.Header.Set("Content-Type", "application/json")
	selfResp, _ := http.DefaultClient.Do(selfReq)
	var selfRec approvals.Record
	_ = json.NewDecoder(selfResp.Body).Decode(&selfRec)
	selfResp.Body.Close()

	selfDecide, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/approvals/"+selfRec.ID+"/decide",
		strings.NewReader(`{"decision":"approve","reason":"self"}`))
	selfDecide.Header.Set("Authorization", "Bearer tok-adm1")
	selfDecide.Header.Set("Content-Type", "application/json")
	sdResp, _ := http.DefaultClient.Do(selfDecide)
	sdResp.Body.Close()
	if sdResp.StatusCode != http.StatusForbidden {
		t.Fatalf("self-approval status = %d, want 403 (4-eyes principle)", sdResp.StatusCode)
	}

	decideReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/approvals/"+created.ID+"/decide",
		strings.NewReader(`{"decision":"approve","reason":"verified by manager"}`))
	decideReq.Header.Set("Authorization", "Bearer tok-adm1")
	decideReq.Header.Set("Content-Type", "application/json")
	dResp, err := http.DefaultClient.Do(decideReq)
	if err != nil {
		t.Fatalf("decide approval: %v", err)
	}
	defer dResp.Body.Close()
	if dResp.StatusCode != http.StatusOK {
		t.Fatalf("decide status = %d, want 200", dResp.StatusCode)
	}
	var decided approvals.Record
	_ = json.NewDecoder(dResp.Body).Decode(&decided)
	if decided.Status != approvals.StatusApproved || decided.DecidedBy != "admin-1" {
		t.Fatalf("unexpected decided record: %+v", decided)
	}

	dupReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/approvals/"+created.ID+"/decide",
		strings.NewReader(`{"decision":"reject"}`))
	dupReq.Header.Set("Authorization", "Bearer tok-adm1")
	dupReq.Header.Set("Content-Type", "application/json")
	dupResp, _ := http.DefaultClient.Do(dupReq)
	dupResp.Body.Close()
	if dupResp.StatusCode != http.StatusConflict {
		t.Fatalf("double decide status = %d, want 409", dupResp.StatusCode)
	}
}

func TestPrometheusMetricsAndAuditChainVerification(t *testing.T) {
	st := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", st)
	principals := map[string]contracts.Principal{
		"tok-adm": {ID: "admin-1", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"admin"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.metrics.Record("tenant-alpha", "RESOLVED", 15*time.Millisecond, false)
	_, _ = srv.auditChain.Append(context.Background(), "tenant-alpha", "tr-1", "ask", map[string]any{"outcome": "RESOLVED"}, time.Now().UTC())
	_, _ = srv.auditChain.Append(context.Background(), "tenant-alpha", "tr-2", "ask", map[string]any{"outcome": "OUT_OF_SCOPE"}, time.Now().UTC())
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	mReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/metrics?format=prometheus", nil)
	mReq.Header.Set("Authorization", "Bearer tok-adm")
	mResp, err := http.DefaultClient.Do(mReq)
	if err != nil {
		t.Fatalf("GET prometheus metrics: %v", err)
	}
	defer mResp.Body.Close()
	if mResp.StatusCode != http.StatusOK {
		t.Fatalf("metrics status = %d, want 200", mResp.StatusCode)
	}
	raw, _ := io.ReadAll(mResp.Body)
	if !strings.Contains(string(raw), `eais_requests_total{tenant="tenant-alpha"} 1`) {
		t.Fatalf("unexpected prometheus payload:\n%s", string(raw))
	}

	cReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/audit/chain", nil)
	cReq.Header.Set("Authorization", "Bearer tok-adm")
	cResp, err := http.DefaultClient.Do(cReq)
	if err != nil {
		t.Fatalf("GET audit chain: %v", err)
	}
	defer cResp.Body.Close()
	if cResp.StatusCode != http.StatusOK {
		t.Fatalf("audit chain status = %d, want 200", cResp.StatusCode)
	}
	var chain map[string]any
	_ = json.NewDecoder(cResp.Body).Decode(&chain)
	if chain["valid"] != true || int(chain["count"].(float64)) != 2 || chain["head_hash"] == "" {
		t.Fatalf("unexpected audit chain response: %+v", chain)
	}
}

func TestFailureFlywheelToVerifyRelease(t *testing.T) {
	dir := t.TempDir()
	failPath := filepath.Join(dir, "failures.jsonl")
	var buf bytes.Buffer
	rec := traces.NewFailureRecorder(&buf, nil)
	pr := contracts.Principal{ID: "u1", TenantID: "t1"}
	rec.RecordFromResponse("tr-1", pr, "v1", "Giá gói chăm sóc da bao nhiêu?", contracts.AskResponse{Outcome: contracts.OutcomeInsufficientEvidence})
	rec.RecordFromResponse("tr-2", pr, "v1", "Giá gói chăm sóc da bao nhiêu?", contracts.AskResponse{Outcome: contracts.OutcomeInsufficientEvidence})
	rec.RecordFromResponse("tr-3", pr, "v1", "Chính sách bảo hành lốp xe?", contracts.AskResponse{Outcome: contracts.OutcomeSystemFailure})
	if err := os.WriteFile(failPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write failures: %v", err)
	}
	probes, err := evalrag.LoadFailureProbes(failPath)
	if err != nil {
		t.Fatalf("loadFailureProbes: %v", err)
	}
	if len(probes) != 2 {
		t.Fatalf("got %d deduplicated probes, want 2: %+v", len(probes), probes)
	}
	if probes[0].Category != "failure_flywheel" {
		t.Fatalf("unexpected probe category: %s", probes[0].Category)
	}
}

type stubPipelineRewriter struct{ rewritten string }

func (s stubPipelineRewriter) Rewrite(_ context.Context, _ pipeline.RewriteRequest) (pipeline.RewriteResult, error) {
	return pipeline.RewriteResult{Questions: []string{s.rewritten}}, nil
}

type stubLowThenHighRetriever struct{ calls int }

func (s *stubLowThenHighRetriever) Retrieve(_ context.Context, _ contracts.Principal, query string, _ int) ([]contracts.Evidence, error) {
	s.calls++
	if strings.Contains(query, "expanded") {
		return []contracts.Evidence{{ID: "ev-high", Text: "matched", Confidence: 0.92}}, nil
	}
	return []contracts.Evidence{{ID: "ev-low", Text: "weak", Confidence: 0.30}}, nil
}

func TestWrapKnowledgeWithCRAG(t *testing.T) {
	base := &stubLowThenHighRetriever{}
	wrapped := runtime.WrapKnowledgeWithCRAG(base, runtime.EnterpriseRAGConfig{CRAGEnabled: true, CRAGConfidentHigh: 0.65}, stubPipelineRewriter{rewritten: "expanded query"})
	ev, err := wrapped.Retrieve(context.Background(), contracts.Principal{ID: "u1", TenantID: "t1"}, "vague query", 3)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if base.calls < 2 || len(ev) == 0 || ev[0].ID != "ev-high" {
		t.Fatalf("expected CRAG 1-hop recovery, calls=%d ev=%+v", base.calls, ev)
	}
}

func TestMutatingRoutesEnforceRBACMiddleware(t *testing.T) {
	nonAdminAllowed := map[string]bool{
		"POST /v1/auth/delegate":                true,
		"POST /v1/auth/delegate/revoke":         true,
		"POST /v1/auth/session-cookie":          true,
		"POST /v1/auth/logout":                  true,
		"POST /v1/ask":                          true,
		"POST /v1/ask/stream":                   true,
		"POST /v1/evidence":                     true,
		"POST /v1/mcp":                          true,
		"POST /v1/eval/grade":                   true,
		"POST /v1/eval/redteam":                 true,
		"POST /v1/eval/mcnemar":                 true,
		"POST /v1/eval/compare":                 true,
		"DELETE /v1/rooms/{room_id}/context":    true,
		"POST /v1/ingest":                       true,
		"POST /v1/ingest/upload":                true,
		"POST /v1/config/lint":                  true,
		"POST /v1/inspect/ingest":               true,
		"POST /v1/inspect/evidence":             true,
		"POST /v1/inspect/verify":               true,
		"POST /v1/approvals":                    true,
		"POST /v1/approvals/{id}/decide":        true,
		"POST /v1/tools/sql/validate":           true,
		"POST /v1/tools/sql/plan":               true,
		"POST /v1/tools/sql/templates/{id}/run": true,
		"POST /v1/tools/sql/write-preview":      true,
	}
	fset := token.NewFileSet()
	file, err := parser.ParseFile(fset, "routes.go", nil, 0)
	if err != nil {
		t.Fatalf("parse routes.go: %v", err)
	}
	ast.Inspect(file, func(n ast.Node) bool {
		call, ok := n.(*ast.CallExpr)
		if !ok || len(call.Args) != 2 {
			return true
		}
		sel, ok := call.Fun.(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HandleFunc" {
			return true
		}
		lit, ok := call.Args[0].(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		route, _ := strconv.Unquote(lit.Value)
		if !strings.HasPrefix(route, "POST ") && !strings.HasPrefix(route, "PUT ") && !strings.HasPrefix(route, "DELETE ") {
			return true
		}
		if nonAdminAllowed[route] {
			return true
		}
		mwCall, ok := call.Args[1].(*ast.CallExpr)
		if !ok {
			t.Errorf("routes.go: mutating route %q must be wrapped in s.adminOnly or s.humanAdminOnly (or explicitly allowlisted)", route)
			return true
		}
		mwSel, ok2 := mwCall.Fun.(*ast.SelectorExpr)
		if !ok2 || (mwSel.Sel.Name != "adminOnly" && mwSel.Sel.Name != "humanAdminOnly") {
			t.Errorf("routes.go: mutating route %q must be wrapped in s.adminOnly or s.humanAdminOnly (or explicitly allowlisted)", route)
		}
		return true
	})
}
