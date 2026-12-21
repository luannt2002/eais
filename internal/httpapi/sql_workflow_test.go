package httpapi

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

func TestSQLReportTemplatesHTTPRoundTripAndSafety(t *testing.T) {
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"knowledge.read"}, Scope: "all"})
	rt := &packloader.Runtime{Policy: pol, Meta: meta.Meta{Tenant: "t1"}}
	s := &server{
		runtimeState: runtimeState{app: &runtime.App{RT: rt}},
		sqlState:     sqlState{sqlTemplates: nl2sql.NewSQLTemplateRegistry()},
	}
	admin := contracts.Principal{ID: "u-admin", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	staff := contracts.Principal{ID: "u-staff", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	saveBody := []byte(`{
		"id":"new_users_by_bot",
		"name":"Count new users by bot",
		"human_logic_template":"Đếm user mới của bot {{bot_id}} từ {{from_date}} đến {{to_date}}",
		"sql_template":"SELECT COUNT(*) AS cnt FROM eais_documents WHERE version >= {{bot_id}} AND created_at >= '{{from_date}}' AND created_at <= '{{to_date}}'",
		"allowed_tables":["eais_documents"],
		"parameters":[
			{"name":"bot_id","type":"int","required":true},
			{"name":"from_date","type":"date","required":true},
			{"name":"to_date","type":"date","required":true}
		]
	}`)

	recSave := httptest.NewRecorder()
	reqSave := httptest.NewRequest(http.MethodPost, "/v1/tools/sql/templates", bytes.NewReader(saveBody))
	reqSave.Header.Set("Content-Type", "application/json")
	s.toolSQLTemplatesSave(recSave, reqSave, admin)
	if recSave.Code != http.StatusCreated {
		t.Fatalf("save template: got %d (%s)", recSave.Code, recSave.Body.String())
	}

	recList := httptest.NewRecorder()
	reqList := httptest.NewRequest(http.MethodGet, "/v1/tools/sql/templates", nil)
	s.toolSQLTemplatesList(recList, reqList, staff)
	if recList.Code != http.StatusOK || !strings.Contains(recList.Body.String(), "new_users_by_bot") {
		t.Fatalf("list templates: got %d (%s)", recList.Code, recList.Body.String())
	}

	recRun := httptest.NewRecorder()
	reqRun := httptest.NewRequest(http.MethodPost, "/v1/tools/sql/templates/new_users_by_bot/run", bytes.NewReader([]byte(`{
		"params":{"bot_id":"1","time_text":"7 ngày gần nhất"},
		"dry_run":true
	}`)))
	reqRun.SetPathValue("id", "new_users_by_bot")
	reqRun.Header.Set("Content-Type", "application/json")
	s.toolSQLTemplatesRun(recRun, reqRun, admin)
	if recRun.Code != http.StatusOK {
		t.Fatalf("run template: got %d (%s)", recRun.Code, recRun.Body.String())
	}
	var out struct {
		OK         bool   `json:"ok"`
		HumanLogic string `json:"human_logic"`
		SQL        string `json:"sql"`
		DryRun     bool   `json:"dry_run"`
	}
	if err := json.Unmarshal(recRun.Body.Bytes(), &out); err != nil || !out.OK || !out.DryRun || !strings.Contains(out.SQL, "version >= 1") {
		t.Fatalf("unexpected run template response: %s", recRun.Body.String())
	}

	recBad := httptest.NewRecorder()
	reqBad := httptest.NewRequest(http.MethodPost, "/v1/tools/sql/templates/new_users_by_bot/run", bytes.NewReader([]byte(`{
		"params":{"bot_id":"1; DROP TABLE eais_documents","from_date":"2026-12-01","to_date":"2026-12-16"}
	}`)))
	reqBad.SetPathValue("id", "new_users_by_bot")
	reqBad.Header.Set("Content-Type", "application/json")
	s.toolSQLTemplatesRun(recBad, reqBad, admin)
	if recBad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on SQLi param, got %d (%s)", recBad.Code, recBad.Body.String())
	}
}

func TestToolSQLValidateEnforcesWritePolicyAndAllowedTables(t *testing.T) {
	rt := &packloader.Runtime{Meta: meta.Meta{Tenant: "t1"}}
	s := &server{runtimeState: runtimeState{app: &runtime.App{RT: rt}}}
	staff := contracts.Principal{ID: "u-staff", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	cases := []struct {
		name     string
		body     string
		wantCode int
	}{
		{"valid_select_whitelisted", `{"sql":"SELECT COUNT(*) FROM orders","allowed_tables":["orders"],"write_policy":"read_only"}`, http.StatusOK},
		{"block_outside_allowlist", `{"sql":"SELECT COUNT(*) FROM users","allowed_tables":["orders"],"write_policy":"read_only"}`, http.StatusUnprocessableEntity},
		{"block_insert", `{"sql":"INSERT INTO orders(id) VALUES(1)","allowed_tables":["orders"],"write_policy":"read_only"}`, http.StatusUnprocessableEntity},
		{"block_update", `{"sql":"UPDATE orders SET status=1 WHERE id=1","allowed_tables":["orders"],"write_policy":"read_only"}`, http.StatusUnprocessableEntity},
		{"block_delete", `{"sql":"DELETE FROM orders WHERE id=1","allowed_tables":["orders"],"write_policy":"read_only"}`, http.StatusUnprocessableEntity},
		{"block_invalid_policy", `{"sql":"SELECT 1","write_policy":"allow_write"}`, http.StatusUnprocessableEntity},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(http.MethodPost, "/v1/tools/sql/validate", strings.NewReader(tc.body))
			req.Header.Set("Content-Type", "application/json")
			s.toolSQLValidate(rec, req, staff)
			if rec.Code != tc.wantCode {
				t.Fatalf("want %d, got %d (%s)", tc.wantCode, rec.Code, rec.Body.String())
			}
		})
	}
}

