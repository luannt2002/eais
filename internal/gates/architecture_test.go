package eais_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

var tenantRoots = map[string]bool{"internal/testkit": true, "case-studies": true, "tools": true}

func sharedGoFiles(t *testing.T) []string {
	t.Helper()
	var files []string
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != "." && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata" || tenantRoots[path] || path == "docs/sources") {
				return filepath.SkipDir
			}
			return nil
		}
		if strings.HasSuffix(path, ".go") && !strings.HasSuffix(path, "_test.go") {
			files = append(files, filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("duyệt repo: %v", err)
	}
	if len(files) == 0 {
		t.Fatal("không thấy tệp .go dùng chung nào: cổng rỗng không phải xanh")
	}
	return files
}

var tenantMarkers = []string{"abc-infra", "xyz-sports", "construction", "sports", "chat-commerce"}

func TestSharedCodeHasNoTenantLiterals(t *testing.T) {
	var hits []string
	for _, path := range sharedGoFiles(t) {
		hits = append(hits, tenantLiterals(t, path)...)
	}
	for _, h := range hits {
		t.Errorf("mã dùng chung mang tên tenant: %s", h)
	}
}

func tenantLiterals(t *testing.T, path string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("đọc %s: %v", path, err)
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		for _, m := range tenantMarkers {
			if strings.Contains(strings.ToLower(s), m) {
				out = append(out, fset.Position(lit.Pos()).String()+" "+lit.Value)
			}
		}
		return true
	})
	return out
}

var domainWord = regexp.MustCompile(`(?i)(?:^|[^\p{L}\p{M}\p{N}])(projects?|equipment|fuel|nhiên liệu|dầu|lít|khối|thiết bị|dự án|chuyến|xe|prj-\d+|ex-\d+)(?:$|[^\p{L}\p{M}\p{N}])`)

var domainWholeLiteral = []string{"máy"}

const domainAllowFile = "testdata/allowed-domain-words.tsv"

func TestSharedCodeHasNoDomainLiterals(t *testing.T) {
	allowed := readDomainAllow(t, domainAllowFile)
	for _, path := range sharedGoFiles(t) {
		for _, h := range domainLiterals(t, path) {
			if k := path + "\t" + h[1]; allowed[k] > 0 {
				allowed[k]--
				continue
			}
			t.Errorf("mã dùng chung mang từ miền: %s %s — gỡ, hoặc ghi nợ vào %s dòng:\n%s\t%s\tF-0xx\t<lý do>", h[0], h[1], domainAllowFile, path, h[1])
		}
	}
	var thua []string
	for k, n := range allowed {
		for ; n > 0; n-- {
			thua = append(thua, k)
		}
	}
	sort.Strings(thua)
	for _, k := range thua {
		t.Errorf("%s: mục thừa, không còn trong mã — xoá mục: %s", domainAllowFile, k)
	}
}

func readDomainAllow(t *testing.T, file string) map[string]int {
	t.Helper()
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	fcode := regexp.MustCompile(`^F-\d{3}$`)
	out := map[string]int{}
	for i, line := range strings.Split(string(b), "\n") {
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 || !fcode.MatchString(f[2]) || strings.TrimSpace(f[3]) == "" {
			t.Fatalf("%s:%d: cần '<tệp>\\t<literal>\\t<F-0xx>\\t<lý do>', gặp %q", file, i+1, line)
		}
		if v, err := strconv.Unquote(f[1]); err != nil || strconv.Quote(v) != f[1] {
			t.Fatalf("%s:%d: literal %s không ở dạng strconv.Quote", file, i+1, f[1])
		}
		out[f[0]+"\t"+f[1]]++
	}
	return out
}

func domainLiterals(t *testing.T, path string) [][2]string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("đọc %s: %v", path, err)
	}
	var out [][2]string
	ast.Inspect(f, func(n ast.Node) bool {
		lit, ok := n.(*ast.BasicLit)
		if !ok || lit.Kind != token.STRING {
			return true
		}
		s, err := strconv.Unquote(lit.Value)
		if err != nil {
			return true
		}
		hit := domainWord.MatchString(s)
		for _, w := range domainWholeLiteral {
			hit = hit || strings.EqualFold(strings.TrimSpace(s), w)
		}
		if hit {
			out = append(out, [2]string{fset.Position(lit.Pos()).String(), strconv.Quote(s)})
		}
		return true
	})
	return out
}

func TestRequestTypesHaveNoTenantField(t *testing.T) {
	var hits []string
	for _, path := range sharedGoFiles(t) {
		hits = append(hits, tenantFieldsInRequests(t, path)...)
	}
	for _, h := range hits {
		t.Errorf("kiểu yêu cầu mang tenant (tenant phải đến từ Principal): %s", h)
	}
}

