package parse

import (
	"regexp"
	"strings"
	"testing"
)

func TestBuildGoogleExportURL(t *testing.T) {
	tests := []struct {
		name     string
		rawURL   string
		wantURL  string
		wantKind string
		wantErr  bool
	}{
		{
			name:     "sheet_without_gid",
			rawURL:   "https://docs.google.com/spreadsheets/d/abc123_XY-9/edit",
			wantURL:  "https://docs.google.com/spreadsheets/d/abc123_XY-9/export?format=csv",
			wantKind: GoogleKindSheet,
		},
		{
			name:     "sheet_with_gid",
			rawURL:   "https://docs.google.com/spreadsheets/d/abc123/edit#gid=456789",
			wantURL:  "https://docs.google.com/spreadsheets/d/abc123/export?format=csv&gid=456789",
			wantKind: GoogleKindSheet,
		},
		{
			name:     "doc",
			rawURL:   "https://docs.google.com/document/d/doc_ID-1/edit",
			wantURL:  "https://docs.google.com/document/d/doc_ID-1/export?format=docx",
			wantKind: GoogleKindDoc,
		},
		{
			name:     "slide",
			rawURL:   "https://docs.google.com/presentation/d/slide-99/edit",
			wantURL:  "https://docs.google.com/presentation/d/slide-99/export/pptx",
			wantKind: GoogleKindSlide,
		},
		{
			name:     "drive",
			rawURL:   "https://drive.google.com/file/d/file_77/view",
			wantURL:  "https://drive.google.com/uc?export=download&id=file_77",
			wantKind: GoogleKindDrive,
		},
		{
			name:    "unsupported",
			rawURL:  "https://example.com/file.csv",
			wantErr: true,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			gotURL, gotKind, err := BuildGoogleExportURL(tc.rawURL)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got url=%q kind=%q", gotURL, gotKind)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if gotURL != tc.wantURL || gotKind != tc.wantKind {
				t.Fatalf("got (%q, %q), want (%q, %q)", gotURL, gotKind, tc.wantURL, tc.wantKind)
			}
		})
	}
}

func TestCSVToMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		csv      string
		title    string
		maxRows  int
		maxWords int
		contains []string
		absent   []string
	}{
		{
			name:     "empty_csv_default_title",
			csv:      "   \n\n",
			title:    "",
			contains: []string{"# Sheet\n"},
		},
		{
			name:     "bom_semicolon_empty_col_and_pipe_escape",
			csv:      "\ufeffName;Value;;Note\nA|B;100;;ok\u200B\n",
			title:    "Report",
			contains: []string{"# Report", "| Name | Value | Note |", `| A\|B | 100 | ok |`},
			absent:   []string{"\ufeff", "\u200B"},
		},
		{
			name:     "banner_row_skipped_and_blank_header_named",
			csv:      "Quarterly Summary\nItem,Price,\nWidget,10,USD\n",
			title:    "Sales",
			contains: []string{"| Item | Price | Col3 |", "| Widget | 10 | USD |"},
			absent:   []string{"Quarterly Summary"},
		},
		{
			name:     "tab_delimited_partitioned",
			csv:      "K\tV\na\t1\nb\t2\nc\t3\n",
			title:    "Grid",
			maxRows:  2,
			maxWords: 100,
			contains: []string{"## Grid — 1..2 (1/2)", "## Grid — 3..3 (2/2)"},
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := CSVToMarkdown(tc.csv, tc.title, tc.maxRows, tc.maxWords)
			for _, want := range tc.contains {
				if !strings.Contains(got, want) {
					t.Errorf("output missing %q:\n%s", want, got)
				}
			}
			for _, bad := range tc.absent {
				if strings.Contains(got, bad) {
					t.Errorf("output should not contain %q:\n%s", bad, got)
				}
			}
		})
	}
}

func TestPartitionMarkdownTableNonPositiveLimits(t *testing.T) {
	header := []string{"A", "B"}
	data := [][]string{{"1", "one"}, {"2", "two"}, {"3", "three"}}
	got := PartitionMarkdownTable("T", header, data, 0, 0)
	if strings.Contains(got, "## T —") {
		t.Fatalf("expected single batch when defaults apply, got:\n%s", got)
	}
	if !strings.Contains(got, "| 3 | three |") {
		t.Fatalf("missing last row:\n%s", got)
	}
}

func TestMultimodalBlockAndContextBuffer(t *testing.T) {
	blocks := []MultimodalBlock{
		{ID: "b1", Modality: ModalityText, RawContent: "First sentence. Second sentence. Third sentence."},
		{ID: "b2", Modality: ModalityTable, RawContent: "| A | B |", Narration: "Summary table", ContextPrefix: "Doc > Sec"},
		{ID: "b3", Modality: ModalityText, RawContent: "After one! After two? After three."},
		{ID: "b4", Modality: ModalityImage, RawContent: "img-raw"},
	}
	enriched := AttachContextBuffer(blocks, 0)
	if blocks[1].ContextBefore != "" {
		t.Fatalf("input slice was mutated")
	}
	if enriched[1].ContextBefore != "Second sentence. Third sentence." {
		t.Fatalf("unexpected ContextBefore: %q", enriched[1].ContextBefore)
	}
	if enriched[1].ContextAfter != "After one! After two?" {
		t.Fatalf("unexpected ContextAfter: %q", enriched[1].ContextAfter)
	}
	emb := enriched[1].EmbeddingText()
	wantEmb := "Doc > Sec\nSecond sentence. Third sentence.\nSummary table\nAfter one! After two?"
	if emb != wantEmb {
		t.Fatalf("EmbeddingText mismatch:\ngot:  %q\nwant: %q", emb, wantEmb)
	}
	if enriched[3].ContextBefore != "After two? After three." {
		t.Fatalf("unexpected image ContextBefore: %q", enriched[3].ContextBefore)
	}
	if !strings.Contains(enriched[3].EmbeddingText(), "img-raw") {
		t.Fatalf("expected RawContent fallback in EmbeddingText: %q", enriched[3].EmbeddingText())
	}
}

func TestPDFCleanAndPDFLines(t *testing.T) {
	doc := strings.Join([]string{
		"COMPANY HEADER\n1. First item wraps\nonto next line.\nPage 1",
		"COMPANY HEADER\nSECTION TITLE\n- bullet one\n- bullet two\nPage 2",
		"\n   \n",
		"COMPANY HEADER\nFinal paragraph.\nPage 4",
	}, "\f")
	headings := []*regexp.Regexp{regexp.MustCompile(`^SECTION `)}
	cleaned, dropped := PDFClean(doc, headings)
	if !strings.Contains(cleaned, "1. First item wraps onto next line.") {
		t.Fatalf("expected wrapped line to join:\n%s", cleaned)
	}
	if strings.Contains(cleaned, "Page 1") || strings.Contains(cleaned, "Page 2") || strings.Contains(cleaned, "Page 4") {
		t.Fatalf("expected sequential page numbers dropped:\n%s", cleaned)
	}
	if strings.Count(cleaned, "COMPANY HEADER") != 1 {
		t.Fatalf("expected repeating header kept only once, got:\n%s", cleaned)
	}
	if !strings.Contains(cleaned, "- bullet one\n- bullet two") {
		t.Fatalf("expected bullets not joined:\n%s", cleaned)
	}
	if len(dropped) == 0 {
		t.Fatalf("expected dropped log entries")
	}
	if got := PDFLines(doc, headings); got != cleaned {
		t.Fatalf("PDFLines mismatch with PDFClean")
	}
}
