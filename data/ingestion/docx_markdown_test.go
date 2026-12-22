package ingestion

import (
	"archive/zip"
	"bytes"
	"os"
	"strings"
	"testing"
)

func buildTestDOCX(t *testing.T, documentXML string) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte(documentXML)); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestParseDOCXExtractsHeadingsParagraphsAndTables(t *testing.T) {
	xml := `<?xml version="1.0" encoding="UTF-8"?>
<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main">
  <w:body>
    <w:p><w:pPr><w:pStyle w:val="Heading1"/></w:pPr><w:r><w:t>Leave Policy</w:t></w:r></w:p>
    <w:p><w:r><w:t>Annual leave is 12 days.</w:t></w:r></w:p>
    <w:tbl>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Role</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>Days</w:t></w:r></w:p></w:tc>
      </w:tr>
      <w:tr>
        <w:tc><w:p><w:r><w:t>Staff | Full</w:t></w:r></w:p></w:tc>
        <w:tc><w:p><w:r><w:t>12</w:t></w:r></w:p></w:tc>
      </w:tr>
    </w:tbl>
  </w:body>
</w:document>`
	md, err := ParseDOCX(buildTestDOCX(t, xml))
	if err != nil {
		t.Fatalf("ParseDOCX error: %v", err)
	}
	if !strings.Contains(md, "# Leave Policy") {
		t.Errorf("missing H1 heading in %q", md)
	}
	if !strings.Contains(md, "Annual leave is 12 days.") {
		t.Errorf("missing paragraph in %q", md)
	}
	if !strings.Contains(md, `| Staff \| Full | 12 |`) {
		t.Errorf("expected escaped pipe table row in %q", md)
	}
}

func TestParseDOCXRejectsInvalidInput(t *testing.T) {
	if _, err := ParseDOCX(nil); err == nil {
		t.Fatal("expected error for empty input")
	}
	if _, err := ParseDOCX([]byte("not-a-zip")); err == nil {
		t.Fatal("expected error for invalid zip")
	}
}

func TestParseDOCXExtractsHeadersAndFooters(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	files := map[string]string{
		"word/header1.xml":  `<w:hdr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p><w:r><w:t>DOC-CODE-2026</w:t></w:r></w:p></w:hdr>`,
		"word/document.xml": `<w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Main body text.</w:t></w:r></w:p></w:body></w:document>`,
		"word/footer1.xml":  `<w:ftr xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:p><w:r><w:t>Confidential Rev 3</w:t></w:r></w:p></w:ftr>`,
	}
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("create %s: %v", name, err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	md, err := ParseDOCX(buf.Bytes())
	if err != nil {
		t.Fatalf("ParseDOCX: %v", err)
	}
	for _, want := range []string{"DOC-CODE-2026", "Main body text.", "Confidential Rev 3"} {
		if !strings.Contains(md, want) {
			t.Fatalf("expected %q in extracted DOCX markdown:\n%s", want, md)
		}
	}
}

func TestParseDOCXFileStreamsFromDisk(t *testing.T) {
	path := t.TempDir() + "/sample.docx"
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, err := zw.Create("word/document.xml")
	if err != nil {
		t.Fatalf("create xml: %v", err)
	}
	_, _ = w.Write([]byte(`<?xml version="1.0" encoding="UTF-8"?><w:document xmlns:w="http://schemas.openxmlformats.org/wordprocessingml/2006/main"><w:body><w:p><w:r><w:t>Streamed DOCX content</w:t></w:r></w:p></w:body></w:document>`))
	if err := zw.Close(); err != nil {
		t.Fatalf("close zip: %v", err)
	}
	if err := os.WriteFile(path, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write docx: %v", err)
	}
	got, err := ParseDOCXFile(path)
	if err != nil || !strings.Contains(got, "Streamed DOCX content") {
		t.Fatalf("ParseDOCXFile failed: got=%q err=%v", got, err)
	}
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
