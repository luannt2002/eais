package eais_test

import (
	"go/parser"
	"go/token"
	"io/fs"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestDAGPkgHasNoInternalImports(t *testing.T) {
	forbidden := []string{
		"github.com/luannt2002/eais/core",
		"github.com/luannt2002/eais/data",
		"github.com/luannt2002/eais/intelligence",
		"github.com/luannt2002/eais/reliability",
		"github.com/luannt2002/eais/observability",
		"github.com/luannt2002/eais/execution",
		"github.com/luannt2002/eais/plugins",
		"github.com/luannt2002/eais/internal",
		"github.com/luannt2002/eais/internal/store",
		"github.com/luannt2002/eais/cmd",
		"github.com/luannt2002/eais/evals",
	}
	assertNoForbiddenImports(t, "pkg", forbidden, false, "keep pkg/ pure with zero internal repository imports")
}

func TestDAGCoreHasNoUpperLayerImports(t *testing.T) {
	forbidden := []string{
		"github.com/luannt2002/eais/data",
		"github.com/luannt2002/eais/intelligence",
		"github.com/luannt2002/eais/reliability",
		"github.com/luannt2002/eais/observability",
		"github.com/luannt2002/eais/execution",
		"github.com/luannt2002/eais/plugins",
		"github.com/luannt2002/eais/internal",
		"github.com/luannt2002/eais/internal/store",
		"github.com/luannt2002/eais/cmd",
		"github.com/luannt2002/eais/evals",
	}
	assertNoForbiddenImports(t, "core", forbidden, false, "keep core/ strictly one-way with zero upper-layer imports")
}

func TestDAGHTTPAPIHasNoPGStoreImports(t *testing.T) {
	forbidden := []string{
		"github.com/luannt2002/eais/internal/store/pg",
	}
	assertNoForbiddenImports(t, "internal/httpapi", forbidden, true, "depend on internal/store/contracts interfaces instead of internal/store/pg")
}

func assertNoForbiddenImports(t *testing.T, root string, forbidden []string, prodOnly bool, fixHint string) {
	t.Helper()
	checked := 0
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if d.Name() == "testdata" || strings.HasPrefix(d.Name(), ".") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") {
			return nil
		}
		if prodOnly && strings.HasSuffix(path, "_test.go") {
			return nil
		}
		checked++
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
				if val == bad || strings.HasPrefix(val, bad+"/") {
					t.Errorf("[%s] -> [imports forbidden package %q] -> [FIX: %s]", filepath.ToSlash(path), val, fixHint)
					break
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
	if checked == 0 {
		t.Fatalf("no Go files found under %s", root)
	}
}
