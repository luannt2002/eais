package rag

import (
	"context"
	"github.com/luannt2002/eais/core/contracts"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseMarkdownDocumentTitleSkipsBlankLinesAfterFrontMatter(t *testing.T) {
	raw := "---\nid: bang-gia\nversion: 1\nstatus: approved\n---\n\nBẢNG GIÁ 2026\nNồi chiên AirMax: 2.490.000 đồng.\n"
	d, err := ParseMarkdownDocument("bang-gia.md", raw, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "BẢNG GIÁ 2026" {
		t.Fatalf("title = %q", d.Title)
	}
}

func TestParseMarkdownDocumentSingleLineKeepsBody(t *testing.T) {
	raw := "---\nid: ghi-chu\nversion: 1\nstatus: approved\n---\n\nKhach hoi tri mun, can tu van chong chi dinh.\n"
	d, err := ParseMarkdownDocument("ghi-chu.md", raw, "t1")
	if err != nil {
		t.Fatal(err)
	}
	if d.Body == "" {
		t.Fatal("single-line document lost its body")
	}
	if rep := IngestDryRun(d); rep.TotalChunks == 0 {
		t.Fatalf("dry run produced no chunks: %+v", rep.BlockReasons)
	}
}

func TestDocumentTitleDeclaredInSource(t *testing.T) {
	dir := t.TempDir()
	viet := func(rel, body string) {
		t.Helper()
		p := filepath.Join(dir, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	viet("tt/tt09.txt", "\ufeffNGÂN HÀNG NHÀ NƯỚC\r\nVIỆT NAM\r\nSố: 09/2020/TT-NHNN\r\nĐiều 1. Thông tư này quy định về an toàn hệ thống thông tin.\r\n")
	viet("hai/a.txt", "A\nnội dung a\n")
	viet("hai/b.txt", "B\nnội dung b\n")
	viet("md/qt.md", "# Quy trình cũ\nBước 1 lập phiếu.\n")
	ctx := context.Background()
	ten := "Thông tư 09/2020/TT-NHNN"

	docs, err := Collect(ctx, []SourceSpec{{Kind: "files", Path: "tt/*.txt", ACL: []string{"ks"}, Title: ten}}, FileKinds(nil), "t", dir)
	if err != nil {
		t.Fatal(err)
	}
	if d := docs[0]; d.Title != ten || !strings.HasPrefix(d.Body, "NGÂN HÀNG NHÀ NƯỚC\n") {
		t.Fatalf("khai tên: tiêu đề %q, thân bắt đầu %q — muốn tiêu đề = tên khai, dòng đầu ở lại thân", d.Title, d.Body[:min(30, len(d.Body))])
	}
	ix := NewMemoryIndex("t", docs)
	ev, err := ix.Retrieve(ctx, contracts.Principal{TenantID: "t", Roles: []string{"ks"}}, "cơ quan ngân hàng nhà nước", 3)
	if err != nil || len(ev) == 0 || ev[0].ID != "tt09#0" || ev[0].Source.Name != ten {
		t.Fatalf("dòng đầu phải là đoạn #0 tìm được, nguồn mang tên khai: %+v %v", ev, err)
	}

	if docs, err := Collect(ctx, []SourceSpec{{Kind: "files", Path: "tt/*.txt", ACL: []string{"ks"}}}, FileKinds(nil), "t", dir); err != nil || docs[0].Title != "NGÂN HÀNG NHÀ NƯỚC" {
		t.Fatalf("không khai tên phải giữ luật dòng đầu: %+v %v", docs, err)
	}

	if docs, err := Collect(ctx, []SourceSpec{{Kind: "files", Path: "md/qt.md", ACL: []string{"ks"}, Title: "Quy trình mua"}}, FileKinds(nil), "t", dir); err != nil ||
		docs[0].Title != "Quy trình mua" || strings.Contains(docs[0].Body, "Quy trình cũ") {
		t.Fatalf(".md khai tên: %+v %v", docs, err)
	}
	for name, spec := range map[string]SourceSpec{
		"một tên cho hai tệp": {Kind: "files", Path: "hai/*.txt", ACL: []string{"ks"}, Title: ten},
		"kind markdown":       {Kind: "markdown", Path: "md", Title: ten},
	} {
		if _, err := Collect(ctx, []SourceSpec{spec}, FileKinds(nil), "t", dir); err == nil {
			t.Errorf("%s: phải lỗi", name)
		}
	}
}

func TestWithBiTemporalFrontmatterStripsBOMAndKeepsSingleFence(t *testing.T) {
	raw := "\ufeff---\nversion: \"2\"\nstatus: approved\neffective_from: 2025-01-01\n---\n\n# Policy\n\nBody text.\n"
	got, err := WithBiTemporalFrontmatter(raw, "2026-01-01", "2026-12-31")
	if err != nil {
		t.Fatalf("WithBiTemporalFrontmatter failed: %v", err)
	}
	if strings.Count(got, "\n---\n") != 1 {
		t.Fatalf("expected single closing frontmatter fence, got:\n%s", got)
	}
	doc, err := ParseMarkdownDocument("policy.md", got, "t1")
	if err != nil {
		t.Fatalf("ParseMarkdownDocument failed: %v", err)
	}
	if doc.Version != 2 || doc.EffectiveFrom != "2026-01-01" || doc.EffectiveTo != "2026-12-31" {
		t.Fatalf("unexpected doc metadata: version=%d from=%q to=%q", doc.Version, doc.EffectiveFrom, doc.EffectiveTo)
	}
	if strings.Contains(doc.Body, "effective_from:") {
		t.Fatalf("old frontmatter leaked into body:\n%s", doc.Body)
	}
}
