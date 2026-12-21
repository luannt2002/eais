package main

import (
	"bytes"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
)

type DiffReport struct {
	ChangedFiles          []string `json:"changed_files"`
	CoreCodeownerFiles    []string `json:"core_codeowner_files"`
	RequiresHumanApproval bool     `json:"requires_human_approval"`
	RequiresRuntimeProof  bool     `json:"requires_runtime_proof"`
	SuggestedCommands     []string `json:"suggested_commands"`
}

var coreCodeownerPrefixes = []string{
	"core/policy/",
	"core/contracts/",
	"core/auth/",
	"pkg/httpsec/",
	"pkg/keyvault/",
	"pkg/safenet/",
	"pkg/sqlguard/",
	"pkg/guardrails/",
	"internal/store/pg/",
	"db/migrations/",
}

var coreCodeownerExact = map[string]bool{
	".repo-gates.json": true,
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		printHelp(stdout)
		return 0
	}
	switch args[0] {
	case "check":
		return runCheck(args[1:], stdout, stderr)
	case "codeowners":
		return runCodeowners(args[1:], stdout, stderr)
	case "proof-template":
		return runProofTemplate(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "unknown subcommand %q; run with --help to see available subcommands (check, codeowners, proof-template)\n", args[0])
		return 2
	}
}

func printHelp(w io.Writer) {
	fmt.Fprintln(w, `eais-verify — Agent-Friendly Verification & Codeowner CLI

Usage:
  go run ./.agents/skills/eais-verify/scripts/verify_diff.go <subcommand> [flags]

Subcommands:
  check           Inspect git diff, detect Core Codeowners, and list required verification commands
  codeowners      List all protected Core Codeowner path prefixes and exact files
  proof-template  Create an append-only Show-Me-Your-Work TSV decision/evidence log (supports --dry-run)

Examples:
  go run ./.agents/skills/eais-verify/scripts/verify_diff.go check --json
  go run ./.agents/skills/eais-verify/scripts/verify_diff.go check --base HEAD
  go run ./.agents/skills/eais-verify/scripts/verify_diff.go proof-template --dry-run --out evidence.tsv`)
}

func runCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "output machine-readable JSON")
	baseRef := fs.String("base", "", "optional git base ref (e.g. HEAD or main); defaults to working tree + staged changes")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	files, err := gitChangedFiles(*baseRef)
	if err != nil {
		fmt.Fprintf(stderr, "failed to read git diff: %v; ensure you are inside the git repository root and retry\n", err)
		return 1
	}

	report := analyzeChangedFiles(files)
	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(report)
		return 0
	}

	printHumanReport(stdout, report)
	return 0
}

func runCodeowners(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("codeowners", flag.ContinueOnError)
	fs.SetOutput(stderr)
	jsonOut := fs.Bool("json", false, "output machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	paths := make([]string, 0, len(coreCodeownerPrefixes)+len(coreCodeownerExact)+1)
	paths = append(paths, coreCodeownerPrefixes...)
	for exact := range coreCodeownerExact {
		paths = append(paths, exact)
	}
	paths = append(paths, "*_gate_test.go")
	sort.Strings(paths)

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string][]string{"core_codeowner_paths": paths})
		return 0
	}
	for _, p := range paths {
		fmt.Fprintln(stdout, p)
	}
	return 0
}

func runProofTemplate(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("proof-template", flag.ContinueOnError)
	fs.SetOutput(stderr)
	outPath := fs.String("out", "verification_decisions.tsv", "target TSV file path")
	dryRun := fs.Bool("dry-run", true, "preview without writing file; pass --dry-run=false to create the file")
	jsonOut := fs.Bool("json", false, "output machine-readable JSON")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	header := "timestamp\tdecision\twhy\tevidence\toutcome\n"
	if !*dryRun {
		if err := os.MkdirAll(filepath.Dir(*outPath), 0o755); err != nil {
			fmt.Fprintf(stderr, "cannot create parent dir for %q: %v; pass a writable --out path\n", *outPath, err)
			return 1
		}
		if err := os.WriteFile(*outPath, []byte(header), 0o644); err != nil {
			fmt.Fprintf(stderr, "cannot write %q: %v; pass a writable --out path\n", *outPath, err)
			return 1
		}
	}

	if *jsonOut {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		_ = enc.Encode(map[string]any{
			"dry_run": *dryRun,
			"path":    *outPath,
			"header":  strings.TrimSpace(header),
		})
		return 0
	}

	if *dryRun {
		fmt.Fprintf(stdout, "[dry-run] would write TSV header to %s (re-run with --dry-run=false to write)\n", *outPath)
		return 0
	}
	fmt.Fprintf(stdout, "created decision log template at %s\n", *outPath)
	return 0
}