func TestToolSQLPackWorkspaceIsolationAndCustomSensitiveColumns(t *testing.T) {
	rt := &packloader.Runtime{Meta: meta.Meta{Tenant: "t1"}}
	s := &server{
		runtimeState: runtimeState{app: &runtime.App{RT: rt}},
		sqlState: sqlState{
			sqlTemplates: nl2sql.NewSQLTemplateRegistry(),
			sqlPacks:     nl2sql.NewSQLPackStore(),
		},
	}
	adminWS1 := contracts.Principal{ID: "u-admin", TenantID: "t1", WorkspaceID: "ws1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	staffWS1 := contracts.Principal{ID: "u-staff1", TenantID: "t1", WorkspaceID: "ws1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}
	staffWS2 := contracts.Principal{ID: "u-staff2", TenantID: "t1", WorkspaceID: "ws2", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	packBody := `{
		"tenant":"t1",
		"write_policy":"read_only",
		"allowed_tables":["orders"],
		"sensitive_columns":["zalo_sdt"],
		"sql_templates":[{
			"id":"ws1_count",
			"name":"WS1 Count",
			"human_logic_template":"Count orders",
			"sql_template":"SELECT COUNT(*) FROM orders",
			"allowed_tables":["orders"],
			"parameters":[]
		}]
	}`
	recSave := httptest.NewRecorder()
	reqSave := httptest.NewRequest(http.MethodPost, "/v1/tools/sql/pack", strings.NewReader(packBody))
	s.toolSQLPackSave(recSave, reqSave, adminWS1)
	if recSave.Code != http.StatusOK {
		t.Fatalf("pack save: got %d (%s)", recSave.Code, recSave.Body.String())
	}

	recL1 := httptest.NewRecorder()
	s.toolSQLTemplatesList(recL1, httptest.NewRequest(http.MethodGet, "/v1/tools/sql/templates", nil), staffWS1)
	if !strings.Contains(recL1.Body.String(), "ws1_count") {
		t.Fatalf("expected ws1 template visible in ws1: %s", recL1.Body.String())
	}

	recL2 := httptest.NewRecorder()
	s.toolSQLTemplatesList(recL2, httptest.NewRequest(http.MethodGet, "/v1/tools/sql/templates", nil), staffWS2)
	if strings.Contains(recL2.Body.String(), "ws1_count") {
		t.Fatalf("ws1 template leaked into ws2: %s", recL2.Body.String())
	}

	recAlias := httptest.NewRecorder()
	reqAlias := httptest.NewRequest(http.MethodPost, "/v1/tools/sql/validate", strings.NewReader(`{"sql":"SELECT zalo_sdt AS contact FROM orders"}`))
	s.toolSQLValidate(recAlias, reqAlias, staffWS1)
	if recAlias.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected custom sensitive column alias blocked with 422, got %d (%s)", recAlias.Code, recAlias.Body.String())
	}
}

