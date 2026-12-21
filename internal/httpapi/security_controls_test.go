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
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	evalrag "github.com/luannt2002/eais/evals/rag"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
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
	rt := &packloader.Runtime{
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
		"POST /v1/auth/delegate":                 true,
		"POST /v1/auth/delegate/revoke":          true,
		"POST /v1/auth/session-cookie":           true,
		"POST /v1/auth/logout":                   true,
		"POST /v1/rbac/explain":                  true,
		"POST /v1/ask":                           true,
		"POST /v1/ask/stream":                    true,
		"POST /v1/evidence":                      true,
		"POST /v1/mcp":                           true,
		"POST /v1/eval/grade":                    true,
		"POST /v1/eval/redteam":                  true,
		"POST /v1/eval/mcnemar":                  true,
		"POST /v1/eval/compare":                  true,
		"DELETE /v1/rooms/{room_id}/context":     true,
		"POST /v1/ingest":                        true,
		"POST /v1/ingest/upload":                 true,
		"POST /v1/config/lint":                   true,
		"POST /v1/inspect/ingest":                true,
		"POST /v1/inspect/evidence":              true,
		"POST /v1/inspect/verify":                true,
		"POST /v1/approvals":                     true,
		"POST /v1/approvals/{id}/decide":         true,
		"POST /v1/tools/sql/validate":            true,
		"POST /v1/tools/sql/plan":                true,
		"POST /v1/tools/sql/templates/{id}/run":  true,
		"POST /v1/tools/sql/write-preview":       true,
		"DELETE /v1/brief":                       true,
		"DELETE /v1/brief/{key}":                 true,
		"POST /v1/brief/session":                 true,
		"POST /v1/brief/conflicts/{key}/resolve": true,
		"POST /v1/confirm/issue":                 true,
		"POST /v1/confirm/redeem":                true,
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
		if !ok2 || (mwSel.Sel.Name != "adminOnly" && mwSel.Sel.Name != "humanAdminOnly" && mwSel.Sel.Name != "requireCap" && mwSel.Sel.Name != "requireHumanCap" && mwSel.Sel.Name != "requireLevel") {
			t.Errorf("routes.go: mutating route %q must be wrapped in s.adminOnly, s.humanAdminOnly, s.requireCap, s.requireHumanCap, or s.requireLevel (or explicitly allowlisted)", route)
		}
		return true
	})
}

func TestValidateMemberUpsertFailClosed(t *testing.T) {
	pol := policy.New(map[string]policy.RoleDef{
		"admin": {Scope: policy.ScopeAll, Capabilities: []string{"metrics.read"}},
		"staff": {Scope: policy.ScopeAttribute, Capabilities: []string{"ask.knowledge"}},
	})
	cases := []struct {
		name    string
		row     pgstore.TenantMemberRow
		wantErr bool
	}{
		{name: "valid active staff", row: pgstore.TenantMemberRow{Subject: "u-1", Roles: []string{"staff"}, Status: "active"}, wantErr: false},
		{name: "valid default status", row: pgstore.TenantMemberRow{Subject: "u-2", Roles: []string{"staff", "staff"}}, wantErr: false},
		{name: "valid suspended", row: pgstore.TenantMemberRow{Subject: "u-3", Roles: []string{"staff"}, Status: "suspended"}, wantErr: false},
		{name: "unknown status rejected fail-closed", row: pgstore.TenantMemberRow{Subject: "u-4", Roles: []string{"staff"}, Status: "disabled"}, wantErr: true},
		{name: "unknown role rejected", row: pgstore.TenantMemberRow{Subject: "u-5", Roles: []string{"staf"}, Status: "active"}, wantErr: true},
		{name: "empty roles rejected", row: pgstore.TenantMemberRow{Subject: "u-6", Status: "active"}, wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			row := tc.row
			err := validateMemberUpsert(pol, &row)
			if (err != nil) != tc.wantErr {
				t.Fatalf("validateMemberUpsert err=%v, wantErr=%v", err, tc.wantErr)
			}
		})
	}
}

