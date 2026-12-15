package main

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
)

func checkGoFile(rel string, isTest, isShared bool, cfg Config, testRe, domainRe *regexp.Regexp, domainAllow map[string]int) []string {
	var out []string
	raw, err := os.ReadFile(rel)
	if err != nil {
		return []string{fmt.Sprintf("%s: read error: %v", rel, err)}
	}
	if !isTest && cfg.MaxProdLines > 0 {
		lines := strings.Count(string(raw), "\n")
		if len(raw) > 0 && raw[len(raw)-1] != '\n' {
			lines++
		}
		if lines > cfg.MaxProdLines {
			out = append(out, fmt.Sprintf("%s: %d lines exceeds ceiling %d", rel, lines, cfg.MaxProdLines))
		}
	}
	mode := parser.SkipObjectResolution
	if cfg.NoCommentSlop {
		mode |= parser.ParseComments
	}
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, rel, raw, mode)
	if err != nil {
		return append(out, fmt.Sprintf("%s: parse error: %v", rel, err))
	}
	if cfg.NoCommentSlop {
		for _, cg := range f.Comments {
			for _, c := range cg.List {
				if !strings.HasPrefix(c.Text, "//go:") {
					out = append(out, fmt.Sprintf("%s:%d: comment slop detected", rel, fset.Position(c.Pos()).Line))
				}
			}
		}
	}
	if isTest {
		if testRe != nil {
			for _, decl := range f.Decls {
				if fn, ok := decl.(*ast.FuncDecl); ok && strings.HasPrefix(fn.Name.Name, "Test") && testRe.MatchString(fn.Name.Name) {
					out = append(out, fmt.Sprintf("%s: forbidden test name %q", rel, fn.Name.Name))
				}
			}
		}
		return out
	}
	if hasAnyPrefix(rel, cfg.PureDomainPrefixes) {
		for _, imp := range f.Imports {
			if val, err := strconv.Unquote(imp.Path.Value); err == nil {
				for _, bad := range cfg.ForbiddenDomainImports {
					if val == bad || strings.HasPrefix(val, bad+"/") {
						out = append(out, fmt.Sprintf("%s: pure domain imports forbidden package %q", rel, val))
					}
				}
			}
		}
	}
	checkEnv := hasAnyPrefix(rel, cfg.NoEnvPrefixes)
	checkMode := hasAnyPrefix(rel, cfg.NoModeBranchPrefixes)
	var reqFields []RequiredStructField
	for _, rf := range cfg.RequiredStructFields {
		if hasAnyPrefix(rel, rf.Prefixes) {
			reqFields = append(reqFields, rf)
		}
	}
	ast.Inspect(f, func(n ast.Node) bool {
		if isShared {
			if lit, ok := n.(*ast.BasicLit); ok && lit.Kind == token.STRING {
				if s, err := strconv.Unquote(lit.Value); err == nil {
					lower := strings.ToLower(s)
					for _, m := range cfg.ForbiddenStringLiterals {
						if strings.Contains(lower, m) {
							out = append(out, fmt.Sprintf("%s:%d: forbidden string literal %s", rel, fset.Position(lit.Pos()).Line, lit.Value))
						}
					}
					hitDomain := domainRe != nil && domainRe.MatchString(s)
					for _, w := range cfg.ForbiddenDomainWholeWords {
						hitDomain = hitDomain || strings.EqualFold(strings.TrimSpace(s), w)
					}
					if hitDomain {
						q := strconv.Quote(s)
						if k := rel + "\t" + q; domainAllow[k] > 0 {
							domainAllow[k]--
						} else {
							out = append(out, fmt.Sprintf("%s:%d: domain literal %s forbidden in shared code", rel, fset.Position(lit.Pos()).Line, q))
						}
					}
				}
			}
			if ts, ok := n.(*ast.TypeSpec); ok && strings.HasSuffix(ts.Name.Name, "Request") {
				if st, ok := ts.Type.(*ast.StructType); ok {
					out = append(out, checkRequestStruct(rel, fset, ts.Name.Name, st, cfg)...)
				}
			}
		}
		if checkEnv {
			if call, ok := n.(*ast.CallExpr); ok {
				if sel, ok := call.Fun.(*ast.SelectorExpr); ok {
					if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
						out = append(out, fmt.Sprintf("%s:%d: os.%s forbidden in domain package", rel, fset.Position(call.Pos()).Line, sel.Sel.Name))
					}
				}
			}
		}
		if checkMode {
			if bin, ok := n.(*ast.BinaryExpr); ok && (bin.Op == token.EQL || bin.Op == token.NEQ) {
				for _, side := range []ast.Expr{bin.X, bin.Y} {
					if lit, ok := side.(*ast.BasicLit); ok && lit.Kind == token.STRING {
						if v, err := strconv.Unquote(lit.Value); err == nil && (v == "dev" || v == "prod") {
							out = append(out, fmt.Sprintf("%s:%d: mode branch %q forbidden in domain package", rel, fset.Position(bin.Pos()).Line, v))
						}
					}
				}
			}
		}
		if len(reqFields) > 0 {
			if cl, ok := n.(*ast.CompositeLit); ok {
				if sel, ok := cl.Type.(*ast.SelectorExpr); ok {
					for _, rf := range reqFields {
						if sel.Sel.Name == rf.StructName && !hasStructKey(cl, rf.FieldName) {
							out = append(out, fmt.Sprintf("%s:%d: %s literal missing required field %s", rel, fset.Position(cl.Pos()).Line, rf.StructName, rf.FieldName))
						}
					}
				}
			}
		}
		return true
	})
	return out
}

