package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestCmdPackApplyDryRunAndHTTP(t *testing.T) {
	dir := t.TempDir()
	packPath := filepath.Join(dir, "pack.json")
	packJSON := `{"tenant":"innocom","allowed_tables":["zalo_workgpt_bot"],"sql_templates":[{"id":"t1","name":"Count bots","sql_template":"SELECT COUNT(*) FROM zalo_workgpt_bot","allowed_tables":["zalo_workgpt_bot"]}]}`
	if err := os.WriteFile(packPath, []byte(packJSON), 0o600); err != nil {
		t.Fatalf("write pack: %v", err)
	}

	var out, errBuf bytes.Buffer
	code := cmdPack(context.Background(), []string{"apply", "-file", packPath, "-dry-run"}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("dry-run failed code=%d stderr=%s", code, errBuf.String())
	}
	var dry map[string]any
	if err := json.Unmarshal(out.Bytes(), &dry); err != nil || dry["dry_run"] != true {
		t.Fatalf("unexpected dry-run JSON: %s (%v)", out.String(), err)
	}

	var authHeader string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		authHeader = r.Header.Get("Authorization")
		if r.URL.Path != "/v1/tools/sql/pack" || r.Method != http.MethodPost {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"templates":1}`))
	}))
	defer srv.Close()

	out.Reset()
	errBuf.Reset()
	code = cmdPack(context.Background(), []string{"apply", "-file", packPath, "-url", srv.URL, "-token", "tok-admin"}, &out, &errBuf)
	if code != 0 || authHeader != "Bearer tok-admin" {
		t.Fatalf("http apply failed code=%d auth=%q stderr=%s", code, authHeader, errBuf.String())
	}
}