func TestGovernanceComplianceExport(t *testing.T) {
	st := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", st)
	principals := map[string]contracts.Principal{
		"tok-adm": {ID: "u-adm", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"admin"}},
		"tok-mem": {ID: "u-mem", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"member"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	memReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/governance/compliance-export", nil)
	memReq.Header.Set("Authorization", "Bearer tok-mem")
	memResp, err := http.DefaultClient.Do(memReq)
	if err != nil {
		t.Fatalf("member compliance export: %v", err)
	}
	defer memResp.Body.Close()
	if memResp.StatusCode != http.StatusForbidden {
		t.Fatalf("member status = %d, want 403", memResp.StatusCode)
	}

	admReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/governance/compliance-export", nil)
	admReq.Header.Set("Authorization", "Bearer tok-adm")
	admResp, err := http.DefaultClient.Do(admReq)
	if err != nil {
		t.Fatalf("admin compliance export: %v", err)
	}
	defer admResp.Body.Close()
	if admResp.StatusCode != http.StatusOK {
		t.Fatalf("admin status = %d, want 200", admResp.StatusCode)
	}
	var bundle map[string]any
	if err := json.NewDecoder(admResp.Body).Decode(&bundle); err != nil {
		t.Fatalf("decode bundle: %v", err)
	}
	sha, _ := bundle["bundle_sha256"].(string)
	if len(sha) != 64 {
		t.Fatalf("bundle_sha256 = %q, want 64 hex chars", sha)
	}
	chainMap, _ := bundle["audit_chain"].(map[string]any)
	if chainMap["valid"] != true {
		t.Fatalf("audit_chain.valid = %v, want true", chainMap["valid"])
	}

	srv.auditChain = nil
	nilReq, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/governance/compliance-export", nil)
	nilReq.Header.Set("Authorization", "Bearer tok-adm")
	nilResp, err := http.DefaultClient.Do(nilReq)
	if err != nil {
		t.Fatalf("nil auditChain compliance export: %v", err)
	}
	defer nilResp.Body.Close()
	if nilResp.StatusCode != http.StatusServiceUnavailable {
		t.Fatalf("nil auditChain status = %d, want 503", nilResp.StatusCode)
	}
}

func TestWorkspaceHintMiddlewareEnforcement(t *testing.T) {
	st := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", st)
	principals := map[string]contracts.Principal{
		"tok-adm": {ID: "u-adm", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", WorkspaceID: "default", Roles: []string{"admin"}},
		"tok-mem": {ID: "u-mem", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", WorkspaceID: "default", Roles: []string{"member"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	memReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/auth/me", nil)
	memReq.Header.Set("Authorization", "Bearer tok-mem")
	memReq.Header.Set("X-Workspace-Hint", "workgpt")
	memResp, err := http.DefaultClient.Do(memReq)
	if err != nil {
		t.Fatalf("member workspace hint: %v", err)
	}
	defer memResp.Body.Close()
	if memResp.StatusCode != http.StatusForbidden {
		t.Fatalf("member unauthorized workspace hint = %d, want 403", memResp.StatusCode)
	}

	admReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/auth/me", nil)
	admReq.Header.Set("Authorization", "Bearer tok-adm")
	admReq.Header.Set("X-Workspace-Hint", "workgpt")
	admResp, err := http.DefaultClient.Do(admReq)
	if err != nil {
		t.Fatalf("admin workspace hint: %v", err)
	}
	defer admResp.Body.Close()
	if admResp.StatusCode != http.StatusOK {
		t.Fatalf("admin workspace hint = %d, want 200", admResp.StatusCode)
	}
	var body map[string]any
	_ = json.NewDecoder(admResp.Body).Decode(&body)
	if body["active_workspace"] != "workgpt" {
		t.Fatalf("active_workspace = %v, want workgpt", body["active_workspace"])
	}
}

type stubWorkspaceStore struct {
	*memStore
	statuses map[string]string
	members  map[string]pgstore.WorkspaceMemberRow
	allowed  map[string]bool
	agents   map[string]pgstore.AgentRow
	sources  map[string]pgstore.DataSourceRow
	keys     map[string]pgstore.AgentKeyMeta
}

func (s *stubWorkspaceStore) ListAgentDataSources(_ context.Context, _ contracts.TenantID, wid, aid string) ([]pgstore.DataSourceRow, error) {
	var out []pgstore.DataSourceRow
	for _, ds := range s.sources {
		if ds.WorkspaceID == wid && ds.AgentID == aid {
			out = append(out, ds)
		}
	}
	return out, nil
}

func (s *stubWorkspaceStore) GetAgentDataSourceSecret(_ context.Context, _ contracts.TenantID, wid, aid, sid string) (pgstore.DataSourceRow, bool, error) {
	ds, ok := s.sources[wid+"|"+aid+"|"+sid]
	return ds, ok, nil
}

func (s *stubWorkspaceStore) UpsertAgentDataSource(_ context.Context, tid contracts.TenantID, ds pgstore.DataSourceRow) (pgstore.DataSourceRow, error) {
	ds.TenantID = tid
	if ds.Status == "" {
		ds.Status = "active"
	}
	if ds.EncryptedSecret != "" {
		ds.HasSecret = true
	}
	if s.sources == nil {
		s.sources = map[string]pgstore.DataSourceRow{}
	}
	s.sources[ds.WorkspaceID+"|"+ds.AgentID+"|"+ds.SourceID] = ds
	return ds, nil
}

func (s *stubWorkspaceStore) DeleteAgentDataSource(_ context.Context, _ contracts.TenantID, wid, aid, sid string) (int64, error) {
	k := wid + "|" + aid + "|" + sid
	if _, ok := s.sources[k]; !ok {
		return 0, nil
	}
	delete(s.sources, k)
	return 1, nil
}

func (s *stubWorkspaceStore) CreateScopedAgentKey(_ context.Context, tid contracts.TenantID, wid, aid, ownerSub, name string, scopes []string) (pgstore.CreatedAgentKey, error) {
	if s.keys == nil {
		s.keys = map[string]pgstore.AgentKeyMeta{}
	}
	meta := pgstore.AgentKeyMeta{
		ID:          "ak-test01",
		TenantID:    tid,
		WorkspaceID: wid,
		AgentID:     aid,
		OwnerSub:    ownerSub,
		Name:        name,
		KeyPrefix:   "eais_ak_test01",
		Scopes:      scopes,
	}
	s.keys[wid+"|"+aid+"|"+meta.ID] = meta
	return pgstore.CreatedAgentKey{AgentKeyMeta: meta, PlaintextKey: "eais_ak_test01_secret_value"}, nil
}

func (s *stubWorkspaceStore) ListScopedAgentKeys(_ context.Context, _ contracts.TenantID, wid, aid string) ([]pgstore.AgentKeyMeta, error) {
	var out []pgstore.AgentKeyMeta
	for _, k := range s.keys {
		if k.WorkspaceID == wid && k.AgentID == aid {
			out = append(out, k)
		}
	}
	return out, nil
}

func (s *stubWorkspaceStore) RevokeScopedAgentKey(_ context.Context, _ contracts.TenantID, wid, aid, kid string) (int64, error) {
	k := wid + "|" + aid + "|" + kid
	if _, ok := s.keys[k]; !ok {
		return 0, nil
	}
	delete(s.keys, k)
	return 1, nil
}

func (s *stubWorkspaceStore) ListVisibleAgents(_ context.Context, _ contracts.TenantID, wid, _ string, _ int, _ bool) ([]pgstore.AgentRow, error) {
	var out []pgstore.AgentRow
	for _, a := range s.agents {
		if a.WorkspaceID == wid {
			out = append(out, a)
		}
	}
	return out, nil
}

func (s *stubWorkspaceStore) GetAgent(_ context.Context, _ contracts.TenantID, wid, aid string) (pgstore.AgentRow, bool, error) {
	a, ok := s.agents[wid+"|"+aid]
	return a, ok, nil
}

func (s *stubWorkspaceStore) UpsertAgent(_ context.Context, tid contracts.TenantID, a pgstore.AgentRow) (pgstore.AgentRow, error) {
	a.TenantID = tid
	if s.agents == nil {
		s.agents = map[string]pgstore.AgentRow{}
	}
	s.agents[a.WorkspaceID+"|"+a.AgentID] = a
	return a, nil
}

func (s *stubWorkspaceStore) DeleteAgent(_ context.Context, _ contracts.TenantID, wid, aid string) (int64, error) {
	delete(s.agents, wid+"|"+aid)
	return 1, nil
}

func (s *stubWorkspaceStore) LookupMemberOrgPath(_ context.Context, _ contracts.TenantID, _ string) (string, error) {
	return "", nil
}

func (s *stubWorkspaceStore) CanAccessWorkspace(_ context.Context, _ contracts.TenantID, wid, sub string, _ int, _ string, fullScope bool) (bool, error) {
	return fullScope || s.allowed[wid+"|"+sub], nil
}

func (s *stubWorkspaceStore) GetWorkspaceStatus(_ context.Context, _ contracts.TenantID, wid string) (string, bool, error) {
	st, ok := s.statuses[wid]
	return st, ok, nil
}

func (s *stubWorkspaceStore) GetWorkspaceMember(_ context.Context, _ contracts.TenantID, wid, sub string) (pgstore.WorkspaceMemberRow, bool, error) {
	m, ok := s.members[wid+"|"+sub]
	return m, ok, nil
}

func (s *stubWorkspaceStore) ListVisibleWorkspaces(_ context.Context, _ contracts.TenantID, _ string, _ int, _ string, _ bool) ([]pgstore.WorkspaceRow, error) {
	return nil, nil
}

func (s *stubWorkspaceStore) UpsertWorkspace(_ context.Context, _ contracts.TenantID, w pgstore.WorkspaceRow) (pgstore.WorkspaceRow, error) {
	return w, nil
}

func (s *stubWorkspaceStore) DeleteWorkspace(_ context.Context, _ contracts.TenantID, _ string) (int64, error) {
	return 1, nil
}

func (s *stubWorkspaceStore) ListWorkspaceMembers(_ context.Context, _ contracts.TenantID, _ string) ([]pgstore.WorkspaceMemberRow, error) {
	return nil, nil
}

func (s *stubWorkspaceStore) UpsertWorkspaceMember(_ context.Context, tid contracts.TenantID, wid string, m pgstore.WorkspaceMemberRow) (pgstore.WorkspaceMemberRow, error) {
	m.TenantID = tid
	m.WorkspaceID = wid
	s.members[wid+"|"+m.Subject] = m
	return m, nil
}

func (s *stubWorkspaceStore) DeleteWorkspaceMember(_ context.Context, _ contracts.TenantID, wid, sub string) (int64, error) {
	delete(s.members, wid+"|"+sub)
	return 1, nil
}

func TestWorkspaceMemberGuardsAndArchiveLock(t *testing.T) {
	base := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", base)
	appA.RT.Policy = policy.New(map[string]policy.RoleDef{
		"admin":   {Capabilities: []string{policy.CapWorkspacesManage}, Scope: policy.ScopeAll, Level: 100},
		"manager": {Capabilities: []string{policy.CapWorkspacesManage}, Scope: policy.ScopeAttribute, Level: 50},
		"staff":   {Capabilities: []string{"knowledge.read"}, Scope: policy.ScopeAttribute, Level: 10},
	})
	wsStore := &stubWorkspaceStore{
		memStore: base,
		statuses: map[string]string{"sales-ops": "active", "frozen-ws": "archived"},
		allowed:  map[string]bool{"sales-ops|u-mgr": true, "frozen-ws|u-mgr": true},
		members: map[string]pgstore.WorkspaceMemberRow{
			"sales-ops|u-mgr": {Subject: "u-mgr", Roles: []string{"manager"}, RoleLevel: 50, CRUDRights: []string{"create", "read"}},
			"sales-ops|u-adm": {Subject: "u-adm", Roles: []string{"admin"}, RoleLevel: 100, CRUDRights: []string{"create", "read", "update", "delete", "export"}},
		},
	}
	principals := map[string]contracts.Principal{
		"tok-mgr": {ID: "u-mgr", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"manager"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.st = wsStore
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	do := func(method, path, payload string) int {
		t.Helper()
		var body io.Reader
		if payload != "" {
			body = strings.NewReader(payload)
		}
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer tok-mgr")
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		return resp.StatusCode
	}

	if code := do(http.MethodPut, "/v1/workspaces/frozen-ws/members", `{"sso_sub":"u-stf","roles":["staff"],"crud_rights":["read"]}`); code != http.StatusConflict {
		t.Fatalf("archived workspace must reject 409, got %d", code)
	}
	if code := do(http.MethodPut, "/v1/workspaces/sales-ops/members", `{"sso_sub":"u-stf","roles":["staff"],"crud_rights":["delete"]}`); code != http.StatusForbidden {
		t.Fatalf("exceeding caller CRUD rights must reject 403, got %d", code)
	}
	if code := do(http.MethodPut, "/v1/workspaces/sales-ops/members", `{"sso_sub":"u-stf","roles":["admin"],"crud_rights":["read"]}`); code != http.StatusForbidden {
		t.Fatalf("granting higher role level must reject 403, got %d", code)
	}
	if code := do(http.MethodDelete, "/v1/workspaces/sales-ops/members/u-adm", ""); code != http.StatusForbidden {
		t.Fatalf("deleting higher role level member must reject 403, got %d", code)
	}
	if code := do(http.MethodPut, "/v1/workspaces/sales-ops/members", `{"sso_sub":"u-stf","roles":["staff"],"crud_rights":["read"]}`); code != http.StatusOK {
		t.Fatalf("valid manager upsert within ceiling = %d, want 200", code)
	}
}

func TestAgentCRUDGuardsAndCeiling(t *testing.T) {
	base := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", base)
	appA.RT.Policy = policy.New(map[string]policy.RoleDef{
		"admin":   {Capabilities: []string{policy.CapAgentsManage, policy.CapWorkspacesManage}, Scope: policy.ScopeAll, Level: 100},
		"manager": {Capabilities: []string{policy.CapAgentsManage}, Scope: policy.ScopeAttribute, Level: 50},
	})
	wsStore := &stubWorkspaceStore{
		memStore: base,
		statuses: map[string]string{"sales-ops": "active", "frozen-ws": "archived"},
		allowed:  map[string]bool{"sales-ops|u-mgr": true, "frozen-ws|u-mgr": true},
		members: map[string]pgstore.WorkspaceMemberRow{
			"sales-ops|u-mgr": {Subject: "u-mgr", Roles: []string{"manager"}, RoleLevel: 50, CRUDRights: []string{"create", "read"}},
		},
		agents: map[string]pgstore.AgentRow{
			"sales-ops|admin-bot": {WorkspaceID: "sales-ops", AgentID: "admin-bot", Name: "Admin Bot", AgentType: "db_analyst", OwnerSub: "u-adm", OwnerRoleLevel: 100, Status: "draft"},
		},
	}
	principals := map[string]contracts.Principal{
		"tok-mgr": {ID: "u-mgr", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"manager"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.st = wsStore
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	do := func(method, path, payload string) (int, map[string]any) {
		t.Helper()
		var body io.Reader
		if payload != "" {
			body = strings.NewReader(payload)
		}
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer tok-mgr")
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	if code, _ := do(http.MethodPost, "/v1/workspaces/frozen-ws/agents", `{"agent_id":"b1","name":"Bot 1","agent_type":"rag_chatbot"}`); code != http.StatusConflict {
		t.Fatalf("archived workspace agent create must reject 409, got %d", code)
	}
	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents", `{"agent_id":"b2","name":"Bot 2","agent_type":"db_analyst","crud_rights":["delete"]}`); code != http.StatusForbidden {
		t.Fatalf("agent exceeding creator CRUD ceiling must reject 403, got %d", code)
	}
	if code, _ := do(http.MethodDelete, "/v1/workspaces/sales-ops/agents/admin-bot", ""); code != http.StatusForbidden {
		t.Fatalf("deleting higher-level owner bot must reject 403, got %d", code)
	}
	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents", `{"agent_id":"bad-type","name":"Bad","agent_type":"worker_agent"}`); code != http.StatusBadRequest {
		t.Fatalf("removed agent_type worker_agent must reject 400, got %d", code)
	}
	code, created := do(http.MethodPost, "/v1/workspaces/sales-ops/agents", `{"agent_id":"sales-bot","name":"Sales Bot","agent_type":"rag_chatbot"}`)
	if code != http.StatusOK || created["status"] != "draft" {
		t.Fatalf("minimal 3-field init bot = %d body=%+v, want 200 draft", code, created)
	}
	if code, _ := do(http.MethodPut, "/v1/workspaces/sales-ops/agents/sales-bot", `{"status":"active"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("activating rag_chatbot without file/url source must reject 422, got %d", code)
	}
	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/sales-bot/sources/test-db", `{"host":"127.0.0.1","database":"x","user":"u"}`); code != http.StatusBadRequest {
		t.Fatalf("test-db on rag_chatbot must reject 400, got %d", code)
	}
	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/sales-bot/sources", `{"source_id":"ssrf-url","name":"SSRF","source_type":"url","config":{"url":"http://169.254.169.254/latest/meta-data"}}`); code != http.StatusBadRequest {
		t.Fatalf("SSRF metadata URL on rag_chatbot must reject 400, got %d", code)
	}
}

func TestAgentSourcesReadinessAndScopedKeys(t *testing.T) {
	t.Setenv("EAIS_BYOK_KEK", "0123456789abcdef0123456789abcdef0123456789abcdef")
	base := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", base)
	appA.RT.Policy = policy.New(map[string]policy.RoleDef{
		"manager": {Capabilities: []string{policy.CapAgentsManage}, Scope: policy.ScopeAttribute, Level: 50},
	})
	wsStore := &stubWorkspaceStore{
		memStore: base,
		statuses: map[string]string{"sales-ops": "active"},
		allowed:  map[string]bool{"sales-ops|u-mgr": true},
		members: map[string]pgstore.WorkspaceMemberRow{
			"sales-ops|u-mgr": {Subject: "u-mgr", Roles: []string{"manager"}, RoleLevel: 50, CRUDRights: []string{"create", "read"}},
		},
		agents: map[string]pgstore.AgentRow{
			"sales-ops|bi-bot": {
				WorkspaceID: "sales-ops", AgentID: "bi-bot", Name: "BI Analyst",
				AgentType: "db_analyst", CRUDRights: []string{"read"},
				OwnerSub: "u-mgr", OwnerRoleLevel: 50, Status: "draft",
			},
		},
	}
	principals := map[string]contracts.Principal{
		"tok-mgr": {ID: "u-mgr", Kind: contracts.PrincipalUser, TenantID: "tenant-alpha", Roles: []string{"manager"}},
	}
	srv := newServer(appA, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.st = wsStore
	ts := httptest.NewServer(srv.handler())
	defer ts.Close()

	do := func(method, path, payload string) (int, map[string]any) {
		t.Helper()
		var body io.Reader
		if payload != "" {
			body = strings.NewReader(payload)
		}
		req, _ := http.NewRequest(method, ts.URL+path, body)
		req.Header.Set("Authorization", "Bearer tok-mgr")
		if payload != "" {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatalf("%s %s: %v", method, path, err)
		}
		defer resp.Body.Close()
		var out map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&out)
		return resp.StatusCode, out
	}

	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/bi-bot/sources", `{"source_id":"doc-1","name":"PDF","source_type":"file"}`); code != http.StatusBadRequest {
		t.Fatalf("db_analyst rejecting file source must return 400, got %d", code)
	}
	if code, _ := do(http.MethodPut, "/v1/workspaces/sales-ops/agents/bi-bot", `{"status":"active"}`); code != http.StatusUnprocessableEntity {
		t.Fatalf("activating db_analyst without database source must return 422, got %d", code)
	}
	code, src := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/bi-bot/sources", `{"source_id":"crm-pg","name":"CRM PG","source_type":"database","engine":"postgres","config":{"dsn_host":"db:5432/crm"},"secret":"s3cr3t-pass"}`)
	if code != http.StatusOK || src["has_secret"] != true {
		t.Fatalf("attach database source = %d body=%+v, want 200 has_secret=true", code, src)
	}
	if _, leaked := src["encrypted_secret"]; leaked {
		t.Fatalf("encrypted_secret must never be serialized to JSON response")
	}
	if code, upd := do(http.MethodPut, "/v1/workspaces/sales-ops/agents/bi-bot", `{"status":"active"}`); code != http.StatusOK || upd["status"] != "active" {
		t.Fatalf("activating db_analyst with database source = %d body=%+v, want 200 active", code, upd)
	}
	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/bi-bot/keys", `{"name":"Over-scoped Key","scopes":["create","read"]}`); code != http.StatusForbidden {
		t.Fatalf("scoped key exceeding bot crud_rights must return 403, got %d", code)
	}
	code, key := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/bi-bot/keys", `{"name":"Webchat Key","scopes":["read"]}`)
	if code != http.StatusOK || !strings.HasPrefix(key["api_key"].(string), "eais_ak_") {
		t.Fatalf("create scoped bot key = %d body=%+v, want 200 with eais_ak_ plaintext", code, key)
	}
	if code, _ := do(http.MethodDelete, "/v1/workspaces/sales-ops/agents/bi-bot/keys/ak-test01", ""); code != http.StatusOK {
		t.Fatalf("revoke scoped bot key = %d, want 200", code)
	}
	if code, _ := do(http.MethodPost, "/v1/workspaces/sales-ops/agents/bi-bot/sources/test-db", `{"host":"127.0.0.1","database":"crm","user":"ro"}`); code != http.StatusBadRequest {
		t.Fatalf("test-db without explicit port must reject 400 (no hardcoded 5432), got %d", code)
	}
	code, delRes := do(http.MethodDelete, "/v1/workspaces/sales-ops/agents/bi-bot/sources/crm-pg", "")
	if code != http.StatusOK || delRes["demoted_to_draft"] != true {
		t.Fatalf("deleting last source of active bot = %d body=%+v, want 200 demoted_to_draft=true", code, delRes)
	}
	if got := wsStore.agents["sales-ops|bi-bot"].Status; got != "draft" {
		t.Fatalf("bot status after deleting last source = %q, want draft", got)
	}
}
