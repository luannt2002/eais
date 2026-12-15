package meta

import (
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func TestMetaHasNoInternalEngineImports(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if !strings.HasSuffix(e.Name(), ".go") || strings.HasSuffix(e.Name(), "_test.go") {
			continue
		}
		f, err := parser.ParseFile(token.NewFileSet(), e.Name(), nil, parser.ImportsOnly)
		if err != nil {
			t.Fatal(err)
		}
		n++
		for _, im := range f.Imports {
			if p, _ := strconv.Unquote(im.Path.Value); strings.HasPrefix(p, "github.com/luannt2002/eais/") {
				t.Errorf("%s import %s: phần meta của pack không được phụ thuộc gói nội bộ", e.Name(), p)
			}
		}
	}
	if n == 0 {
		t.Fatal("không thấy tệp .go nào: cổng rỗng không phải xanh")
	}
}

func TestMetaKnowledgeKBounds(t *testing.T) {
	for _, tc := range []struct {
		dong string
		want int
		loi  bool
	}{{"", 0, false}, {"knowledge_k: 6\n", 6, false}, {"knowledge_k: 13\n", 13, true}, {"knowledge_k: -1\n", -1, true}} {
		dir := t.TempDir()
		y := "id: p\ntenant: t\nversion: \"1\"\nlanguage: vi\ntimezone: Asia/Ho_Chi_Minh\n" + tc.dong
		if err := os.WriteFile(filepath.Join(dir, "pack.yaml"), []byte(y), 0o600); err != nil {
			t.Fatal(err)
		}
		m, _, problems, err := Read(dir)
		if err != nil {
			t.Fatal(err)
		}
		coLoi := strings.Contains(strings.Join(problems, ";"), "knowledge_k")
		if m.KnowledgeK != tc.want || coLoi != tc.loi {
			t.Errorf("%q: KnowledgeK=%d lỗi=%v (%v), muốn %d lỗi=%v", tc.dong, m.KnowledgeK, coLoi, problems, tc.want, tc.loi)
		}
	}
}

func TestTier0211Flags(t *testing.T) {
	for _, tc := range []struct {
		dong, loi string
	}{
		{"whole_tables: true\ntable_slots: 4\nadjacent_chunks: 1\nreference_prefixes: [VN-]\n", ""},
		{"table_slots: 2\n", "table_slots cần whole_tables"},
		{"whole_tables: true\ntable_slots: 9\n", "table_slots 9 ngoài"},
		{"adjacent_chunks: 4\n", "adjacent_chunks 4 ngoài"},
	} {
		dir := t.TempDir()
		y := "id: p\ntenant: t\nversion: \"1\"\nlanguage: vi\ntimezone: Asia/Ho_Chi_Minh\n" + tc.dong
		if err := os.WriteFile(filepath.Join(dir, "pack.yaml"), []byte(y), 0o600); err != nil {
			t.Fatal(err)
		}
		m, _, problems, err := Read(dir)
		if err != nil {
			t.Fatal(err)
		}
		got := strings.Join(problems, ";")
		if (tc.loi == "") != (got == "") || !strings.Contains(got, tc.loi) {
			t.Errorf("%q: problems=%q, muốn chứa %q", tc.dong, got, tc.loi)
		}
		if tc.loi == "" && (m.TableSlots != 4 || m.AdjacentChunks != 1 || len(m.ReferencePrefixes) != 1) {
			t.Errorf("đọc sai cờ: %+v", m)
		}
	}
}

func TestUnsupportedS9KeysRejected(t *testing.T) {
	for _, dong := range []string{"own_markers: [của em]\n", "derived_percent: true\n"} {
		dir := t.TempDir()
		y := "id: p\ntenant: t\nversion: \"1\"\nlanguage: vi\ntimezone: Asia/Ho_Chi_Minh\n" + dong
		if err := os.WriteFile(filepath.Join(dir, "pack.yaml"), []byte(y), 0o600); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err := Read(dir); err == nil {
			t.Errorf("%q: phải lỗi khi nạp", dong)
		}
	}
}

func TestNumberKindsDefaultOff(t *testing.T) {
	m, problems, err := docPackNguong(t, "")
	if err != nil || len(problems) > 0 || m.NumberKinds {
		t.Fatalf("không khai: muốn tắt, được %v %v %v", m.NumberKinds, problems, err)
	}
	m, problems, err = docPackNguong(t, "number_kinds: true\n")
	if err != nil || len(problems) > 0 || !m.NumberKinds {
		t.Fatalf("khai true: muốn bật, được %v %v %v", m.NumberKinds, problems, err)
	}
}
