package rag

import (
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestBreadcrumbTitle_DeduplicatesDocTitleAndJoinsPath(t *testing.T) {
	cases := []struct {
		title string
		path  string
		want  string
	}{
		{"Quy chế chi tiêu 2026", "Chương 3 › Mục 3.2", "Quy chế chi tiêu 2026 › Chương 3 › Mục 3.2"},
		{"Quy chế chi tiêu 2026", "Quy chế chi tiêu 2026", "Quy chế chi tiêu 2026"},
		{"Quy chế chi tiêu 2026", "Quy chế chi tiêu 2026 › Chương 1", "Quy chế chi tiêu 2026 › Chương 1"},
		{"Quy chế chi tiêu 2026", "", "Quy chế chi tiêu 2026"},
		{"", "Chương 1", "Chương 1"},
	}
	for _, tc := range cases {
		if got := BreadcrumbTitle(tc.title, tc.path); got != tc.want {
			t.Errorf("BreadcrumbTitle(%q, %q) = %q, want %q", tc.title, tc.path, got, tc.want)
		}
	}
}

func TestBuildDocCard_ExtractsBriefFlagAndOutlineTree(t *testing.T) {
	doc := Document{
		ID:    "POL-2026",
		Title: "Quy chế chi tiêu 2026",
		Body: strings.Join([]string{
			"# Chương 1: Phạm vi",
			"Áp dụng cho toàn công ty.",
			"## Mục 1.1: Hạn mức duyệt",
			"Trên 50 triệu cần Giám đốc duyệt.",
			"## Phân đoạn — 1..10 (1/2)",
			"Dòng nội dung.",
		}, "\n"),
	}
	card := BuildDocCard(doc)
	if card.DocumentID != "POL-2026" || !card.Brief || card.WordCount == 0 {
		t.Fatalf("unexpected card header: %+v", card)
	}
	if len(card.Outline) != 2 {
		t.Fatalf("expected 2 non-synthetic headings, got %d: %+v", len(card.Outline), card.Outline)
	}
	if card.Outline[0].Level != 1 || card.Outline[0].Line != 1 || card.Outline[1].Level != 2 || card.Outline[1].Line != 3 {
		t.Fatalf("unexpected outline entries: %+v", card.Outline)
	}
	prompt := FormatDocCardPrompt(card)
	if !strings.Contains(prompt, "[POL-2026] Quy chế chi tiêu 2026") || !strings.Contains(prompt, "L3: Mục 1.1: Hạn mức duyệt") {
		t.Fatalf("unexpected formatted prompt:\n%s", prompt)
	}
}

func TestInspectDocument_IncludesDocCardAndChunkBreadcrumb(t *testing.T) {
	doc := Document{
		ID:    "DOC-1",
		Title: "Chính sách hoàn tiền",
		Body:  "# Điều kiện\nHoàn tiền trong 7 ngày làm việc nếu chưa sử dụng dịch vụ.",
	}
	rep := InspectDocument(doc, 20)
	if rep.DocCard.DocumentID != "DOC-1" || !rep.DocCard.Brief || len(rep.DocCard.Outline) != 1 {
		t.Fatalf("expected populated DocCard in inspect report, got %+v", rep.DocCard)
	}
	if len(rep.Chunks) == 0 || rep.Chunks[0].Breadcrumb != "Chính sách hoàn tiền › Điều kiện" {
		t.Fatalf("expected chunk breadcrumb, got %+v", rep.Chunks)
	}
}

func TestParseMarkdownDocument_TableFirstLineDoesNotBecomeTitle(t *testing.T) {
	raw := "| Cột trái | Cột phải |\n|---|---|\n| Nội dung 1 | Nội dung 2 |\n\n## Điều 1. Phạm vi\nQuy định chung."
	doc, err := ParseMarkdownDocument("thongtu-09-2020.md", raw, "default")
	if err != nil {
		t.Fatalf("ParseMarkdownDocument: %v", err)
	}
	if doc.Title != "thongtu-09-2020" {
		t.Fatalf("expected table row not to become Title, got %q", doc.Title)
	}
	if !strings.HasPrefix(doc.Body, "| Cột trái | Cột phải |") {
		t.Fatalf("expected full table preserved in Body, got %q", doc.Body)
	}
}

func TestMemoryIndex_StrictWorkspaceScopeIsolationEvenForAdmin(t *testing.T) {
	docs := []Document{
		{ID: "spa-doc", Tenant: "corp", Title: "Bảng giá Spa", Body: "Triệt lông nách giá 199000.", ACL: []string{"admin"}, Scope: []string{"ws:ws-spa"}},
		{ID: "tire-doc", Tenant: "corp", Title: "Bảng giá Lốp", Body: "Lốp xe 155/80R13 giá 684000.", ACL: []string{"admin"}, Scope: []string{"ws:ws-tire"}},
	}
	ix := NewMemoryIndex("corp", docs)
	prSpa := contracts.Principal{ID: "u-admin", TenantID: "corp", WorkspaceID: "ws-spa", Roles: []string{"admin"}}
	prTire := contracts.Principal{ID: "u-admin", TenantID: "corp", WorkspaceID: "ws-tire", Roles: []string{"admin"}}
	if !ix.visible(ix.docs[0], prSpa) || ix.visible(ix.docs[1], prSpa) {
		t.Fatalf("ws-spa admin must see only spa-doc, not tire-doc")
	}
	if !ix.visible(ix.docs[1], prTire) || ix.visible(ix.docs[0], prTire) {
		t.Fatalf("ws-tire admin must see only tire-doc, not spa-doc")
	}
}
