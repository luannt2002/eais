package httpapi

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

func TestDelegatedSQLScopeEnforcement(t *testing.T) {
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"knowledge.read"}, Scope: "all"})
	s := &server{
		runtimeState: runtimeState{app: &runtime.App{RT: &packloader.Runtime{Policy: pol, Meta: meta.Meta{Tenant: "t1"}}}},
		sqlState:     sqlState{sqlTemplates: nl2sql.NewSQLTemplateRegistry()},
	}

	knowledgeOnly := contracts.Principal{
		ID:       "ak-1",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "ak-1", Kind: contracts.PrincipalAgent, Scopes: []string{"knowledge.read"}},
	}
	sqlReader := contracts.Principal{
		ID:       "ak-2",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "ak-2", Kind: contracts.PrincipalAgent, Scopes: []string{"sql.read"}},
	}
	sqlWriter := contracts.Principal{
		ID:       "ak-3",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "ak-3", Kind: contracts.PrincipalAgent, Scopes: []string{"sql.write"}},
	}

	docsReader := contracts.Principal{
		ID:       "ak-4",
		TenantID: "t1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "ak-4", Kind: contracts.PrincipalAgent, Scopes: []string{"documents.read"}},
	}

	validatePayload := []byte(`{"sql":"SELECT id FROM eais_documents","allowed_tables":["eais_documents"]}`)

	for _, tc := range []struct {
		name   string
		pr     contracts.Principal
		call   func(http.ResponseWriter, *http.Request, contracts.Principal)
		method string
		path   string
		body   []byte
		want   int
	}{
		{"knowledge-only blocked on validate", knowledgeOnly, s.toolSQLValidate, http.MethodPost, "/v1/tools/sql/validate", validatePayload, http.StatusForbidden},
		{"knowledge-only blocked on plan", knowledgeOnly, s.toolSQLPlan, http.MethodPost, "/v1/tools/sql/plan", []byte(`{"question":"count"}`), http.StatusForbidden},
		{"knowledge-only blocked on template list", knowledgeOnly, s.toolSQLTemplatesList, http.MethodGet, "/v1/tools/sql/templates", nil, http.StatusForbidden},
		{"knowledge-only blocked on template run", knowledgeOnly, s.toolSQLTemplatesRun, http.MethodPost, "/v1/tools/sql/templates/t1/run", []byte(`{}`), http.StatusForbidden},
		{"knowledge-only blocked on write-preview", knowledgeOnly, s.toolSQLWritePreview, http.MethodPost, "/v1/tools/sql/write-preview", []byte(`{}`), http.StatusForbidden},
		{"sql.read allowed on validate", sqlReader, s.toolSQLValidate, http.MethodPost, "/v1/tools/sql/validate", validatePayload, http.StatusOK},
		{"sql.read blocked on write-preview", sqlReader, s.toolSQLWritePreview, http.MethodPost, "/v1/tools/sql/write-preview", []byte(`{}`), http.StatusForbidden},
		{"sql.write passes scope gate on write-preview", sqlWriter, s.toolSQLWritePreview, http.MethodPost, "/v1/tools/sql/write-preview", []byte(`{}`), http.StatusUnprocessableEntity},
		{"sql.read blocked on documents list", sqlReader, s.documentsList, http.MethodGet, "/v1/documents", nil, http.StatusForbidden},
		{"sql.read blocked on document inspect", sqlReader, s.documentInspect, http.MethodGet, "/v1/documents/d1/inspect", nil, http.StatusForbidden},
		{"documents.read allowed on documents list", docsReader, s.documentsList, http.MethodGet, "/v1/documents", nil, http.StatusOK},
		{"knowledge.read allowed on documents list", knowledgeOnly, s.documentsList, http.MethodGet, "/v1/documents", nil, http.StatusOK},
		{"documents.read passes scope gate on document inspect", docsReader, s.documentInspect, http.MethodGet, "/v1/documents/d1/inspect", nil, http.StatusNotImplemented},
	} {
		t.Run(tc.name, func(t *testing.T) {
			rec := httptest.NewRecorder()
			req := httptest.NewRequest(tc.method, tc.path, bytes.NewReader(tc.body))
			tc.call(rec, req, tc.pr)
			if rec.Code != tc.want {
				t.Fatalf("got status %d, want %d (body=%s)", rec.Code, tc.want, rec.Body.String())
			}
		})
	}
}
