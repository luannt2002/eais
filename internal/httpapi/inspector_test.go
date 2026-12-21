package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
)

func newMinimalInspectorServer(t *testing.T, enabled bool) *server {
	t.Helper()
	pol := &policy.Policy{}
	pol.SetRole("admin", policy.RoleDef{
		Scope:        policy.ScopeAll,
		Capabilities: []string{policy.CapMetricsRead},
	})
	pol.SetRole("viewer", policy.RoleDef{
		Scope: policy.ScopeAttribute,
	})
	pol.Compile()
	rt := &packloader.Runtime{Policy: *pol}
	rt.Meta.Tenant = "t1"
	a := &runtime.App{RT: rt}
	principals := map[string]contracts.Principal{
		"dev-t1-admin": {
			ID:       "u-admin",
			TenantID: "t1",
			Kind:     contracts.PrincipalUser,
			Roles:    []string{"admin"},
		},
		"dev-t1-viewer": {
			ID:       "u-viewer",
			TenantID: "t1",
			Kind:     contracts.PrincipalUser,
			Roles:    []string{"viewer"},
		},
	}
	srv := newServer(a, principals, slog.New(slog.NewTextHandler(io.Discard, nil)))
	srv.inspectorEnabled = enabled
	return srv
}

func TestInspectorRoutesDisabledInProdMode(t *testing.T) {
	srv := newMinimalInspectorServer(t, false)
	h := srv.handler()

	for _, tc := range []struct {
		method string
		path   string
	}{
		{http.MethodGet, "/debug/inspector"},
		{http.MethodPost, "/v1/inspect/ingest"},
		{http.MethodPost, "/v1/inspect/evidence"},
		{http.MethodPost, "/v1/inspect/verify"},
	} {
		req := httptest.NewRequest(tc.method, tc.path, nil)
		req.Header.Set("Authorization", "Bearer dev-t1-admin")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusNotFound {
			t.Fatalf("%s %s expected 404 when inspector disabled, got %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestInspectorUIAndDryRunIngestAndEvidenceValidation(t *testing.T) {
	srv := newMinimalInspectorServer(t, true)
	h := srv.handler()

	reqUI := httptest.NewRequest(http.MethodGet, "/debug/inspector", nil)
	recUI := httptest.NewRecorder()
	h.ServeHTTP(recUI, reqUI)
	if recUI.Code != http.StatusOK || !strings.Contains(recUI.Body.String(), "EAIS Visual RAG") {
		t.Fatalf("GET /debug/inspector failed: %d", recUI.Code)
	}

	reqDeny := httptest.NewRequest(http.MethodPost, "/v1/inspect/ingest", nil)
	reqDeny.Header.Set("Authorization", "Bearer dev-t1-viewer")
	recDeny := httptest.NewRecorder()
	h.ServeHTTP(recDeny, reqDeny)
	if recDeny.Code != http.StatusForbidden {
		t.Fatalf("viewer expected 403, got %d", recDeny.Code)
	}

	reqBad := httptest.NewRequest(http.MethodPost, "/v1/inspect/ingest", strings.NewReader("not-multipart"))
	reqBad.Header.Set("Authorization", "Bearer dev-t1-admin")
	recBad := httptest.NewRecorder()
	h.ServeHTTP(recBad, reqBad)
	if recBad.Code != http.StatusBadRequest {
		t.Fatalf("non-multipart expected 400, got %d", recBad.Code)
	}

	var emptyMP bytes.Buffer
	mwEmpty := multipart.NewWriter(&emptyMP)
	_ = mwEmpty.WriteField("other", "1")
	_ = mwEmpty.Close()
	reqNoFile := httptest.NewRequest(http.MethodPost, "/v1/inspect/ingest", &emptyMP)
	reqNoFile.Header.Set("Authorization", "Bearer dev-t1-admin")
	reqNoFile.Header.Set("Content-Type", mwEmpty.FormDataContentType())
	recNoFile := httptest.NewRecorder()
	h.ServeHTTP(recNoFile, reqNoFile)
	if recNoFile.Code != http.StatusBadRequest {
		t.Fatalf("missing file field expected 400, got %d", recNoFile.Code)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "pricing.csv")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("Service,Price\nPackage A,1500000\nPackage B,2500000\n"))
	_ = mw.Close()

	reqIng := httptest.NewRequest(http.MethodPost, "/v1/inspect/ingest", &body)
	reqIng.Header.Set("Authorization", "Bearer dev-t1-admin")
	reqIng.Header.Set("Content-Type", mw.FormDataContentType())
	recIng := httptest.NewRecorder()
	h.ServeHTTP(recIng, reqIng)
	if recIng.Code != http.StatusOK {
		t.Fatalf("POST /v1/inspect/ingest expected 200, got %d: %s", recIng.Code, recIng.Body.String())
	}
	var payload map[string]any
	if err := json.Unmarshal(recIng.Body.Bytes(), &payload); err != nil {
		t.Fatalf("invalid JSON response: %v", err)
	}
	if payload["format"] != "csv" {
		t.Fatalf("expected format=csv, got %v", payload["format"])
	}

	var vBody bytes.Buffer
	mwV := multipart.NewWriter(&vBody)
	fwV, _ := mwV.CreateFormFile("file", "pricing.csv")
	_, _ = fwV.Write([]byte("Service,Price\nPackage A,1500000\nPackage B,2500000\n"))
	_ = mwV.WriteField("query", "Package A price")
	_ = mwV.Close()
	reqV := httptest.NewRequest(http.MethodPost, "/v1/inspect/verify", &vBody)
	reqV.Header.Set("Authorization", "Bearer dev-t1-admin")
	reqV.Header.Set("Content-Type", mwV.FormDataContentType())
	recV := httptest.NewRecorder()
	h.ServeHTTP(recV, reqV)
	if recV.Code != http.StatusOK || !strings.Contains(recV.Body.String(), `"certificate_hash"`) {
		t.Fatalf("POST /v1/inspect/verify failed: %d %s", recV.Code, recV.Body.String())
	}

	for _, tc := range []struct {
		body string
		code int
	}{
		{`{"text":""}`, http.StatusBadRequest},
		{`{"text":"valid","k":99}`, http.StatusBadRequest},
		{`{"text":"valid","k":0}`, http.StatusNotFound},
	} {
		reqEv := httptest.NewRequest(http.MethodPost, "/v1/inspect/evidence", strings.NewReader(tc.body))
		reqEv.Header.Set("Authorization", "Bearer dev-t1-admin")
		reqEv.Header.Set("Content-Type", "application/json")
		recEv := httptest.NewRecorder()
		h.ServeHTTP(recEv, reqEv)
		if recEv.Code != tc.code {
			t.Fatalf("evidence %s expected %d, got %d: %s", tc.body, tc.code, recEv.Code, recEv.Body.String())
		}
	}
}
