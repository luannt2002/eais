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
		"github.com/luannt2002/eais/platform",
		"github.com/luannt2002/eais/internal",
		"github.com/luannt2002/eais/cmd",
		"github.com/luannt2002/eais/evals",
	}
	assertNoForbiddenImports(t, "pkg", forbidden, "keep pkg/ pure with zero internal repository imports")
}

func TestDAGCoreHasNoUpperLayerImports(t *testing.T) {
	forbidden := []string{
		"github.com/luannt2002/eais/data",
		"github.com/luannt2002/eais/intelligence",
		"github.com/luannt2002/eais/reliability",
		"github.com/luannt2002/eais/observability",
		"github.com/luannt2002/eais/execution",
		"github.com/luannt2002/eais/plugins",
		"github.com/luannt2002/eais/platform",
		"github.com/luannt2002/eais/internal",
		"github.com/luannt2002/eais/cmd",
		"github.com/luannt2002/eais/evals",
	}
	assertNoForbiddenImports(t, "core", forbidden, "keep core/ strictly one-way with zero upper-layer imports")
}

func assertNoForbiddenImports(t *testing.T, root string, forbidden []string, fixHint string) {
	t.Helper()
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
				}
			}
		}
		return nil
	})
	if err != nil {
		t.Fatalf("walk %s: %v", root, err)
	}
}
