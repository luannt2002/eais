package rag

import "testing"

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
