package traces

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWireTapTransportCapturesAndRedactsSecrets(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if !strings.Contains(string(body), `"hello":"world"`) {
			t.Errorf("upstream lost request body: %q", string(body))
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"answer":"ok"}`))
	}))
	defer srv.Close()

	dir := t.TempDir()
	tr := NewWireTapTransport(srv.Client().Transport, WireTapConfig{Dir: dir, MaxBodyBytes: 4096})
	client := &http.Client{Transport: tr}

	ctx := WithTraceID(context.Background(), "tr-wiretap-01")
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, srv.URL+"/v1/chat", bytes.NewBufferString(`{"hello":"world"}`))
	if err != nil {
		t.Fatal(err)
	}
	req.Header.Set("Authorization", "Bearer sk-super-secret-token")
	req.Header.Set("X-API-Key", "secret-api-key")
	req.Header.Set("Content-Type", "application/json")

	resp, err := client.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	gotResp, _ := io.ReadAll(resp.Body)
	if string(gotResp) != `{"answer":"ok"}` {
		t.Fatalf("caller lost response body: %q", string(gotResp))
	}

	dayFile := filepath.Join(dir, time.Now().UTC().Format("2006-01-02"), "tr-wiretap-01.jsonl")
	raw, err := os.ReadFile(dayFile)
	if err != nil {
		t.Fatalf("expected wiretap file %s: %v", dayFile, err)
	}
	var rec WireTapRecord
	if err := json.Unmarshal(bytes.TrimSpace(raw), &rec); err != nil {
		t.Fatalf("invalid jsonl record: %v", err)
	}
	if rec.TraceID != "tr-wiretap-01" || rec.Status != http.StatusOK {
		t.Fatalf("unexpected wiretap record: %+v", rec)
	}
	if rec.ReqHeaders["Authorization"] != "[REDACTED]" || rec.ReqHeaders["X-Api-Key"] != "[REDACTED]" {
		t.Fatalf("secret headers were not redacted: %+v", rec.ReqHeaders)
	}
	if strings.Contains(string(raw), "sk-super-secret-token") || strings.Contains(string(raw), "secret-api-key") {
		t.Fatalf("wiretap leaked raw secret into file: %s", string(raw))
	}
	if !strings.Contains(rec.ReqBody, "hello") || !strings.Contains(rec.RespBody, "answer") {
		t.Fatalf("wiretap missing req/resp body: %+v", rec)
	}
}
