package httpapi

import (
	"github.com/luannt2002/eais/internal/runtime"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant"
)

func TestBearerToken(t *testing.T) {
	for _, c := range []struct {
		h    string
		want string
		ok   bool
	}{
		{"Bearer abc", "abc", true}, {"bearer abc", "abc", true}, {"BEARER abc", "abc", true}, {"Bearer   abc  ", "abc", true},
		{"", "", false}, {"Bearer", "", false}, {"Bearer ", "", false}, {"Bearer    ", "", false}, {"Basic abc", "", false},
		{"Token abc", "", false}, {"abc", "", false}, {"Bearer a b", "", false}, {"Bearerabc", "", false},
	} {
		if got, ok := auth.BearerToken(c.h); got != c.want || ok != c.ok {
			t.Errorf("BearerToken(%q) = %q, %v; muốn %q, %v", c.h, got, ok, c.want, c.ok)
		}
	}
}

func TestCheckListenAddr(t *testing.T) {
	for addr, ok := range map[string]bool{
		"127.0.0.1:8080": true, "127.0.0.1:0": true, "[::1]:8080": true, "localhost:8080": true, "127.1.2.3:80": true,
		":8080": false, "0.0.0.0:8080": false, "[::]:8080": false, "192.168.1.5:8080": false, "10.0.0.1:80": false,
		"example.com:80": false, "8080": false, "": false, "127.0.0.1": false,
	} {
		if err := checkListenAddr(addr); (err == nil) != ok {
			t.Errorf("checkListenAddr(%q) = %v, muốn ok=%v", addr, err, ok)
		}
	}
}

func TestLoopbackHost(t *testing.T) {
	for h, ok := range map[string]bool{
		"127.0.0.1:8080": true, "127.0.0.1": true, "localhost": true, "localhost:3000": true, "[::1]:8080": true, "[::1]": true, "::1": true,
		"evil.example": false, "evil.example:8080": false, "127.0.0.1.evil.example": false, "10.0.0.1:80": false, "": false, "0.0.0.0": false,
	} {
		if got := loopbackHost(h); got != ok {
			t.Errorf("loopbackHost(%q) = %v, muốn %v", h, got, ok)
		}
	}
}

func TestFullAccessTheoPolicy(t *testing.T) {
	rt, err := tenant.Load(repoPath("internal/testkit/pack"))
	if err != nil {
		t.Fatal(err)
	}
	p := func(roles ...string) contracts.Principal {
		return contracts.Principal{ID: "u", TenantID: "t", Roles: roles}
	}
	for role, want := range map[string]bool{"director": true, "accountant": false, "project_manager": false, "site_engineer": false, "driver": false, "khong-co-trong-policy": false} {
		if got := fullAccess(rt.Policy, p(role)); got != want {
			t.Errorf("fullAccess(%s) = %v, muốn %v", role, got, want)
		}
	}
	if !fullAccess(rt.Policy, p("driver", "director")) || fullAccess(rt.Policy, p()) {
		t.Error("nhiều vai: có director thì toàn quyền; không vai thì không")
	}
	pol := func(roles map[string]policy.RoleDef) policy.Policy { return policy.New(roles) }
	all := func(scope policy.ScopeKind, caps ...string) policy.RoleDef {
		return policy.RoleDef{Capabilities: caps, Scope: scope}
	}
	for name, c := range map[string]struct {
		pol  policy.Policy
		role string
		want bool
	}{
		"mỗi vai một capability, không ai nắm hết": {pol(map[string]policy.RoleDef{"a": all("all", "x"), "b": all("all", "y")}), "a", false},
		"vai nắm hết, scope all":                   {pol(map[string]policy.RoleDef{"a": all("all", "x", "y"), "b": all("all", "y")}), "a", true},
		"vai nắm hết nhưng scope attribute":        {pol(map[string]policy.RoleDef{"a": all("attribute", "x", "y")}), "a", false},
		"policy rỗng":                              {pol(nil), "a", false},
		"pack khác, tên vai khác":                  {pol(map[string]policy.RoleDef{"owner": all("all", "read", "write")}), "owner", true},
	} {
		if got := fullAccess(c.pol, p(c.role)); got != c.want {
			t.Errorf("%s: fullAccess = %v, muốn %v", name, got, c.want)
		}
	}
}