func gitChangedFiles(baseRef string) ([]string, error) {
	if baseRef != "" {
		out, err := exec.Command("git", "diff", "--name-only", baseRef).Output()
		if err != nil {
			return nil, err
		}
		return parseNonEmptyLines(out), nil
	}

	seen := map[string]bool{}
	for _, cmdArgs := range [][]string{
		{"diff", "--name-only"},
		{"diff", "--cached", "--name-only"},
		{"ls-files", "--others", "--exclude-standard"},
	} {
		out, err := exec.Command("git", cmdArgs...).Output()
		if err != nil {
			return nil, err
		}
		for _, line := range parseNonEmptyLines(out) {
			seen[line] = true
		}
	}

	files := make([]string, 0, len(seen))
	for f := range seen {
		files = append(files, f)
	}
	sort.Strings(files)
	return files, nil
}

func parseNonEmptyLines(raw []byte) []string {
	var out []string
	for _, line := range bytes.Split(raw, []byte("\n")) {
		trimmed := strings.TrimSpace(string(line))
		if trimmed != "" {
			out = append(out, filepath.ToSlash(trimmed))
		}
	}
	return out
}

func analyzeChangedFiles(files []string) DiffReport {
	report := DiffReport{
		ChangedFiles:       append([]string(nil), files...),
		CoreCodeownerFiles: []string{},
		SuggestedCommands:  []string{},
	}

	goPkgSet := map[string]bool{}
	hasGoCode := false
	hasFrontend := false

	for _, f := range files {
		clean := filepath.ToSlash(strings.TrimSpace(f))
		if isCoreCodeownerPath(clean) {
			report.CoreCodeownerFiles = append(report.CoreCodeownerFiles, clean)
		}
		if strings.HasSuffix(clean, ".go") {
			hasGoCode = true
			if !strings.HasPrefix(clean, ".agents/") {
				dir := filepath.ToSlash(filepath.Dir(clean))
				if dir == "." {
					goPkgSet["."] = true
				} else {
					goPkgSet["./"+dir] = true
				}
			}
		}
		if strings.HasPrefix(clean, "ui/web/") {
			hasFrontend = true
		}
	}

	sort.Strings(report.CoreCodeownerFiles)
	report.RequiresHumanApproval = len(report.CoreCodeownerFiles) > 0
	report.RequiresRuntimeProof = hasGoCode || hasFrontend
	report.SuggestedCommands = buildSuggestedCommands(hasGoCode, hasFrontend, goPkgSet)
	return report
}

func isCoreCodeownerPath(path string) bool {
	if coreCodeownerExact[path] {
		return true
	}
	if !strings.Contains(path, "/") && strings.HasSuffix(path, "_gate_test.go") {
		return true
	}
	for _, prefix := range coreCodeownerPrefixes {
		if strings.HasPrefix(path, prefix) {
			return true
		}
	}
	return false
}

func buildSuggestedCommands(hasGoCode, hasFrontend bool, goPkgSet map[string]bool) []string {
	var cmds []string
	if hasGoCode {
		cmds = append(cmds,
			"go vet ./...",
			"go run ./.agents/skills/repo-quality-gate/scripts/gatecheck -config .repo-gates.json",
			"go test -count=1 .",
		)
		pkgs := make([]string, 0, len(goPkgSet))
		for pkg := range goPkgSet {
			if pkg != "." {
				pkgs = append(pkgs, pkg)
			}
		}
		sort.Strings(pkgs)
		if len(pkgs) > 0 {
			cmds = append(cmds, "go test -count=1 "+strings.Join(pkgs, " "))
		}
	}
	if hasFrontend {
		cmds = append(cmds, "cd ui/web && bun run typecheck && bun run build")
	}
	return cmds
}

func printHumanReport(w io.Writer, r DiffReport) {
	fmt.Fprintf(w, "Changed files: %d\n", len(r.ChangedFiles))
	if r.RequiresHumanApproval {
		fmt.Fprintf(w, "Core Codeowners: NEEDS_HUMAN_APPROVAL (%d files)\n", len(r.CoreCodeownerFiles))
		for _, f := range r.CoreCodeownerFiles {
			fmt.Fprintf(w, "  - %s\n", f)
		}
	} else {
		fmt.Fprintln(w, "Core Codeowners: none")
	}
	fmt.Fprintf(w, "Runtime proof required: %v\n", r.RequiresRuntimeProof)
	if len(r.SuggestedCommands) > 0 {
		fmt.Fprintln(w, "Suggested verification commands:")
		for _, c := range r.SuggestedCommands {
			fmt.Fprintf(w, "  - %s\n", c)
		}
	}
}
