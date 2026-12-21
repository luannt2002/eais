package eais_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"strconv"
	"strings"
	"testing"
)

func TestFailFastNoDomainEnvReads(t *testing.T) {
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
	for _, path := range sharedGoFiles(t) {
		if !hasAnyPrefix(path, noEnvPrefixes) {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			sel, ok := call.Fun.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == "os" && (sel.Sel.Name == "Getenv" || sel.Sel.Name == "LookupEnv") {
				t.Errorf("%s:%d calls os.%s in domain package — inject validated config from internal/config instead", path, fset.Position(call.Pos()).Line, sel.Sel.Name)
			}
			return true
		})
	}
}

func TestFailFastNoDomainModeBranching(t *testing.T) {
	noModePrefixes := []string{
		"pkg/",
		"core/",
		"data/",
		"intelligence/intent/",
		"intelligence/router/",
		"intelligence/rag/",
		"intelligence/models/",
		"reliability/",
		"execution/",
		"plugins/",
	}
	for _, path := range sharedGoFiles(t) {
		if !hasAnyPrefix(path, noModePrefixes) {
			continue
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		ast.Inspect(f, func(n ast.Node) bool {
			bin, ok := n.(*ast.BinaryExpr)
			if !ok || (bin.Op != token.EQL && bin.Op != token.NEQ) {
				return true
			}
			for _, side := range []ast.Expr{bin.X, bin.Y} {
				if lit, ok := side.(*ast.BasicLit); ok && lit.Kind == token.STRING {
					if v, err := strconv.Unquote(lit.Value); err == nil && (v == "dev" || v == "prod") {
						t.Errorf("%s:%d branches on runtime mode %q in domain package — violates Dev/Prod Parity", path, fset.Position(bin.Pos()).Line, v)
					}
				}
			}
			return true
		})
	}
}

func hasAnyPrefix(path string, prefixes []string) bool {
	for _, pfx := range prefixes {
		if strings.HasPrefix(path, pfx) {
			return true
		}
	}
	return false
}