func TestDataVersion(t *testing.T) {
	mk := func(files map[string]string) string {
		dir := t.TempDir()
		for name, body := range files {
			path := filepath.Join(dir, name)
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
				t.Fatal(err)
			}
		}
		return dir
	}
	base := map[string]string{"a.csv": "1,2", "docs/x.md": "# x"}
	v0, err := runtime.DataVersion(mk(base))
	if err != nil || len(v0) != 64 {
		t.Fatalf("dataVersion = %q, %v", v0, err)
	}
	if v1, _ := runtime.DataVersion(mk(base)); v1 != v0 {
		t.Error("cùng nội dung ở thư mục khác phải cùng phiên bản")
	}
	for name, files := range map[string]map[string]string{
		"đổi một byte":   {"a.csv": "1,3", "docs/x.md": "# x"},
		"thêm tệp":       {"a.csv": "1,2", "docs/x.md": "# x", "b": ""},
		"đổi tên tệp":    {"a2.csv": "1,2", "docs/x.md": "# x"},
		"chuyển thư mục": {"a.csv": "1,2", "docs2/x.md": "# x"},
		"bớt tệp":        {"a.csv": "1,2"},
	} {
		if v, err := runtime.DataVersion(mk(files)); err != nil || v == v0 {
			t.Errorf("%s: phiên bản %q phải khác %q (lỗi %v)", name, v, v0, err)
		}
	}
	for name, dir := range map[string]string{"rỗng": t.TempDir(), "không có": filepath.Join(t.TempDir(), "khong-co")} {
		if _, err := runtime.DataVersion(dir); err == nil || contracts.FaultOf(err) != contracts.Infra("data_dir") {
			t.Errorf("thư mục %s: muốn lỗi nhãn infra:data_dir, được %v", name, err)
		}
	}
}

func TestLoadIDOf(t *testing.T) {
	id := runtime.LoadIDOf("d", "p", "c")
	if !regexp.MustCompile(`^load-[0-9a-f]{16}$`).MatchString(id) || id != runtime.LoadIDOf("d", "p", "c") {
		t.Fatalf("mã lần nạp %q sai dạng hoặc không tất định", id)
	}
	for name, other := range map[string]string{"dữ liệu": runtime.LoadIDOf("d2", "p", "c"), "pack": runtime.LoadIDOf("d", "p2", "c"), "mã": runtime.LoadIDOf("d", "p", "c2"),
		"ranh giới": runtime.LoadIDOf("dp", "", "c")} {
		if other == id {
			t.Errorf("đổi %s mà mã lần nạp không đổi", name)
		}
	}
}

func TestTenantSlug(t *testing.T) {
	for id, ok := range map[string]bool{"abc-infra": true, "e2e-a-123": true, "a": true, "a_b": true, "": false, "../x": false, "a/b": false, "A": false,
		"-a": false, "a b": false, "a\x00": false, strings.Repeat("a", 64): false} {
		if runtime.ValidTenantID(id) != ok {
			t.Errorf("runtime.ValidTenantID(%q) = %v, muốn %v", id, !ok, ok)
		}
	}
}

