package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunValidAndInvalidCommands(t *testing.T) {
	t.Setenv("EAIS_PG_DSN", "")
	t.Setenv("EAIS_PG_ADMIN_DSN", "")
	for _, c := range []struct {
		args []string
		code int
		msg  string
	}{
		{nil, 2, "ứng dụng EAIS"},
		{[]string{"lenh-la"}, 2, "lệnh lạ"},
		{[]string{"help"}, 0, ""},
		{[]string{"serve"}, 2, "EAIS_SSO_JWKS_URL"},
		{[]string{"serve", "-pack", "p"}, 2, "flag provided but not defined: -pack"},
		{[]string{"sync-pack"}, 2, "cần -pack"},
		{[]string{"ingest"}, 2, "cần -pack và -data"},
		{[]string{"migrate"}, 2, "EAIS_PG_ADMIN_DSN"},
		{[]string{"trace"}, 2, "cần -tenant"},
		{[]string{"trace", "-tenant", "t"}, 2, "đúng 1 đối số"},
		{[]string{"trace", "diff", "-tenant", "t", "a"}, 2, "đúng 2 đối số"},
		{[]string{"trace", "-tenant", "../x", "id"}, 2, "không hợp lệ"},
		{[]string{"quarantine", "-tenant", "t"}, 2, "đúng 1 đối số"},
		{[]string{"trace", "-tenant", "t", "id"}, 2, "EAIS_PG_DSN"},
	} {
		var out, errb bytes.Buffer
		code := Run(c.args, &out, &errb)
		if code != c.code || !strings.Contains(out.String()+errb.String(), c.msg) {
			t.Errorf("Run(%v) = %d, muốn %d có %q:\n%s%s", c.args, code, c.code, c.msg, out.String(), errb.String())
		}
	}
}

func TestCmdEvalReportGeneratesHTMLAndJSONAndErrors(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := RunCtx(context.Background(), []string{"eval-report"}, &stdout, &stderr); code != 2 {
		t.Fatalf("missing -input expected exit 2, got %d", code)
	}
	if code := RunCtx(context.Background(), []string{"eval-report", "-input", "/nonexistent/path/xyz"}, &stdout, &stderr); code != 1 {
		t.Fatalf("nonexistent input expected exit 1, got %d", code)
	}

	dir := t.TempDir()
	hiddenDir := filepath.Join(dir, ".hidden")
	_ = os.MkdirAll(hiddenDir, 0o750)
	_ = os.WriteFile(filepath.Join(hiddenDir, "skip.md"), []byte("hidden"), 0o600)
	if err := os.WriteFile(filepath.Join(dir, "rates.csv"), []byte("Plan,Fee\nBasic,100000\nPro,300000\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "guide.md"), []byte("# Guide\nDetailed operational guide with sufficient content for chunk quality verification.\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.pdf"), []byte("not-a-pdf"), 0o600); err != nil {
		t.Fatal(err)
	}
	outHTML := filepath.Join(dir, "out", "report.html")
	outJSON := filepath.Join(dir, "out", "report.json")

	stdout.Reset()
	stderr.Reset()
	code := RunCtx(context.Background(), []string{
		"eval-report", "-input", dir, "-out", outHTML, "-json", outJSON, "-title", "CLI Test Report",
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("eval-report failed (code %d): %s", code, stderr.String())
	}
	htmlBytes, err := os.ReadFile(outHTML)
	if err != nil {
		t.Fatalf("read HTML report: %v", err)
	}
	if !strings.Contains(string(htmlBytes), "CLI Test Report") {
		t.Fatalf("expected report title in HTML output")
	}
	jsonBytes, err := os.ReadFile(outJSON)
	if err != nil {
		t.Fatalf("read JSON report: %v", err)
	}
	if !strings.Contains(string(jsonBytes), `"total_docs": 3`) {
		t.Fatalf("expected total_docs: 3 in JSON output, got: %s", string(jsonBytes))
	}

	singleOut := filepath.Join(dir, "single.html")
	if code := RunCtx(context.Background(), []string{
		"eval-report", "-input", filepath.Join(dir, "rates.csv"), "-out", singleOut,
	}, &stdout, &stderr); code != 0 {
		t.Fatalf("single file eval-report failed: %d", code)
	}
}