func checkRequestStruct(rel string, fset *token.FileSet, structName string, st *ast.StructType, cfg Config) []string {
	var out []string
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
			combined := strings.ToLower(name + " " + tag)
			bad := false
			for _, f := range cfg.RequestForbiddenFields {
				if strings.Contains(combined, f) {
					bad = true
					break
				}
			}
			for _, ft := range cfg.RequestForbiddenTypes {
				if strings.Contains(typ, ft) {
					bad = true
					break
				}
			}
			if bad {
				out = append(out, fmt.Sprintf("%s:%d: request struct %s.%s contains forbidden tenant/principal field", rel, fset.Position(field.Pos()).Line, structName, name))
			}
		}
	}
	return out
}

func hasStructKey(cl *ast.CompositeLit, fieldName string) bool {
	for _, elt := range cl.Elts {
		if kv, ok := elt.(*ast.KeyValueExpr); ok {
			if id, ok := kv.Key.(*ast.Ident); ok && id.Name == fieldName {
				return true
			}
		}
	}
	return false
}

func readDomainAllowTSV(file string) (map[string]int, error) {
	out := map[string]int{}
	if file == "" {
		return out, nil
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, err
	}
	fcode := regexp.MustCompile(`^F-\d{3}$`)
	for i, line := range strings.Split(string(b), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		f := strings.Split(line, "\t")
		if len(f) != 4 || !fcode.MatchString(f[2]) || strings.TrimSpace(f[3]) == "" {
			return nil, fmt.Errorf("%s:%d: invalid TSV row", file, i+1)
		}
		if v, err := strconv.Unquote(f[1]); err != nil || strconv.Quote(v) != f[1] {
			return nil, fmt.Errorf("%s:%d: literal not strconv.Quote formatted", file, i+1)
		}
		out[f[0]+"\t"+f[1]]++
	}
	return out, nil
}

func checkSliceMapPair(pair SliceMapPair) []string {
	sliceKeys, err := extractSliceIdents(pair.SliceFile, pair.SliceVar)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", pair.SliceFile, err)}
	}
	mapKeys, err := extractMapSelectors(pair.MapFile, pair.MapVar)
	if err != nil {
		return []string{fmt.Sprintf("%s: %v", pair.MapFile, err)}
	}
	if len(sliceKeys) == 0 || len(mapKeys) == 0 {
		return []string{fmt.Sprintf("slice_map_pair empty: %s.%s=%d %s.%s=%d", pair.SliceFile, pair.SliceVar, len(sliceKeys), pair.MapFile, pair.MapVar, len(mapKeys))}
	}
	var out []string
	for k := range sliceKeys {
		if !mapKeys[k] {
			out = append(out, fmt.Sprintf("%s.%s entry %s missing in %s.%s", pair.SliceFile, pair.SliceVar, k, pair.MapFile, pair.MapVar))
		}
	}
	for k := range mapKeys {
		if !sliceKeys[k] {
			out = append(out, fmt.Sprintf("%s.%s entry %s missing in %s.%s", pair.MapFile, pair.MapVar, k, pair.SliceFile, pair.SliceVar))
		}
	}
	return out
}

func extractSliceIdents(path, varName string) (map[string]bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) == 0 || vs.Names[0].Name != varName || len(vs.Values) == 0 {
			return true
		}
		if cl, ok := vs.Values[0].(*ast.CompositeLit); ok {
			for _, elt := range cl.Elts {
				if id, ok := elt.(*ast.Ident); ok {
					out[id.Name] = true
				}
			}
			return false
		}
		return true
	})
	return out, nil
}

func extractMapSelectors(path, varName string) (map[string]bool, error) {
	f, err := parser.ParseFile(token.NewFileSet(), path, nil, parser.SkipObjectResolution)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	ast.Inspect(f, func(n ast.Node) bool {
		vs, ok := n.(*ast.ValueSpec)
		if !ok || len(vs.Names) == 0 || vs.Names[0].Name != varName || len(vs.Values) == 0 {
			return true
		}
		if cl, ok := vs.Values[0].(*ast.CompositeLit); ok {
			for _, elt := range cl.Elts {
				if kv, ok := elt.(*ast.KeyValueExpr); ok {
					if sel, ok := kv.Key.(*ast.SelectorExpr); ok {
						out[sel.Sel.Name] = true
					}
				}
			}
			return false
		}
		return true
	})
	return out, nil
}

func checkVendors(cfg Config) ([]string, error) {
	hashes := toSet(cfg.VendorSHA256)
	exts := toSet(cfg.VendorScanExts)
	skip := toSet(cfg.VendorSkipDirs)
	var violations []string
	err := filepath.WalkDir(".", func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if p != "." && (strings.HasPrefix(d.Name(), ".") || skip[d.Name()]) {
				return filepath.SkipDir
			}
			return nil
		}
		if len(exts) > 0 && !exts[strings.ToLower(filepath.Ext(d.Name()))] {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, hits := filepath.ToSlash(p), []string(nil)
		for w := range splitTokens(rel + "\n" + string(b)) {
			if sum := sha256.Sum256([]byte(w)); hashes[hex.EncodeToString(sum[:])] {
				hits = append(hits, w)
			}
		}
		if len(hits) > 0 {
			slices.Sort(hits)
			violations = append(violations, fmt.Sprintf("%s: vendor token(s) %v forbidden in code", rel, hits))
		}
		return nil
	})
	return violations, err
}

func splitTokens(s string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(s, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		rs := []rune(w)
		out[strings.ToLower(w)] = true
		for start, i := 0, 1; i <= len(rs); i++ {
			if i == len(rs) || (unicode.IsLower(rs[i-1]) && unicode.IsUpper(rs[i])) || unicode.IsDigit(rs[i-1]) != unicode.IsDigit(rs[i]) {
				out[strings.ToLower(string(rs[start:i]))] = true
				start = i
			}
		}
	}
	return out
}
