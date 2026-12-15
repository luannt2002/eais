package main

import (
	"bufio"
	"fmt"
	"go/ast"
	"go/parser"
	"go/scanner"
	"go/token"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"unicode"
	"unicode/utf8"
)

func main() { os.Exit(run(os.Args[1:], os.Stdout, os.Stderr)) }

type declInfo struct {
	body   string
	isTest bool
}

func run(args []string, out, errw io.Writer) int {
	if len(args) < 2 || len(args) > 3 {
		fmt.Fprintln(errw, "dùng: so-than <cây gốc> <cây mới> [tệp đổi có chủ ý]")
		return 2
	}
	var trees [2]map[string]declInfo
	for i, root := range args[:2] {
		m, err := scanTree(root)
		if err != nil {
			fmt.Fprintln(errw, err)
			return 2
		}
		if len(m) == 0 {
			fmt.Fprintf(errw, "%s: không có khai báo nào trong tệp _test.go — rỗng không phải xanh\n", root)
			return 2
		}
		trees[i] = m
	}
	intentional := map[string]string{}
	if len(args) == 3 {
		var err error
		if intentional, err = loadIntentional(args[2]); err != nil {
			fmt.Fprintln(errw, err)
			return 2
		}
	}
	a, b := trees[0], trees[1]
	var changed, removed, added []string
	for k, x := range a {
		if y, ok := b[k]; !ok {
			removed = append(removed, k)
		} else if x.body != y.body {
			changed = append(changed, k)
		}
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			added = append(added, k)
		}
	}
	sort.Strings(changed)
	sort.Strings(removed)
	sort.Strings(added)
	countTests := func(m map[string]declInfo) (n int) {
		for _, x := range m {
			if x.isTest {
				n++
			}
		}
		return n
	}
	fmt.Fprintf(out, "gốc %d khai báo (%d test) · mới %d khai báo (%d test) · đổi thân %d · mất %d · mới %d\n",
		len(a), countTests(a), len(b), countTests(b), len(changed), len(removed), len(added))
	undeclared, used := 0, map[string]bool{}
	for _, k := range changed {
		name := k[strings.LastIndexByte(k, ' ')+1:]
		if reason, ok := intentional[name]; ok {
			used[name] = true
			fmt.Fprintf(out, "  đổi có chủ ý: %s — %s\n", k, reason)
			continue
		}
		undeclared++
		if b[k].isTest {
			fmt.Fprintf(out, "  ĐỔI THÂN (test): %s\n", k)
		} else {
			fmt.Fprintf(out, "  ĐỔI (khai báo khác): %s\n", k)
		}
	}
	for _, k := range removed {
		fmt.Fprintf(out, "  mất: %s\n", k)
	}
	for _, k := range added {
		fmt.Fprintf(out, "  mới: %s\n", k)
	}
	var unused []string
	for name := range intentional {
		if !used[name] {
			unused = append(unused, name)
		}
	}
	sort.Strings(unused)
	for _, name := range unused {
		fmt.Fprintf(out, "  THỪA: %s khai đổi có chủ ý mà không đổi thân — bỏ mục\n", name)
	}
	if undeclared > 0 || len(unused) > 0 {
		fmt.Fprintf(out, "ĐỎ: %d khai báo đổi thân không khai, %d mục khai thừa\n", undeclared, len(unused))
		return 1
	}
	fmt.Fprintln(out, "XANH: không khai báo test nào đổi thân ngoài tệp đổi có chủ ý")
	return 0
}

func scanTree(root string) (map[string]declInfo, error) {
	out := map[string]declInfo{}
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root && (strings.HasPrefix(d.Name(), ".") || d.Name() == "testdata") {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		fset := token.NewFileSet()
		f, err := parser.ParseFile(fset, path, src, parser.SkipObjectResolution)
		if err != nil {
			return err
		}
		dir, _ := filepath.Rel(root, filepath.Dir(path))
		record := func(name string, isTest bool, n ast.Node) {
			if name == "_" {
				return
			}
			k := filepath.ToSlash(dir) + " " + name
			x := out[k]
			x.body += tokenStream(src[fset.Position(n.Pos()).Offset:fset.Position(n.End()).Offset])
			x.isTest = x.isTest || isTest
			out[k] = x
		}
		for _, decl := range f.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				name := d.Name.Name
				if d.Recv != nil && len(d.Recv.List) > 0 {
					name = typeName(d.Recv.List[0].Type) + "." + name
				}
				record(name, d.Recv == nil && isTestFunc(name), d)
			case *ast.GenDecl:
				for _, s := range d.Specs {
					switch s := s.(type) {
					case *ast.ValueSpec:
						for _, id := range s.Names {
							record(id.Name, false, s)
						}
					case *ast.TypeSpec:
						record(s.Name.Name, false, s)
					}
				}
			}
		}
		return nil
	})
	return out, err
}

func isTestFunc(name string) bool {
	for _, p := range []string{"Test", "Benchmark", "Fuzz"} {
		if rest, ok := strings.CutPrefix(name, p); ok {
			r, _ := utf8.DecodeRuneInString(rest)
			return rest == "" || !unicode.IsLower(r)
		}
	}
	return false
}

func typeName(e ast.Expr) string {
	switch x := e.(type) {
	case *ast.StarExpr:
		return typeName(x.X)
	case *ast.IndexExpr:
		return typeName(x.X)
	case *ast.IndexListExpr:
		return typeName(x.X)
	case *ast.Ident:
		return x.Name
	}
	return fmt.Sprintf("%T", e)
}

func tokenStream(src []byte) string {
	fset := token.NewFileSet()
	var s scanner.Scanner
	s.Init(fset.AddFile("", -1, len(src)), src, nil, 0)
	var sb strings.Builder
	for {
		_, tok, lit := s.Scan()
		if tok == token.EOF {
			break
		}
		if tok == token.SEMICOLON && lit == "\n" {
			continue
		}
		if lit == "" {
			lit = tok.String()
		}
		sb.WriteString(lit)
		sb.WriteByte(' ')
	}
	return sb.String()
}

func loadIntentional(path string) (map[string]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	out := map[string]string{}
	sc := bufio.NewScanner(f)
	for lineNo := 1; sc.Scan(); lineNo++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		name, reason, _ := strings.Cut(line, " ")
		if strings.TrimSpace(reason) == "" {
			return nil, fmt.Errorf("%s:%d: cần '<tên> <lý do>', gặp %q", path, lineNo, line)
		}
		out[name] = strings.TrimSpace(reason)
	}
	return out, sc.Err()
}
