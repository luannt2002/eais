package httpapi

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestResolveSyncDownloadURL(t *testing.T) {
	cases := []struct {
		name    string
		in      string
		wantURL string
		wantExt string
		wantErr bool
	}{
		{
			name:    "google sheets with gid query",
			in:      "https://docs.google.com/spreadsheets/d/1AbCdEf123/edit?gid=123456#gid=123456",
			wantURL: "https://docs.google.com/spreadsheets/d/1AbCdEf123/export?format=csv&gid=123456",
			wantExt: ".csv",
		},
		{
			name:    "google docs export docx",
			in:      "https://docs.google.com/document/d/9XyZ000/edit",
			wantURL: "https://docs.google.com/document/d/9XyZ000/export?format=docx",
			wantExt: ".docx",
		},
		{
			name:    "direct markdown url",
			in:      "https://example.com/handbook.md",
			wantURL: "https://example.com/handbook.md",
			wantExt: ".md",
		},
		{
			name:    "invalid scheme rejected",
			in:      "file:///etc/passwd",
			wantErr: true,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			gotURL, gotExt, err := resolveSyncDownloadURL(tc.in)
			if (err != nil) != tc.wantErr {
				t.Fatalf("err=%v wantErr=%v", err, tc.wantErr)
			}
			if !tc.wantErr && (gotURL != tc.wantURL || gotExt != tc.wantExt) {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotURL, gotExt, tc.wantURL, tc.wantExt)
			}
		})
	}
}

func TestOAuthWellKnownDiscovery(t *testing.T) {
	t.Setenv("EAIS_SSO_ISSUER", "https://sso.company.example")
	s := &server{}
	req := httptest.NewRequest(http.MethodGet, "http://eais.local/.well-known/oauth-authorization-server", nil)
	rec := httptest.NewRecorder()
	s.oauthWellKnown(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d want 200", rec.Code)
	}
	var body map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["issuer"] != "https://sso.company.example" || body["mcp_endpoint"] != "http://eais.local/v1/mcp" {
		t.Fatalf("unexpected discovery body: %+v", body)
	}
}
