package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
)

func TestUploadDocumentConvertsToMarkdownAndTracksJob(t *testing.T) {
	const tn = "upload-tenant"
	rt := loadExamplePack(t, tn)
	tmpData := t.TempDir()
	docsDir := filepath.Join(tmpData, tn, "docs")
	if err := os.MkdirAll(docsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "acl.json"), []byte(`{"*":["quan-tri","nhan-vien"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	a := exampleApp(t, newMemStore(), rt, tmpData)
	a.DataRoot = tmpData
	a.DocsOnly = true
	srv := newServer(a, map[string]contracts.Principal{
		"tok-admin": {ID: "u-admin", TenantID: contracts.TenantID(tn), Kind: contracts.PrincipalUser, Roles: []string{"quan-tri"}},
		"tok-guest": {ID: "u-guest", TenantID: contracts.TenantID(tn), Kind: contracts.PrincipalUser, Roles: []string{"khach"}},
		"tok-other": {ID: "u-other", TenantID: "other-tenant", Kind: contracts.PrincipalUser, Roles: []string{"quan-tri"}},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)

	postUpload := func(tok, filename, content string) *http.Response {
		var buf bytes.Buffer
		mw := multipart.NewWriter(&buf)
		fw, _ := mw.CreateFormFile("file", filename)
		_, _ = io.WriteString(fw, content)
		_ = mw.Close()
		req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/ingest/upload", &buf)
		req.Header.Set("Authorization", "Bearer "+tok)
		req.Header.Set("Content-Type", mw.FormDataContentType())
		res, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}

	denied := postUpload("tok-guest", "policy.csv", "Col,Val\nA,1\n")
	denied.Body.Close()
	if denied.StatusCode != http.StatusForbidden {
		t.Fatalf("non-admin upload = %d, want 403", denied.StatusCode)
	}

	res := postUpload("tok-admin", "../Price List.csv", "Item,Price\nPro,100\n")
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(res.Body)
		t.Fatalf("admin upload = %d, want 200 (body=%s)", res.StatusCode, body)
	}
	var payload struct {
		Job struct {
			ID         string `json:"job_id"`
			Status     string `json:"status"`
			DocumentID string `json:"document_id"`
		} `json:"job"`
		Markdown string `json:"markdown"`
	}
	if err := json.NewDecoder(res.Body).Decode(&payload); err != nil {
		t.Fatal(err)
	}
	parsedDocID, parseErr := uuid.Parse(payload.Job.DocumentID)
	if payload.Job.Status != "completed" || parseErr != nil || parsedDocID.Version() != 7 || !strings.Contains(payload.Markdown, "| Pro | 100 |") {
		t.Fatalf("unexpected upload response: %+v", payload)
	}

	jobReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/jobs/"+payload.Job.ID, nil)
	jobReq.Header.Set("Authorization", "Bearer tok-admin")
	jobRes, err := http.DefaultClient.Do(jobReq)
	if err != nil {
		t.Fatal(err)
	}
	jobRes.Body.Close()
	if jobRes.StatusCode != http.StatusOK {
		t.Fatalf("GET /v1/jobs/{id} = %d, want 200", jobRes.StatusCode)
	}

	otherReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/jobs/"+payload.Job.ID, nil)
	otherReq.Header.Set("Authorization", "Bearer tok-other")
	otherRes, err := http.DefaultClient.Do(otherReq)
	if err != nil {
		t.Fatal(err)
	}
	otherRes.Body.Close()
	if otherRes.StatusCode != http.StatusNotFound {
		t.Fatalf("cross-tenant GET /v1/jobs/{id} = %d, want 404", otherRes.StatusCode)
	}

	tmu := srv.tenantIngestMutex(contracts.TenantID(tn))
	tmu.Lock()
	conflict := postUpload("tok-admin", "concurrent.md", "# Test")
	if !srv.tenantIngestMutex("other-tenant").TryLock() {
		t.Fatalf("tenant A ingest lock must not block tenant B")
	}
	srv.tenantIngestMutex("other-tenant").Unlock()
	tmu.Unlock()
	conflict.Body.Close()
	if conflict.StatusCode != http.StatusConflict {
		t.Fatalf("concurrent upload while locked = %d, want 409", conflict.StatusCode)
	}
	if s1, s2 := sanitizeDocStem("Bảng giá 2026.xlsx"), sanitizeDocStem("Bóng gió 2026.xlsx"); s1 != "bang_gia_2026" || s2 != "bong_gio_2026" || s1 == s2 {
		t.Fatalf("Vietnamese doc stems must fold cleanly without collision: %q vs %q", s1, s2)
	}
}

func TestInjectBiTemporalFrontmatterParsableByRAG(t *testing.T) {
	cases := []struct {
		name      string
		md        string
		validFrom string
		validTo   string
		wantFrom  string
		wantTo    string
	}{
		{
			name:      "plain_markdown_both_dates",
			md:        "# Policy 2026\n\nContent line.",
			validFrom: "2026-01-01",
			validTo:   "2027-12-31",
			wantFrom:  "2026-01-01",
			wantTo:    "2027-12-31",
		},
		{
			name:      "existing_frontmatter_overwrites_dates",
			md:        "---\nversion: \"2\"\nstatus: approved\neffective_from: 2023-01-01\neffective_to: 2023-12-31\n---\n\n# Old Policy\n\nBody.",
			validFrom: "2024-01-01",
			validTo:   "2024-12-31",
			wantFrom:  "2024-01-01",
			wantTo:    "2024-12-31",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := documents.WithBiTemporalFrontmatter(tc.md, tc.validFrom, tc.validTo)
			if err != nil {
				t.Fatalf("WithBiTemporalFrontmatter failed: %v", err)
			}
			doc, err := documents.ParseMarkdownDocument("policy.md", got, "t1")
			if err != nil {
				t.Fatalf("ParseMarkdownDocument failed: %v\ncontent:\n%s", err, got)
			}
			if doc.EffectiveFrom != tc.wantFrom || doc.EffectiveTo != tc.wantTo {
				t.Fatalf("dates = (%q, %q), want (%q, %q)", doc.EffectiveFrom, doc.EffectiveTo, tc.wantFrom, tc.wantTo)
			}
			if doc.Status != documents.StatusApproved {
				t.Fatalf("status = %q, want %q", doc.Status, documents.StatusApproved)
			}
		})
	}
	if _, err := documents.WithBiTemporalFrontmatter("# Bad", "2026-12-31", "2026-01-01"); err == nil {
		t.Fatal("expected error when valid_to <= valid_from")
	}
}

type stallingLoadStore struct {
	*memStore
	armed   atomic.Bool
	entered chan struct{}
}

func (s *stallingLoadStore) Load(ctx context.Context, es []entityresolution.Entity, fs []sourceoftruth.Fact, ds []documents.Document) error {
	if s.armed.Load() {
		close(s.entered)
		<-ctx.Done()
		return ctx.Err()
	}
	return s.memStore.Load(ctx, es, fs, ds)
}

func TestStudyCase_SIGTERMDuringAsyncUpload_BackgroundGoroutineStopsAndReleasesLocks(t *testing.T) {
	const tn = "upload-sigterm-tenant"
	rt := loadExamplePack(t, tn)
	tmpData := t.TempDir()
	docsDir := filepath.Join(tmpData, tn, "docs")
	if err := os.MkdirAll(docsDir, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docsDir, "acl.json"), []byte(`{"*":["quan-tri"]}`), 0o600); err != nil {
		t.Fatal(err)
	}
	st := &stallingLoadStore{memStore: newMemStore(), entered: make(chan struct{})}
	a := exampleApp(t, st, rt, tmpData)
	a.DataRoot = tmpData
	a.DocsOnly = true
	srv := newServer(a, map[string]contracts.Principal{
		"tok-admin": {ID: "u-admin", TenantID: contracts.TenantID(tn), Kind: contracts.PrincipalUser, Roles: []string{"quan-tri"}},
	}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	sigterm, sigtermCancel := context.WithCancel(context.Background())
	defer sigtermCancel()
	srv.baseCtx = sigterm
	ts := httptest.NewServer(srv.handler())
	t.Cleanup(ts.Close)
	st.armed.Store(true)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, _ := mw.CreateFormFile("file", "bang-gia-2026.csv")
	_, _ = io.WriteString(fw, "Mat hang,Gia\nXi mang PCB40,95000\n")
	_ = mw.Close()
	req, _ := http.NewRequest(http.MethodPost, ts.URL+"/v1/ingest/upload?async=true", &buf)
	req.Header.Set("Authorization", "Bearer tok-admin")
	req.Header.Set("Content-Type", mw.FormDataContentType())
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	var accepted struct {
		Job struct {
			ID string `json:"job_id"`
		} `json:"job"`
	}
	_ = json.NewDecoder(res.Body).Decode(&accepted)
	res.Body.Close()
	if res.StatusCode != http.StatusAccepted || accepted.Job.ID == "" {
		t.Fatalf("async upload = %d, want 202 with a job id", res.StatusCode)
	}
	select {
	case <-st.entered:
	case <-time.After(10 * time.Second):
		t.Fatal("background ingest never started")
	}

	sigtermCancel()
	shutCtx, shutCancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer shutCancel()
	srv.waitBackground(shutCtx)
	if shutCtx.Err() != nil {
		t.Fatal("SIGTERM must stop the background upload goroutine before the shutdown grace period ends")
	}

	jobReq, _ := http.NewRequest(http.MethodGet, ts.URL+"/v1/jobs/"+accepted.Job.ID, nil)
	jobReq.Header.Set("Authorization", "Bearer tok-admin")
	jobRes, err := http.DefaultClient.Do(jobReq)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(jobRes.Body)
	jobRes.Body.Close()
	if !strings.Contains(string(body), `"failed"`) {
		t.Errorf("interrupted upload job must be marked failed, not left running: %s", body)
	}
	tmu := srv.tenantIngestMutex(contracts.TenantID(tn))
	if !tmu.TryLock() {
		t.Fatal("tenant ingest mutex must be released after SIGTERM")
	}
	tmu.Unlock()
}