func TestWithoutDuongGoiModelThat(t *testing.T) {
	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("không đọc được mã của internal/httpapi: %v", err)
	}
	rtFiles, err := filepath.Glob(filepath.Join("..", "runtime", "*.go"))
	if err != nil {
		t.Fatalf("không đọc được mã của internal/runtime: %v", err)
	}
	files = append(files, rtFiles...)
	allowed := map[string]bool{
		"Extractive": true, "Gateway": true, "Request": true,
		"NewRewriter": true, "NewAnswerer": true, "NewEmbedder": true, "NewReranker": true, "NewVision": true, "NewAudio": true, "ServiceFromEnv": true,
		"ProviderBackend": true, "FailoverGateway": true, "HedgedGateway": true, "TieredGateway": true,
		"NewProviderCircuitBreaker": true, "NewAdaptiveLatencyRouter": true, "SetEgressTransportWrapper": true,
	}

	rolesOf := map[string]map[string]bool{
		"NewRewriter": {`"REWRITE"`: true},
		"NewAnswerer": {`"ANSWER"`: true, `"ANSWER_FALLBACK"`: true, `"ANSWER_FAST"`: true},
		"NewEmbedder": {`"EMBED"`: true},
		"NewReranker": {`"RERANK"`: true},
		"NewVision":   {`"VISION"`: true},
		"NewAudio":    {`"AUDIO"`: true},
	}
	forbiddenText := []string{"EAIS_MODEL", "_API_KEY", "/v1/messages", "/chat/completions"}
	sawExtractive := false
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		tree, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		pkg := ""
		for _, im := range tree.Imports {
			if strings.HasSuffix(strings.Trim(im.Path.Value, `"`), "/intelligence/models") {
				pkg = "models"
				if im.Name != nil {
					pkg = im.Name.Name
				}
				if pkg == "." || pkg == "_" {
					t.Errorf("%s: import gói models bằng %q — cổng không soát được", fset.Position(im.Pos()), pkg)
				}
			}
		}

		roleCall := map[*ast.SelectorExpr]bool{}
		ast.Inspect(tree, func(n ast.Node) bool {
			outer, ok := n.(*ast.CallExpr)
			if !ok || len(outer.Args) != 1 {
				return true
			}
			ctor, ok := outer.Fun.(*ast.SelectorExpr)
			inner, ok2 := outer.Args[0].(*ast.CallExpr)
			if !ok || !ok2 || len(inner.Args) != 1 || len(rolesOf[ctor.Sel.Name]) == 0 {
				return true
			}
			if id, ok := ctor.X.(*ast.Ident); !ok || id.Name != pkg {
				return true
			}
			sel, ok := inner.Fun.(*ast.SelectorExpr)
			lit, ok2 := inner.Args[0].(*ast.BasicLit)
			if !ok || !ok2 {
				return true
			}
			if id, ok := sel.X.(*ast.Ident); ok && id.Name == pkg && sel.Sel.Name == "ServiceFromEnv" && rolesOf[ctor.Sel.Name][lit.Value] {
				roleCall[sel], roleCall[ctor] = true, true
			}
			return true
		})
		ast.Inspect(tree, func(n ast.Node) bool {
			switch x := n.(type) {
			case *ast.SelectorExpr:
				if id, ok := x.X.(*ast.Ident); ok && id.Name == pkg && (x.Sel.Name == "ServiceFromEnv" || len(rolesOf[x.Sel.Name]) > 0) && !roleCall[x] {
					t.Errorf("%s: models.%s chỉ được dùng đúng dạng New<Vai>(ServiceFromEnv(\"<VAI>\")) của roleOf", fset.Position(x.Pos()), x.Sel.Name)
				}
				if id, ok := x.X.(*ast.Ident); ok && id.Name == pkg {
					if !allowed[x.Sel.Name] {
						t.Errorf("%s: models.%s — đường tới model ngoài Extractive", fset.Position(x.Pos()), x.Sel.Name)
					}
					sawExtractive = sawExtractive || x.Sel.Name == "Extractive"
				}
			case *ast.BasicLit:
				if x.Kind != token.STRING {
					return true
				}
				s, _ := strconv.Unquote(x.Value)
				for _, bad := range forbiddenText {
					if strings.Contains(strings.ToUpper(s), strings.ToUpper(bad)) {
						t.Errorf("%s: chuỗi nhắc tới model / nhà cung cấp trả tiền: %q", fset.Position(x.Pos()), bad)
					}
				}
			}
			return true
		})
	}
	if !sawExtractive {
		t.Error("cổng vô nghĩa: không thấy models.Extractive trong mã — kiểm lại cách quét")
	}
}

