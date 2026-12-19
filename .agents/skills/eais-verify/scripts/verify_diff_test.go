package main

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestIsCoreCodeownerPath(t *testing.T) {
	cases := []struct {
		name string
		path string
		want bool
	}{
		{name: "core policy file", path: "core/policy/compiler.go", want: true},
		{name: "core contracts file", path: "core/contracts/route.go", want: true},
		{name: "core auth file", path: "core/auth/jwt.go", want: true},
		{name: "platform httpsec", path: "platform/httpsec/middleware.go", want: true},
		{name: "platform keyvault", path: "platform/keyvault/store.go", want: true},
		{name: "platform pgstore", path: "platform/pgstore/rls.go", want: true},
		{name: "db migration", path: "db/migrations/001_init.sql", want: true},
		{name: "repo gates config", path: ".repo-gates.json", want: true},
		{name: "root gate test", path: "slop_gate_test.go", want: true},
		{name: "nested gate test not root", path: "core/pipeline/foo_gate_test.go", want: false},
		{name: "non-core execution package", path: "execution/reconcile/render.go", want: false},
		{name: "docs markdown", path: "docs/repo_structure_blueprint.md", want: false},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isCoreCodeownerPath(tc.path); got != tc.want {
				t.Fatalf("isCoreCodeownerPath(%q) = %v, want %v", tc.path, got, tc.want)
			}
		})
	}
}

func TestAnalyzeChangedFiles(t *testing.T) {
	files := []string{
		"core/policy/policy.go",
		"execution/reconcile/render.go",
		"ui/web/src/App.tsx",
	}

	report := analyzeChangedFiles(files)
	if !report.RequiresHumanApproval {
		t.Fatal("expected RequiresHumanApproval to be true when core/policy is modified")
	}
	if !report.RequiresRuntimeProof {
		t.Fatal("expected RequiresRuntimeProof to be true for Go and UI changes")
	}
	if len(report.CoreCodeownerFiles) != 1 || report.CoreCodeownerFiles[0] != "core/policy/policy.go" {
		t.Fatalf("unexpected CoreCodeownerFiles: %v", report.CoreCodeownerFiles)
	}

	joined := strings.Join(report.SuggestedCommands, "\n")
	for _, want := range []string{
		"go vet ./...",
		"go test -count=1 .",
		"go test -count=1 ./core/policy ./execution/reconcile",
		"cd ui/web && bun run typecheck && bun run build",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected suggested commands to contain %q, got:\n%s", want, joined)
		}
	}
}

func TestProofTemplateDryRunAndWrite(t *testing.T) {
	target := filepath.Join(t.TempDir(), "decisions.tsv")

	var stdout, stderr bytes.Buffer
	code := run([]string{"proof-template", "--dry-run=true", "--json", "--out", target}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("dry-run exit code = %d, stderr = %s", code, stderr.String())
	}
	if _, err := os.Stat(target); !os.IsNotExist(err) {
		t.Fatalf("expected dry-run not to create %s", target)
	}

	var payload map[string]any
	if err := json.Unmarshal(stdout.Bytes(), &payload); err != nil {
		t.Fatalf("expected valid JSON output, got error: %v", err)
	}
	if payload["dry_run"] != true {
		t.Fatalf("expected dry_run=true, got %v", payload["dry_run"])
	}

	stdout.Reset()
	stderr.Reset()
	code = run([]string{"proof-template", "--dry-run=false", "--out", target}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("write exit code = %d, stderr = %s", code, stderr.String())
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("expected file to be written: %v", err)
	}
	if !strings.Contains(string(raw), "timestamp\tdecision\twhy\tevidence\toutcome") {
		t.Fatalf("unexpected TSV header: %q", string(raw))
	}
}
