package main

import (
	"bufio"
	"encoding/json"
	"flag"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

type SliceMapPair struct {
	SliceFile string `json:"slice_file"`
	SliceVar  string `json:"slice_var"`
	MapFile   string `json:"map_file"`
	MapVar    string `json:"map_var"`
}

type RequiredStructField struct {
	Prefixes   []string `json:"prefixes"`
	StructName string   `json:"struct_name"`
	FieldName  string   `json:"field_name"`
}

type Config struct {
	Roots                     []string              `json:"roots"`
	SkipDirs                  []string              `json:"skip_dirs"`
	SharedSkipRoots           []string              `json:"shared_skip_roots"`
	MaxProdLines              int                   `json:"max_prod_lines"`
	NoCommentSlop             bool                  `json:"no_comment_slop"`
	ForbiddenFilenameRegex    string                `json:"forbidden_filename_regex"`
	ForbiddenTestNameRegex    string                `json:"forbidden_test_name_regex"`
	ForbiddenStringLiterals   []string              `json:"forbidden_string_literals"`
	ForbiddenDomainRegex      string                `json:"forbidden_domain_regex"`
	ForbiddenDomainWholeWords []string              `json:"forbidden_domain_whole_words"`
	DomainAllowTSV            string                `json:"domain_allow_tsv"`
	RequestForbiddenFields    []string              `json:"request_forbidden_fields"`
	RequestForbiddenTypes     []string              `json:"request_forbidden_types"`
	PureDomainPrefixes        []string              `json:"pure_domain_prefixes"`
	ForbiddenDomainImports    []string              `json:"forbidden_domain_imports"`
	NoEnvPrefixes             []string              `json:"no_env_prefixes"`
	NoModeBranchPrefixes      []string              `json:"no_mode_branch_prefixes"`
	SliceMapPairs             []SliceMapPair        `json:"slice_map_pairs"`
	RequiredStructFields      []RequiredStructField `json:"required_struct_fields"`
	VendorSHA256              []string              `json:"vendor_sha256"`
	VendorScanExts            []string              `json:"vendor_scan_exts"`
	VendorSkipDirs            []string              `json:"vendor_skip_dirs"`
}

func main() {
	cfgPath := flag.String("config", ".repo-gates.json", "path to gate configuration JSON")
	skipJSON := flag.String("skip-json", "", "optional path to go test -json output for no-SKIP verification")
	allowSkip := flag.String("allow-skip", "", "optional allowlist file for permitted SKIP tests (ratchet)")
	flag.Parse()

	if *skipJSON != "" {
		os.Exit(runSkipCheck(*skipJSON, *allowSkip))
	}
	os.Exit(runRepoGates(*cfgPath))
}

func runRepoGates(cfgPath string) int {
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: read %s: %v\n", cfgPath, err)
		return 2
	}
	var cfg Config
	if err := json.Unmarshal(raw, &cfg); err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: parse %s: %v\n", cfgPath, err)
		return 2
	}
	fnRe, err := compileOptional(cfg.ForbiddenFilenameRegex)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: forbidden_filename_regex: %v\n", err)
		return 2
	}
	testRe, err := compileOptional(cfg.ForbiddenTestNameRegex)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: forbidden_test_name_regex: %v\n", err)
		return 2
	}
	domainRe, err := compileOptional(cfg.ForbiddenDomainRegex)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: forbidden_domain_regex: %v\n", err)
		return 2
	}
	domainAllow, err := readDomainAllowTSV(cfg.DomainAllowTSV)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: domain_allow_tsv: %v\n", err)
		return 2
	}

	skipSet := toSet(cfg.SkipDirs)
	sharedSkip := toSet(cfg.SharedSkipRoots)
	var violations []string
	checkedGo := 0

	for _, root := range cfg.Roots {
		if _, err := os.Stat(root); os.IsNotExist(err) {
			continue
		}
		isSharedRoot := !sharedSkip[root]
		err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel := filepath.ToSlash(p)
			if d.IsDir() {
				if strings.HasPrefix(d.Name(), ".") || skipSet[d.Name()] || skipSet[rel] {
					return filepath.SkipDir
				}
				return nil
			}
			if !strings.HasSuffix(d.Name(), ".go") {
				return nil
			}
			checkedGo++
			isTest := strings.HasSuffix(d.Name(), "_test.go")
			if fnRe != nil && fnRe.MatchString(d.Name()) {
				violations = append(violations, fmt.Sprintf("%s: forbidden filename pattern", rel))
			}
			isShared := isSharedRoot && !matchesSharedSkip(rel, cfg.SharedSkipRoots)
			violations = append(violations, checkGoFile(rel, isTest, isShared, cfg, testRe, domainRe, domainAllow)...)
			return nil
		})
		if err != nil {
			fmt.Fprintf(os.Stderr, "gatecheck: walk %s: %v\n", root, err)
			return 2
		}
	}
	if checkedGo == 0 {
		fmt.Fprintln(os.Stderr, "gatecheck: no .go files checked — empty gate is not a pass")
		return 2
	}
	for k, n := range domainAllow {
		for ; n > 0; n-- {
			violations = append(violations, fmt.Sprintf("%s: stale domain allow entry %s", cfg.DomainAllowTSV, k))
		}
	}
	for _, pair := range cfg.SliceMapPairs {
		violations = append(violations, checkSliceMapPair(pair)...)
	}
	if len(cfg.VendorSHA256) > 0 {
		vViol, err := checkVendors(cfg)
		if err != nil {
			fmt.Fprintf(os.Stderr, "gatecheck: vendor scan: %v\n", err)
			return 2
		}
		violations = append(violations, vViol...)
	}
	if len(violations) > 0 {
		slices.Sort(violations)
		for _, v := range violations {
			fmt.Fprintln(os.Stderr, "FAIL:", v)
		}
		fmt.Fprintf(os.Stderr, "gatecheck: %d violation(s) across %d Go files\n", len(violations), checkedGo)
		return 1
	}
	fmt.Printf("PASS: gatecheck verified %d Go files with 0 violations\n", checkedGo)
	return 0
}

