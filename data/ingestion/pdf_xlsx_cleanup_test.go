package ingestion

import (
	"archive/zip"
	"bytes"
	"fmt"
	"github.com/xuri/excelize/v2"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseXLSXHorizontalAndVerticalMergesWithEmptyColumnPruning(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := "Report"
	f.SetSheetName("Sheet1", sheet)

	f.SetCellValue(sheet, "A1", "Category")
	f.SetCellValue(sheet, "B1", "Q1 Revenue")
	f.SetCellValue(sheet, "D1", "Notes")
	if err := f.MergeCell(sheet, "B1", "C1"); err != nil {
		t.Fatal(err)
	}
	f.SetCellValue(sheet, "A2", "Retail")
	f.SetCellValue(sheet, "B2", "100")
	f.SetCellValue(sheet, "C2", "120")
	f.SetCellValue(sheet, "F2", "")
	f.SetCellValue(sheet, "A3", "")
	f.SetCellValue(sheet, "B3", "150")
	f.SetCellValue(sheet, "C3", "180")
	if err := f.MergeCell(sheet, "A2", "A3"); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "merged.xlsx")
	if err := f.SaveAs(out); err != nil {
		t.Fatal(err)
	}
	md, err := ParseXLSXFile(out, nil)
	if err != nil {
		t.Fatalf("ParseXLSXFile failed: %v", err)
	}
	if !strings.Contains(md, "| Category | Q1 Revenue | Q1 Revenue | Notes |") {
		t.Fatalf("expected horizontal merge propagation and empty column pruning, got:\n%s", md)
	}
	if strings.Count(md, "| Retail |") < 2 {
		t.Fatalf("expected vertical merge propagation on both rows, got:\n%s", md)
	}
}

func TestParseXLSXSkipsHiddenSheets(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	f.SetSheetName("Sheet1", "Public")
	f.SetCellValue("Public", "A1", "Item")
	f.SetCellValue("Public", "B1", "Price")
	f.SetCellValue("Public", "A2", "Clean")
	f.SetCellValue("Public", "B2", "500000")

	if _, err := f.NewSheet("HiddenDraft"); err != nil {
		t.Fatal(err)
	}
	f.SetCellValue("HiddenDraft", "A1", "SecretCost")
	f.SetCellValue("HiddenDraft", "B1", "999999")
	if err := f.SetSheetVisible("HiddenDraft", false); err != nil {
		t.Fatal(err)
	}

	out := filepath.Join(t.TempDir(), "hidden.xlsx")
	if err := f.SaveAs(out); err != nil {
		t.Fatal(err)
	}
	md, err := ParseXLSXFile(out, nil)
	if err != nil {
		t.Fatalf("ParseXLSXFile failed: %v", err)
	}
	if strings.Contains(md, "SecretCost") || strings.Contains(md, "999999") {
		t.Fatalf("hidden Excel sheet must be excluded from ingestion:\n%s", md)
	}
	if !strings.Contains(md, "| Clean | 500000 |") {
		t.Fatalf("visible sheet content must be preserved:\n%s", md)
	}
}

func TestStripRepeatingPDFNoise(t *testing.T) {
	t.Run("StripsRepeatingHeaderFooterWatermarkAndBlankPages", func(t *testing.T) {
		var pages []string
		for i := 1; i <= 10; i++ {
			body := fmt.Sprintf("Section %d content with unique metric %d000 VND.", i, i)
			if i >= 8 {
				body = ""
			}
			page := fmt.Sprintf("ACME CORP CONFIDENTIAL\nInternal Policy v2\n%s\nTrang %d/10\nCopyright 2026 ACME", body, i)
			pages = append(pages, page)
		}
		cleaned := StripRepeatingPDFNoise(strings.Join(pages, "\f"))
		if strings.Contains(cleaned, "ACME CORP CONFIDENTIAL") {
			t.Fatalf("repeating header must be stripped:\n%s", cleaned)
		}
		if strings.Contains(cleaned, "Copyright 2026 ACME") {
			t.Fatalf("repeating footer must be stripped:\n%s", cleaned)
		}
		if strings.Contains(cleaned, "Trang ") {
			t.Fatalf("page numbers must be stripped:\n%s", cleaned)
		}
		for i := 1; i <= 7; i++ {
			want := fmt.Sprintf("Section %d content with unique metric %d000 VND.", i, i)
			if !strings.Contains(cleaned, want) {
				t.Fatalf("body content %q must be preserved", want)
			}
		}
		if gotPages := len(strings.Split(cleaned, "\f")); gotPages != 7 {
			t.Fatalf("expected 7 non-empty pages after dropping 3 watermark-only pages, got %d", gotPages)
		}
	})

	t.Run("PreservesShortTwoPagePDFUntouched", func(t *testing.T) {
		raw := "Header\nBody 1\fHeader\nBody 2"
		if got := StripRepeatingPDFNoise(raw); got != raw {
			t.Fatalf("2-page PDF must stay untouched, got %q", got)
		}
	})
}