func tenantFieldsInRequests(t *testing.T, path string) []string {
	t.Helper()
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("đọc %s: %v", path, err)
	}
	var out []string
	ast.Inspect(f, func(n ast.Node) bool {
		ts, ok := n.(*ast.TypeSpec)
		if !ok || !strings.HasSuffix(ts.Name.Name, "Request") {
			return true
		}
		st, ok := ts.Type.(*ast.StructType)
		if !ok {
			return true
		}
		for _, field := range st.Fields.List {
			var names []string
			for _, id := range field.Names {
				names = append(names, id.Name)
			}
			typ := fmt.Sprint(field.Type)
			if len(names) == 0 {
				names = append(names, typ)
			}
			tag := ""
			if field.Tag != nil {
				tag = field.Tag.Value
			}
			for _, name := range names {
				if strings.Contains(strings.ToLower(name+" "+tag), "tenant") || strings.Contains(typ, "Principal") {
					out = append(out, fmt.Sprintf("%s %s.%s", fset.Position(field.Pos()), ts.Name.Name, name))
				}
			}
		}
		return true
	})
	return out
}

func TestPureDomainLayerImports(t *testing.T) {
	purePrefixes := []string{
		"core/contracts/",
		"core/decimal/",
		"core/policy/",
		"intelligence/router/",
		"intelligence/rag/",
		"data/sourceoftruth/",
	}
	forbidden := []string{
		"github.com/jackc/pgx",
		"database/sql",
		"github.com/xuri/excelize",
		"archive/zip",
	}
	for _, path := range sharedGoFiles(t) {
		isPure := false
		for _, pfx := range purePrefixes {
			if strings.HasPrefix(path, pfx) {
				isPure = true
				break
			}
		}
		if !isPure {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports %s: %v", path, err)
		}
		for _, imp := range f.Imports {
			val, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			for _, bad := range forbidden {
				if strings.HasPrefix(val, bad) {
					t.Errorf("pure domain file %s imports forbidden infra package %q — inject via interface (DIP)", path, val)
				}
			}
		}
	}
}

func TestImplementedRoutesMatchRouteExecutors(t *testing.T) {
	contractsRoutes := extractIdentSlice(t, "core/contracts/route.go", "implementedRoutes")
	executorRoutes := extractMapSelectorKeys(t, "execution/pipeline/route_executors.go", "routeExecutors")
	if len(contractsRoutes) == 0 || len(executorRoutes) == 0 {
		t.Fatalf("failed to extract routes: contracts=%v executors=%v", contractsRoutes, executorRoutes)
	}
	for r := range contractsRoutes {
		if !executorRoutes[r] {
			t.Errorf("implemented route %s in core/contracts/route.go has no entry in execution/pipeline/route_executors.go", r)
		}
	}
	for r := range executorRoutes {
		if !contractsRoutes[r] {
			t.Errorf("executor route %s in execution/pipeline/route_executors.go is missing from implementedRoutes in core/contracts/route.go", r)
		}
	}
}

func extractIdentSlice(t *testing.T, path, varName string) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) == 0 || vs.Names[0].Name != varName || len(vs.Values) == 0 {
			return true
		}
		cl, ok := vs.Values[0].(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, elt := range cl.Elts {
			if id, ok := elt.(*ast.Ident); ok {
				out[id.Name] = true
			}
		}
		return false
	})
	return out
}

func extractMapSelectorKeys(t *testing.T, path, varName string) map[string]bool {
	t.Helper()
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		t.Fatalf("parse %s: %v", path, err)
	}
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) == 0 || vs.Names[0].Name != varName || len(vs.Values) == 0 {
			return true
		}
		cl, ok := vs.Values[0].(*ast.CompositeLit)
		if !ok {
			return true
		}
		for _, elt := range cl.Elts {
			kv, ok := elt.(*ast.KeyValueExpr)
			if !ok {
				continue
			}
			if sel, ok := kv.Key.(*ast.SelectorExpr); ok {
				out[sel.Sel.Name] = true
			}
		}
		return false
	})
	return out
}