func TestWithoutDuongGoiModelThatQueryChat(t *testing.T) {
	var files []string
	err := filepath.WalkDir(repoPath("internal/chatbridge"), func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.HasSuffix(p, ".go") {
			files = append(files, p)
		}
		return err
	})
	if err != nil || len(files) == 0 {
		t.Fatalf("không đọc được mã của cmd/chatbridge: %v", err)
	}
	envField := map[string]bool{"Key": true, "LLMURL": true, "LLMModel": true, "LLMKey": true, "EAISURL": true, "EAISToken": true}
	fromEnv := func(e ast.Expr) bool {
		c, ok := e.(*ast.CallExpr)
		if ok && len(c.Args) > 0 {
			if f, ok := c.Fun.(*ast.Ident); ok && f.Name == "endpoint" {
				c, ok = c.Args[0].(*ast.CallExpr)
			}
		}
		if !ok || len(c.Args) != 2 {
			return false
		}
		f, _ := c.Fun.(*ast.Ident)
		k, _ := c.Args[0].(*ast.BasicLit)
		d, _ := c.Args[1].(*ast.BasicLit)
		return f != nil && f.Name == "get" && k != nil && k.Kind == token.STRING && d != nil && d.Value == `""`
	}
	sel := func(e ast.Expr, names ...string) bool {
		s, ok := e.(*ast.SelectorExpr)
		return ok && slices.Contains(names, s.Sel.Name)
	}
	isHeader := func(e ast.Expr) bool {
		if c, ok := e.(*ast.CallExpr); ok {
			e = c.Fun
		}
		return sel(e, "Header")
	}
	chatTextCam := []string{`"model"`, "EAIS_MODEL", "/v1/messages", "api-key"}
	written, models, auths := map[string]bool{}, 0, 0
	for _, f := range files {
		if strings.HasSuffix(f, "_test.go") {
			continue
		}
		fset := token.NewFileSet()
		tree, err := parser.ParseFile(fset, f, nil, parser.SkipObjectResolution)
		if err != nil {
			t.Fatal(err)
		}
		for _, decl := range tree.Decls {
			fn := ""
			if d, ok := decl.(*ast.FuncDecl); ok {
				fn = d.Name.Name
			}
			write := func(field string, at ast.Node, val ast.Expr) {
				written[field] = true
				if fn != "loadConfig" || !fromEnv(val) {
					t.Errorf("%s: %s chỉ được ghi trong loadConfig, từ get(\"<TÊN>\", \"\") — model / điểm cuối / khoá chỉ từ env", fset.Position(at.Pos()), field)
				}
			}
			tags := map[*ast.BasicLit]bool{}
			ast.Inspect(decl, func(n ast.Node) bool {
				switch x := n.(type) {
				case *ast.Field:
					tags[x.Tag] = x.Tag != nil
				case *ast.BasicLit:
					s, _ := strconv.Unquote(x.Value)
					if x.Kind != token.STRING || tags[x] {
						return true
					}
					host, _, _ := strings.Cut(strings.TrimPrefix(s, "//"), "/")
					if strings.Contains(s, "://") || (strings.HasPrefix(s, "//") && strings.Contains(host, ".")) {
						t.Errorf("%s: chuỗi dạng URL — URL chỉ được đến từ env: %q", fset.Position(x.Pos()), s)
					}
					if strings.EqualFold(s, "model") {
						t.Errorf("%s: chuỗi \"model\" — model chỉ đi qua chatRequest.Model (env)", fset.Position(x.Pos()))
					}
					for _, bad := range chatTextCam {
						if strings.Contains(strings.ToUpper(s), strings.ToUpper(bad)) {
							t.Errorf("%s: chuỗi chứa chữ cấm %q: %q", fset.Position(x.Pos()), bad, s)
						}
					}
				case *ast.KeyValueExpr:
					if k, ok := x.Key.(*ast.Ident); ok && envField[k.Name] {
						write(k.Name, x, x.Value)
					}
				case *ast.AssignStmt:
					for i, l := range x.Lhs {
						if s, ok := l.(*ast.SelectorExpr); ok && envField[s.Sel.Name] && i < len(x.Rhs) {
							write(s.Sel.Name, x, x.Rhs[i])
						}
					}
				case *ast.CompositeLit:
					if sel(x.Type, "URL") {
						for _, el := range x.Elts {
							if kv, _ := el.(*ast.KeyValueExpr); kv != nil {
								if k, _ := kv.Key.(*ast.Ident); k != nil && (k.Name == "Scheme" || k.Name == "Host") {
									t.Errorf("%s: url.URL dựng với %s — URL chỉ được đến từ env", fset.Position(x.Pos()), k.Name)
								}
							}
						}
					}
					if id, ok := x.Type.(*ast.Ident); ok && id.Name == "chatRequest" {
						models++
						fromCfg := false
						for _, el := range x.Elts {
							if kv, _ := el.(*ast.KeyValueExpr); kv != nil {
								k, _ := kv.Key.(*ast.Ident)
								fromCfg = fromCfg || (k != nil && k.Name == "Model" && sel(kv.Value, "LLMModel"))
							}
						}
						if !fromCfg {
							t.Errorf("%s: chatRequest phải lấy Model từ .LLMModel (env)", fset.Position(x.Pos()))
						}
					}
				case *ast.CallExpr:
					if sel(x.Fun, "SetBasicAuth") {
						t.Errorf("%s: SetBasicAuth — khoá chỉ đi qua Authorization: Bearer + env", fset.Position(x.Pos()))
					}
					if f, ok := x.Fun.(*ast.SelectorExpr); ok && len(x.Args) == 2 && (f.Sel.Name == "Set" || f.Sel.Name == "Add") && isHeader(f.X) {
						k, _ := x.Args[0].(*ast.BasicLit)
						v, _ := x.Args[1].(*ast.BasicLit)
						b, _ := x.Args[1].(*ast.BinaryExpr)
						var p *ast.BasicLit
						if b != nil {
							p, _ = b.X.(*ast.BasicLit)
						}
						switch {
						case k != nil && k.Value == `"Content-Type"` && v != nil && v.Value == `"application/json"`:
						case k != nil && k.Value == `"Authorization"` && p != nil && b.Op == token.ADD && p.Value == `"Bearer "` && sel(b.Y, "LLMKey", "EAISToken"):
							auths++
						default:
							t.Errorf("%s: tiêu đề HTTP chỉ được là Content-Type: application/json hoặc Authorization: \"Bearer \" + .LLMKey / .EAISToken (env)", fset.Position(x.Pos()))
						}
					}
				}
				return true
			})
		}
	}
	if len(written) != len(envField) || models == 0 || auths < 2 {
		t.Errorf("cổng vô nghĩa: ghi %v / %d trường cấu hình, %d chatRequest, %d Authorization — kiểm lại cách quét", written, len(envField), models, auths)
	}
}

func TestListenLoopback(t *testing.T) {
	ln, err := listenLoopback("127.0.0.1:0")
	if err != nil {
		t.Fatalf("loopback bị từ chối: %v", err)
	}
	ln.Close()
	if ln, err := listenLoopback("0.0.0.0:0"); err == nil || !strings.Contains(err.Error(), "không phải loopback") {
		if ln != nil {
			ln.Close()
		}
		t.Fatalf("0.0.0.0:0 phải bị từ chối, được %v", err)
	}
}