func runSkipCheck(path, allowPath string) int {
	allowed, err := readSkipAllowlist(allowPath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: read allow-skip %s: %v\n", allowPath, err)
		return 2
	}
	f, err := os.Open(path)
	if err != nil {
		fmt.Fprintf(os.Stderr, "gatecheck: open %s: %v\n", path, err)
		return 2
	}
	defer f.Close()
	type event struct {
		Action  string `json:"Action"`
		Package string `json:"Package"`
		Test    string `json:"Test"`
	}
	passed, skipped, failed := 0, 0, 0
	usedAllow := map[string]bool{}
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 64<<10), 4<<20)
	for sc.Scan() {
		var ev event
		if json.Unmarshal(sc.Bytes(), &ev) != nil || ev.Test == "" {
			continue
		}
		key := ev.Package + " " + ev.Test
		switch ev.Action {
		case "pass":
			passed++
		case "skip":
			if allowed[key] {
				usedAllow[key] = true
				continue
			}
			skipped++
			fmt.Fprintf(os.Stderr, "SKIP: %s\n", key)
		case "fail":
			failed++
			fmt.Fprintf(os.Stderr, "FAIL: %s\n", key)
		}
	}
	stale := 0
	for k := range allowed {
		if !usedAllow[k] {
			stale++
			fmt.Fprintf(os.Stderr, "STALE_ALLOW_SKIP: %s\n", k)
		}
	}
	if passed == 0 && skipped == 0 && failed == 0 && len(usedAllow) == 0 {
		fmt.Fprintln(os.Stderr, "gatecheck: no test events found")
		return 2
	}
	if skipped > 0 || failed > 0 || stale > 0 {
		fmt.Fprintf(os.Stderr, "gatecheck: %d skipped, %d failed, %d stale allowlist (%d passed)\n", skipped, failed, stale, passed)
		return 1
	}
	fmt.Printf("PASS: %d tests passed, %d allowed skips, 0 unexpected skips, 0 failed\n", passed, len(usedAllow))
	return 0
}

func readSkipAllowlist(path string) (map[string]bool, error) {
	out := map[string]bool{}
	if path == "" {
		return out, nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	for _, line := range strings.Split(string(b), "\n") {
		if idx := strings.Index(line, "#"); idx >= 0 {
			line = line[:idx]
		}
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) >= 2 {
			out[fields[0]+" "+fields[1]] = true
		}
	}
	return out, nil
}

func compileOptional(pat string) (*regexp.Regexp, error) {
	if pat == "" {
		return nil, nil
	}
	return regexp.Compile(pat)
}

func toSet(items []string) map[string]bool {
	m := make(map[string]bool, len(items))
	for _, s := range items {
		m[s] = true
	}
	return m
}

func matchesSharedSkip(rel string, prefixes []string) bool {
	for _, p := range prefixes {
		if rel == p || strings.HasPrefix(rel, p+"/") {
			return true
		}
	}
	return false
}

func hasAnyPrefix(s string, prefixes []string) bool {
	for _, p := range prefixes {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}