func TestNoDomainEnvOrModeBranching(t *testing.T) {
	noEnvPrefixes := []string{
		"pkg/",
		"core/",
		"data/",
		"intelligence/intent/",
		"intelligence/router/",
		"intelligence/rag/",
		"reliability/",
		"execution/",
		"plugins/",
	}
	noModePrefixes := append(append([]string{}, noEnvPrefixes...), "intelligence/models/")
	for _, path := range sharedGoFiles(t) {
		checkEnv := false
		for _, pfx := range noEnvPrefixes {
			if strings.HasPrefix(path, pfx) {
				checkEnv = true
				break
			}
		}
		checkMode := checkEnv
		if !checkMode {
			for _, pfx := range noModePrefixes {
				if strings.HasPrefix(path, pfx) {
					checkMode = true
					break
				}
			}
		}
		if !checkMode {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			if checkEnv {
				if call, ok := n.(*ast.CallExpr); ok {
					if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
						if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
							t.Errorf("%s:%d calls os.%s in domain package — inject config from cmd/ instead", path, fset.Position(call.Pos()).Line, sel.Sel.Name)
						}
					}
				}
			}
			if bin, ok := n.(*ast.BinaryExpr); ok && (bin.Op == token.EQL || bin.Op == token.NEQ) {
				for _, side := range []ast.Expr{bin.X, bin.Y} {
					if lit, ok := side.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if v, err := strconv.Unquote(lit.Value); err == nil && (v == "dev" || v == "prod") {
							t.Errorf("%s:%d branches on runtime mode %q in domain package — violates Dev/Prod Parity", path, fset.Position(bin.Pos()).Line, v)
						}
					}
				}
			}
			return true
		})
	}
}

func TestKnowledgeQueryAlwaysSetsEpochSignature(t *testing.T) {
	for _, path := range sharedGoFiles(t) {
		if !strings.HasPrefix(path, "execution/pipeline/") && !strings.HasPrefix(path, "cmd/eais/") && !strings.HasPrefix(path, "internal/") {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			cl, ok := n.(*ast.CompositeLit)
			if !ok {
				return true
			}
			sel, ok := cl.Type.(*ast.SelectorExpr)
			if !ok || sel.Sel.Name != "KnowledgeQuery" {
				return true
			}
			hasEpoch := false
			for _, elt := range cl.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if id, ok := kv.Key.(*ast.Ident); ok && id.Name == "EpochSignature" {
						hasEpoch = true
						break
					}
				}
			}
			if !hasEpoch {
				t.Errorf("%s:%d constructs KnowledgeQuery without EpochSignature — risk of stale pack cache", path, fset.Position(cl.Pos()).Line)
			}
			return true
		})
	}
}

var ticketTestFileRe = regexp.MustCompile(`(^|/)(u3b|a25|a29|k1v2|q11|l5b|overlap_\d+|s4cs\d+|tier_\d+|.*_round[2-9])_.*_test\.go$|(^|/)(u3b|a25|k1v2|q11|l5b|overlap_\d+|s4cs\d+|tier_\d+|.*_round[2-9])_test\.go$`)

func TestNoTicketOrRoundTestFilenames(t *testing.T) {
	roots := []string{"pkg", "core", "data", "intelligence", "reliability", "execution", "plugins", "platform", "observability", "cmd", "internal", "evals"}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() {
				return nil
			}
			p := filepath.ToSlash(path)
			if strings.HasSuffix(p, "_test.go") && ticketTestFileRe.MatchString(p) {
				t.Errorf("[%s] -> [Ticket/round-named test file causes test explosion] -> [FIX: merge assertions into <feature>_test.go using table-driven tests]", p)
			}
			return nil
		})
	}
}

func TestNoMainPackagesInDataDirs(t *testing.T) {
	for _, root := range []string{"internal/testkit"} {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.PackageClauseOnly)
			if err != nil {
				return nil
			}
			if f.Name.Name == "main" {
				t.Errorf("[%s] -> [package main binary inside data/example directory] -> [FIX: move CLI binary into tools/ or cmd/]", filepath.ToSlash(path))
			}
			return nil
		})
	}
}

func TestCleanRootNoStrayMarkdownOrTxt(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read root: %v", err)
	}
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		if (strings.HasSuffix(name, ".md") && name != "README.md") || strings.HasSuffix(name, ".txt") {
			t.Errorf("[%s] -> [Stray documentation or text file in repo root] -> [FIX: move documentation into docs/ or delete temporary txt]", name)
		}
	}
}

func TestCmdEAISHasNoDirectPGXImports(t *testing.T) {
	for _, dir := range []string{"cmd/eais", "internal/httpapi", "internal/cli", "internal/runtime"} {
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatalf("read %s: %v", dir, err)
		}
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
				continue
			}
			path := filepath.Join(dir, e.Name())
			fset := token.NewFileSet()
			f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
			if err != nil {
				t.Fatalf("parse %s: %v", path, err)
			}
			for _, imp := range f.Imports {
				val := strings.Trim(imp.Path.Value, `"`)
				if strings.HasPrefix(val, "github.com/jackc/pgx") {
					t.Errorf("[%s] -> [Direct pgx SQL import inside thin entrypoint/transport layer] -> [FIX: move SQL persistence into platform/pgstore and inject via interface]", filepath.ToSlash(path))
				}
			}
		}
	}
}

