package main

import (
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

func TestCheckGoFileCatchesAllRuleViolations(t *testing.T) {
	dir := t.TempDir()
	badProd := filepath.Join(dir, "core", "policy", "bad.go")
	if err := os.MkdirAll(filepath.Dir(badProd), 0o755); err != nil {
		t.Fatal(err)
	}
	src := `package policy

import (
	"database/sql"
	"os"
)

// explanatory comment slop
type BadRequest struct {
	TenantID string
}

func run(mode string) {
	_ = sql.ErrNoRows
	_ = os.Getenv("SECRET")
	_ = "forbidden-brand-secret"
	_ = "nhiên liệu"
	if mode == "dev" {
		_ = pkg.KnowledgeQuery{Text: "hi"}
	}
}
`
	if err := os.WriteFile(badProd, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	rel := filepath.ToSlash(badProd)
	cfg := Config{
		MaxProdLines:            5,
		NoCommentSlop:           true,
		ForbiddenStringLiterals: []string{"forbidden-brand"},
		PureDomainPrefixes:      []string{filepath.ToSlash(filepath.Join(dir, "core", "policy")) + "/"},
		ForbiddenDomainImports:  []string{"database/sql"},
		NoEnvPrefixes:           []string{filepath.ToSlash(filepath.Join(dir, "core")) + "/"},
		NoModeBranchPrefixes:    []string{filepath.ToSlash(filepath.Join(dir, "core")) + "/"},
		RequestForbiddenFields:  []string{"tenant"},
		RequiredStructFields: []RequiredStructField{
			{
				Prefixes:   []string{filepath.ToSlash(filepath.Join(dir, "core")) + "/"},
				StructName: "KnowledgeQuery",
				FieldName:  "EpochSignature",
			},
		},
	}
	domainRe := regexp.MustCompile(`nhiên liệu`)
	got := strings.Join(checkGoFile(rel, false, true, cfg, nil, domainRe, map[string]int{}), "\n")
	for _, want := range []string{
		"exceeds ceiling 5",
		"comment slop detected",
		`forbidden package "database/sql"`,
		"os.Getenv forbidden",
		`mode branch "dev" forbidden`,
		`forbidden string literal "forbidden-brand-secret"`,
		`domain literal "nhiên liệu" forbidden`,
		"request struct BadRequest.TenantID",
		"KnowledgeQuery literal missing required field EpochSignature",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing expected violation %q in:\n%s", want, got)
		}
	}
}

func TestCheckGoFileCatchesForbiddenTestNames(t *testing.T) {
	dir := t.TempDir()
	f := filepath.Join(dir, "sample_test.go")
	if err := os.WriteFile(f, []byte("package p\nimport \"testing\"\nfunc TestDanhTinh(t *testing.T) {}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	testRe := regexp.MustCompile(`DanhTinh`)
	got := strings.Join(checkGoFile(filepath.ToSlash(f), true, true, Config{}, testRe, nil, nil), "\n")
	if !strings.Contains(got, `forbidden test name "TestDanhTinh"`) {
		t.Errorf("expected forbidden test name violation, got:\n%s", got)
	}
}

func TestCheckSliceMapPairCatchesMismatch(t *testing.T) {
	dir := t.TempDir()
	sFile := filepath.Join(dir, "routes.go")
	mFile := filepath.Join(dir, "exec.go")
	os.WriteFile(sFile, []byte("package p\nvar routes = []int{RouteA, RouteB}\n"), 0o644)
	os.WriteFile(mFile, []byte("package p\nvar execs = map[int]int{p.RouteA: 1, p.RouteC: 2}\n"), 0o644)
	got := strings.Join(checkSliceMapPair(SliceMapPair{
		SliceFile: sFile, SliceVar: "routes", MapFile: mFile, MapVar: "execs",
	}), "\n")
	if !strings.Contains(got, "RouteB missing") || !strings.Contains(got, "RouteC missing") {
		t.Errorf("expected both RouteB and RouteC mismatches, got:\n%s", got)
	}
}

func TestSplitTokensCatchesVendorHashes(t *testing.T) {
	sum := sha256.Sum256([]byte("acmevendor"))
	wantHash := hex.EncodeToString(sum[:])
	for _, sample := range []string{"newAcmevendorClient", "ACMEVENDOR_KEY", "acmevendor5", "api.acmevendor.com"} {
		found := false
		for tok := range splitTokens(sample) {
			h := sha256.Sum256([]byte(tok))
			if hex.EncodeToString(h[:]) == wantHash {
				found = true
				break
			}
		}
		if !found {
			t.Errorf("expected %q to produce vendor token hash", sample)
		}
	}
}

func TestRunSkipCheckAndAllowlistRatchet(t *testing.T) {
	dir := t.TempDir()
	evFile := filepath.Join(dir, "events.json")
	allowFile := filepath.Join(dir, "allow.txt")
	passLine := "{\"Action\":\"pass\",\"Package\":\"p\",\"Test\":\"TestOK\"}\n"
	skipLine := "{\"Action\":\"skip\",\"Package\":\"p\",\"Test\":\"TestDB\"}\n"

	os.WriteFile(evFile, []byte(passLine), 0o644)
	if rc := runSkipCheck(evFile, ""); rc != 0 {
		t.Fatalf("all pass should return 0, got %d", rc)
	}

	os.WriteFile(evFile, []byte(passLine+skipLine), 0o644)
	if rc := runSkipCheck(evFile, ""); rc != 1 {
		t.Fatalf("unexpected skip should return 1, got %d", rc)
	}

	os.WriteFile(allowFile, []byte("# comment\np TestDB # requires PG\n"), 0o644)
	if rc := runSkipCheck(evFile, allowFile); rc != 0 {
		t.Fatalf("allowed skip should return 0, got %d", rc)
	}

	os.WriteFile(evFile, []byte(passLine), 0o644)
	if rc := runSkipCheck(evFile, allowFile); rc != 1 {
		t.Fatalf("stale allowlist entry should return 1, got %d", rc)
	}
}
