package httpapi

import (
	"bytes"
	"errors"
	"io"
	"log/slog"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestStreamMultipartUploadHappyAndOversized(t *testing.T) {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, err := mw.CreateFormFile("file", "report.md")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write([]byte("# Report\n\nContent line"))
	_ = mw.WriteField("valid_from", "2026-01-01")
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/ingest/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()

	u, err := streamMultipartUpload(rec, req, 1024)
	if err != nil {
		t.Fatalf("streamMultipartUpload: %v", err)
	}
	if u.Filename != "report.md" || u.ValidFrom != "2026-01-01" || u.Size == 0 {
		t.Fatalf("unexpected streamed upload: %+v", u)
	}
	tmpPath := u.TempPath
	u.Cleanup()
	if _, statErr := os.Stat(tmpPath); !os.IsNotExist(statErr) {
		t.Fatalf("expected temp file %s to be cleaned up", tmpPath)
	}

	var big bytes.Buffer
	mw2 := multipart.NewWriter(&big)
	fw2, _ := mw2.CreateFormFile("file", "big.bin")
	_, _ = fw2.Write(bytes.Repeat([]byte("A"), 2048))
	_ = mw2.Close()

	req2 := httptest.NewRequest(http.MethodPost, "/v1/ingest/upload", &big)
	req2.Header.Set("Content-Type", mw2.FormDataContentType())
	if _, err := streamMultipartUpload(httptest.NewRecorder(), req2, 512); !errors.Is(err, errUploadTooLarge) {
		t.Fatalf("expected errUploadTooLarge, got %v", err)
	}
}

func TestGlobalUploadSemaphoreRejectsOverflow(t *testing.T) {
	var releases []func()
	for i := 0; i < defaultMaxConcurrentUploads; i++ {
		rel, ok := tryAcquireUploadSlot()
		if !ok {
			t.Fatalf("slot %d should be acquired", i)
		}
		releases = append(releases, rel)
	}
	if _, ok := tryAcquireUploadSlot(); ok {
		t.Fatal("expected overflow upload slot to be rejected immediately")
	}
	for _, rel := range releases {
		rel()
	}
	rel, ok := tryAcquireUploadSlot()
	if !ok {
		t.Fatal("expected slot to be reusable after release")
	}
	rel()
}

func TestUploadDocumentReturns429WhenSemaphoreSaturatedAnd400WhenMissingFile(t *testing.T) {
	const tn = "upload-limit-tenant"
	rt := loadExamplePack(t, tn)
	a := exampleApp(t, newMemStore(), rt, t.TempDir())
	a.DocsOnly = true
	pr := contracts.Principal{ID: "u-admin", TenantID: contracts.TenantID(tn), Kind: contracts.PrincipalUser, Roles: []string{"quan-tri"}}
	srv := newServer(a, map[string]contracts.Principal{"tok-admin": pr}, slog.New(slog.NewTextHandler(io.Discard, nil)))

	var releases []func()
	for i := 0; i < defaultMaxConcurrentUploads; i++ {
		rel, ok := tryAcquireUploadSlot()
		if !ok {
			t.Fatalf("slot %d should be acquired", i)
		}
		releases = append(releases, rel)
	}
	defer func() {
		for _, rel := range releases {
			rel()
		}
	}()

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	fw, _ := mw.CreateFormFile("file", "doc.md")
	_, _ = fw.Write([]byte("# Doc\n\nBody"))
	_ = mw.Close()

	req := httptest.NewRequest(http.MethodPost, "/v1/ingest/upload", &body)
	req.Header.Set("Content-Type", mw.FormDataContentType())
	rec := httptest.NewRecorder()
	srv.uploadDocument(rec, req, pr)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("saturated upload status = %d, want 429 (body=%s)", rec.Code, rec.Body.String())
	}

	for _, rel := range releases {
		rel()
	}
	releases = nil

	var noFile bytes.Buffer
	mw2 := multipart.NewWriter(&noFile)
	_ = mw2.WriteField("valid_from", "2026-01-01")
	_ = mw2.Close()

	req2 := httptest.NewRequest(http.MethodPost, "/v1/ingest/upload", &noFile)
	req2.Header.Set("Content-Type", mw2.FormDataContentType())
	rec2 := httptest.NewRecorder()
	srv.uploadDocument(rec2, req2, pr)
	if rec2.Code != http.StatusBadRequest {
		t.Fatalf("missing file status = %d, want 400 (body=%s)", rec2.Code, rec2.Body.String())
	}
}