func TestCmdEAISThinCompositionRoot(t *testing.T) {
	const maxProdFiles = 5
	entries, err := os.ReadDir("cmd/eais")
	if err != nil {
		t.Fatalf("read cmd/eais: %v", err)
	}
	var prodFiles []string
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".go") && !strings.HasSuffix(e.Name(), "_test.go") {
			prodFiles = append(prodFiles, e.Name())
		}
	}
	if len(prodFiles) > maxProdFiles {
		t.Errorf("[cmd/eais] (%d prod files > %d: %v) -> [Composition root bloated with handlers/business logic] -> [FIX: move HTTP handlers into internal/httpapi, wiring into internal/runtime, CLI into internal/cli]", len(prodFiles), maxProdFiles, prodFiles)
	}
}

func TestProdGoFileLineCeiling(t *testing.T) {
	const maxLines = 350
	roots := []string{"pkg", "core", "data", "intelligence", "reliability", "execution", "plugins", "platform", "observability", "cmd", "internal", "evals"}
	for _, root := range roots {
		_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
			if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
				return nil
			}
			raw, rerr := os.ReadFile(path)
			if rerr != nil {
				return rerr
			}
			lines := strings.Count(string(raw), "\n")
			if len(raw) > 0 && raw[len(raw)-1] != '\n' {
				lines++
			}
			if lines > maxLines {
				t.Errorf("[%s] (%d lines > %d) -> [Production Go file exceeds 350-line SRP ceiling] -> [FIX: split cohesive responsibilities into smaller files or canonical domain packages]", filepath.ToSlash(path), lines, maxLines)
			}
			return nil
		})
	}
}

func TestExecutionLayerHasNoDirectPGXImports(t *testing.T) {
	err := filepath.WalkDir("execution", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			return nil
		}
		for _, imp := range f.Imports {
			if strings.Contains(imp.Path.Value, "jackc/pgx") {
				t.Errorf("[%s] -> [Direct pgx import %s in execution/ violates DIP] -> [FIX: define pure port interface in execution/ and move pgx adapter into platform/pgstore/]", filepath.ToSlash(path), imp.Path.Value)
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk execution: %v", err)
	}
}

func TestNoYAMLFilesOutsideInfra(t *testing.T) {
	err := filepath.WalkDir(".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			switch d.Name() {
			case ".git", "node_modules", ".github", "deploy":
				return filepath.SkipDir
			}
			return nil
		}
		lower := strings.ToLower(path)
		if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") {
			t.Errorf("[%s] -> [YAML file forbidden outside .github/ and deploy/] -> [FIX: convert to .json or PostgreSQL seed SQL in db/seeds/]", filepath.ToSlash(path))
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk repo: %v", err)
	}
}

func TestPkgHasNoInternalDomainImports(t *testing.T) {
	forbidden := []string{
		"github.com/luannt2002/eais/core/",
		"github.com/luannt2002/eais/data/",
		"github.com/luannt2002/eais/intelligence/",
		"github.com/luannt2002/eais/reliability/",
		"github.com/luannt2002/eais/observability/",
		"github.com/luannt2002/eais/execution/",
		"github.com/luannt2002/eais/plugins/",
		"github.com/luannt2002/eais/internal/",
		"github.com/luannt2002/eais/platform/",
	}
	err := filepath.WalkDir("pkg", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports %s: %v", path, err)
		}
		for _, imp := range f.Imports {
			val, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			for _, bad := range forbidden {
				if strings.HasPrefix(val, bad) || val == strings.TrimSuffix(bad, "/") {
					t.Errorf("[%s] -> [pkg/ file imports forbidden internal domain package %q] -> [FIX: keep pkg/ pure with zero internal domain dependencies]", filepath.ToSlash(path), val)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk pkg: %v", err)
	}
}

func TestCoreHasNoUpperLayerImports(t *testing.T) {
	forbidden := []string{
		"github.com/luannt2002/eais/data/",
		"github.com/luannt2002/eais/intelligence/",
		"github.com/luannt2002/eais/reliability/",
		"github.com/luannt2002/eais/observability/",
		"github.com/luannt2002/eais/execution/",
		"github.com/luannt2002/eais/plugins/",
		"github.com/luannt2002/eais/internal/",
		"github.com/luannt2002/eais/platform/",
	}
	err := filepath.WalkDir("core", func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") {
			return nil
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse imports %s: %v", path, err)
		}
		for _, imp := range f.Imports {
			val, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				continue
			}
			for _, bad := range forbidden {
				if strings.HasPrefix(val, bad) || val == strings.TrimSuffix(bad, "/") {
					t.Errorf("[%s] -> [core/ file imports forbidden upper-layer package %q] -> [FIX: keep core/ pure 1-way DAG with zero upper-layer imports]", filepath.ToSlash(path), val)
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk core: %v", err)
	}
}