func TestParseDOCXMergedCellsTitleAndEmptyPrune(t *testing.T) {
	xmlDoc := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Title"/></w:pPr><w:r><w:t>Annual Pricing</w:t></w:r></w:p>
    <w:p><w:pPr><w:pStyle w:val="Subtitle"/></w:pPr><w:r><w:t>Effective 2026</w:t></w:r></w:p>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Group</w:t></w:r></w:p></w:tc>
        <w:tc><w:tcPr><w:gridSpan w:val="2"/></w:tcPr><w:p><w:r><w:t>Pricing</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:tcPr><w:vMerge w:val="restart"/></w:tcPr><w:p><w:r><w:t>Tier A</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>100</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>200</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:tcPr><w:vMerge/></w:tcPr><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>300</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>400</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t></w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`
	md, err := ParseDOCX(buildTestDOCX(t, xmlDoc))
	if err != nil {
		t.Fatalf("ParseDOCX failed: %v", err)
	}
	if !strings.Contains(md, "# Annual Pricing") || !strings.Contains(md, "## Effective 2026") {
		t.Fatalf("expected Title/Subtitle converted to H1/H2:\n%s", md)
	}
	if !strings.Contains(md, "| Group | Pricing | Pricing |") {
		t.Fatalf("expected gridSpan horizontal merge and empty col pruned:\n%s", md)
	}
	if strings.Count(md, "| Tier A |") < 2 {
		t.Fatalf("expected vMerge vertical propagation across both rows:\n%s", md)
	}
}

func TestParsePPTXSlidesAndTables(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	slide1 := `<p:sld xmlns:p="http://schemas.openxmlformats.org/presentationml/2006/main" xmlns:a="http://schemas.openxmlformats.org/drawingml/2006/main"><p:cSld><p:spTree><p:sp><p:txBody><a:p><a:r><a:t>Product Pitch 2026</a:t></a:r></a:p></p:txBody></p:sp><p:graphicFrame><a:graphic><a:graphicData><a:tbl><a:tr><a:tc><a:txBody><a:p><a:r><a:t>Tier</a:t></a:r></a:p></a:txBody></a:tc><a:tc><a:txBody><a:p><a:r><a:t>Price</a:t></a:r></a:p></a:txBody></a:tc></a:tr><a:tr><a:tc><a:txBody><a:p><a:r><a:t>Enterprise</a:t></a:r></a:p></a:txBody></a:tc><a:tc><a:txBody><a:p><a:r><a:t>5000000</a:t></a:r></a:p></a:txBody></a:tc></a:tr></a:tbl></a:graphicData></a:graphic></p:graphicFrame></p:spTree></p:cSld></p:sld>`
	w, _ := zw.Create("ppt/slides/slide1.xml")
	_, _ = w.Write([]byte(slide1))
	_ = zw.Close()

	md, err := ParsePPTX(buf.Bytes())
	if err != nil {
		t.Fatalf("ParsePPTX failed: %v", err)
	}
	if !strings.Contains(md, "## Slide 1") || !strings.Contains(md, "Product Pitch 2026") || !strings.Contains(md, "| Enterprise | 5000000 |") {
		t.Fatalf("unexpected PPTX markdown:\n%s", md)
	}
	if _, err := ParsePPTX(nil); err == nil {
		t.Fatalf("empty PPTX must fail")
	}
}

func TestFileJobStorePersistenceAcrossRestarts(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state", "jobs.json")
	store1, err := NewFileJobStore(path)
	if err != nil {
		t.Fatalf("NewFileJobStore failed: %v", err)
	}
	reg1, err := NewPersistentJobRegistry(10, store1)
	if err != nil {
		t.Fatalf("NewPersistentJobRegistry failed: %v", err)
	}
	job, err := reg1.Create("tenant-a", "pricing.xlsx")
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if _, ok := reg1.MarkRunning("tenant-a", job.ID); !ok {
		t.Fatalf("MarkRunning failed")
	}
	if _, ok := reg1.MarkCompleted("tenant-a", job.ID, "doc-1", 42); !ok {
		t.Fatalf("MarkCompleted failed")
	}

	store2, err := NewFileJobStore(path)
	if err != nil {
		t.Fatalf("reopen NewFileJobStore failed: %v", err)
	}
	reg2, err := NewPersistentJobRegistry(10, store2)
	if err != nil {
		t.Fatalf("reopen NewPersistentJobRegistry failed: %v", err)
	}
	got, ok := reg2.Get("tenant-a", job.ID)
	if !ok {
		t.Fatalf("job %s not recovered after restart", job.ID)
	}
	if got.Status != JobCompleted || got.DocumentID != "doc-1" || got.TotalChunks != 42 {
		t.Fatalf("recovered job mismatch: %+v", got)
	}
	if _, ok := reg2.Get("tenant-b", job.ID); ok {
		t.Fatalf("cross-tenant job access must be denied")
	}
}

func FuzzParseStructuredFormatsNoPanic(f *testing.F) {
	f.Add(uint8(0), []byte("not-a-zip"))
	f.Add(uint8(1), []byte{0x50, 0x4b, 0x03, 0x04, 0x00})
	f.Add(uint8(2), []byte("corrupt-xlsx-bytes"))
	f.Add(uint8(3), []byte("%PDF-1.4\n%%EOF"))
	f.Add(uint8(3), []byte("plain text pretending to be pdf"))

	exts := []string{".docx", ".pptx", ".xlsx", ".pdf"}
	f.Fuzz(func(t *testing.T, kind uint8, raw []byte) {
		if len(raw) > 32768 {
			return
		}
		ext := exts[int(kind)%len(exts)]
		p := filepath.Join(t.TempDir(), "input"+ext)
		if err := os.WriteFile(p, raw, 0o600); err != nil {
			t.Fatal(err)
		}
		switch ext {
		case ".docx":
			_, _ = ParseDOCXFile(p)
		case ".pptx":
			_, _ = ParsePPTXFile(p)
		case ".xlsx":
			_, _ = ParseXLSXFile(p, nil)
		case ".pdf":
			var r PdfToText
			_, _ = r.PDFText(p)
		}
	})
}

func TestPickXLSXHeaderRowSkipsMergedTitleBanner(t *testing.T) {
	rows := [][]string{
		{"PRICE LIST 2026", "PRICE LIST 2026", "PRICE LIST 2026"},
		{"Code", "Name", "Price"},
		{"P01", "Widget", "100000"},
	}
	if idx := pickXLSXHeaderRow(rows); idx != 1 {
		t.Fatalf("expected header row 1, got %d", idx)
	}
	md := renderXLSXSheet("Catalog", rows)
	if strings.Contains(md, "PRICE LIST 2026") || !strings.Contains(md, "| Code | Name | Price |") {
		t.Fatalf("expected merged title skipped and real header rendered, got:\n%s", md)
	}
}

func TestLimitedBufferCapsPDFStderrAt64KB(t *testing.T) {
	lb := &limitedBuffer{limit: maxPDFStderrBytes}
	chunk := bytes.Repeat([]byte("x"), 20*1024)
	for i := 0; i < 6; i++ {
		n, err := lb.Write(chunk)
		if err != nil || n != len(chunk) {
			t.Fatalf("Write(%d) = (%d, %v), want (%d, nil)", i, n, err, len(chunk))
		}
	}
	if got := len(lb.String()); got != maxPDFStderrBytes {
		t.Fatalf("buffered stderr len = %d, want %d", got, maxPDFStderrBytes)
	}
}