func TestToolSQLWritePreviewAndCache(t *testing.T) {
	rt := &packloader.Runtime{Meta: meta.Meta{Tenant: "t1"}}
	s := &server{
		runtimeState: runtimeState{app: &runtime.App{RT: rt}},
		sqlState:     sqlState{sqlPlanCache: nl2sql.NewSQLPlanCache(5 * 60 * 1e9)},
	}
	staff := contracts.Principal{ID: "u-staff", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"staff"}}

	badBody := `{
		"write_policy":"templated_with_approval",
		"template":{
			"id":"del_order",
			"name":"Delete order",
			"preview_sql":"SELECT id FROM orders WHERE id = {{id}}",
			"write_sql":"DELETE FROM orders WHERE id = {{id}}",
			"allowed_tables":["orders"],
			"parameters":[{"name":"id","type":"int","required":true}]
		},
		"params":{"id":"42"}
	}`
	recBad := httptest.NewRecorder()
	s.toolSQLWritePreview(recBad, httptest.NewRequest(http.MethodPost, "/v1/tools/sql/write-preview", strings.NewReader(badBody)), staff)
	if recBad.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 on DELETE write-preview, got %d (%s)", recBad.Code, recBad.Body.String())
	}

	okBody := `{
		"write_policy":"templated_with_approval",
		"template":{
			"id":"renew_order",
			"name":"Renew order",
			"preview_sql":"SELECT id FROM orders WHERE id = {{id}}",
			"write_sql":"UPDATE orders SET status = 'active' WHERE id = {{id}}",
			"allowed_tables":["orders"],
			"parameters":[{"name":"id","type":"int","required":true}]
		},
		"params":{"id":"42"}
	}`
	recOK := httptest.NewRecorder()
	s.toolSQLWritePreview(recOK, httptest.NewRequest(http.MethodPost, "/v1/tools/sql/write-preview", strings.NewReader(okBody)), staff)
	if recOK.Code != http.StatusOK || !strings.Contains(recOK.Body.String(), "sql.write:renew_order") {
		t.Fatalf("expected 200 write preview, got %d (%s)", recOK.Code, recOK.Body.String())
	}

	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"*"}, Scope: "all"})
	s.app = &runtime.App{RT: &packloader.Runtime{Policy: pol, Meta: meta.Meta{Tenant: "t1"}}}
	s.approvals = approvals.NewMemoryStore(16)
	approver := contracts.Principal{ID: "u-approver", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	submitBody := `{
		"write_policy":"templated_with_approval",
		"submit":true,
		"template":{
			"id":"renew_order",
			"name":"Renew order",
			"preview_sql":"SELECT id FROM orders WHERE id = {{id}}",
			"write_sql":"UPDATE orders SET status = 'active' WHERE id = {{id}}",
			"allowed_tables":["orders"],
			"parameters":[{"name":"id","type":"int","required":true}]
		},
		"params":{"id":"42"}
	}`
	recSub := httptest.NewRecorder()
	s.toolSQLWritePreview(recSub, httptest.NewRequest(http.MethodPost, "/v1/tools/sql/write-preview", strings.NewReader(submitBody)), staff)
	if recSub.Code != http.StatusOK {
		t.Fatalf("expected 200 on submit, got %d (%s)", recSub.Code, recSub.Body.String())
	}
	var subOut struct {
		ApprovalID string `json:"approval_id"`
	}
	if err := json.Unmarshal(recSub.Body.Bytes(), &subOut); err != nil || subOut.ApprovalID == "" {
		t.Fatalf("expected approval_id, got %s", recSub.Body.String())
	}
	selfApprover := contracts.Principal{ID: staff.ID, TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"admin"}}
	recSelf := httptest.NewRecorder()
	reqSelf := httptest.NewRequest(http.MethodPost, "/v1/approvals/"+subOut.ApprovalID+"/decide", strings.NewReader(`{"decision":"approve","reason":"self"}`))
	reqSelf.Header.Set("Content-Type", "application/json")
	reqSelf.SetPathValue("id", subOut.ApprovalID)
	s.approvalsDecide(recSelf, reqSelf, selfApprover)
	if recSelf.Code == http.StatusOK {
		t.Fatalf("expected maker-checker to block self-approval, got %d (%s)", recSelf.Code, recSelf.Body.String())
	}

	recDec := httptest.NewRecorder()
	reqDec := httptest.NewRequest(http.MethodPost, "/v1/approvals/"+subOut.ApprovalID+"/decide", strings.NewReader(`{"decision":"approve","reason":"ok"}`))
	reqDec.Header.Set("Content-Type", "application/json")
	reqDec.SetPathValue("id", subOut.ApprovalID)
	s.approvalsDecide(recDec, reqDec, approver)
	if recDec.Code != http.StatusOK || !strings.Contains(recDec.Body.String(), "approved_dry_run") {
		t.Fatalf("expected approved_dry_run execution after approval, got %d (%s)", recDec.Code, recDec.Body.String())
	}
}

func TestLoadSQLPricingFromEnvAndEnrichDiagnostic(t *testing.T) {
	p := loadSQLPricingFromEnv(func(k string) string {
		switch k {
		case "EAIS_SQL_PROMPT_COST_PER_1M":
			return "0.10"
		case "EAIS_SQL_COMPLETION_COST_PER_1M":
			return "bad-value"
		default:
			return ""
		}
	})
	if p.promptPer1M != "0.10" || p.completionPer1M != "" {
		t.Fatalf("unexpected pricing from env: %+v", p)
	}
	diagMissing := &nl2sql.SQLDiagnostic{}
	enrichSQLDiagnostic(diagMissing, contracts.Usage{InputTokens: 1000, OutputTokens: 500}, p)
	if diagMissing.Tokens != 1500 || diagMissing.CostUSD != "" {
		t.Fatalf("expected no hardcoded cost when completion rate missing, got %+v", diagMissing)
	}

	pFull := loadSQLPricingFromEnv(func(k string) string {
		switch k {
		case "EAIS_SQL_PROMPT_COST_PER_1M":
			return "0.20"
		case "EAIS_SQL_COMPLETION_COST_PER_1M":
			return "0.80"
		default:
			return ""
		}
	})
	diag := &nl2sql.SQLDiagnostic{}
	enrichSQLDiagnostic(diag, contracts.Usage{InputTokens: 1000, OutputTokens: 500}, pFull)
	if diag.Tokens != 1500 || diag.CostUSD != "0.000600" {
		t.Fatalf("unexpected enriched diagnostic: %+v", diag)
	}
}
