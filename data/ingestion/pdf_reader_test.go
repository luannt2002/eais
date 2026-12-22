package ingestion

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

type stubTextExtractor struct{ text string }

func (s stubTextExtractor) PDFText(_ string) (string, error) { return s.text, nil }

func TestMatchDefaultPDFLine(t *testing.T) {
	cases := []struct {
		in   string
		id   string
		body string
		ok   bool
	}{
		{"  12.   máy 03 400 lít  ", "12", "máy 03 400 lít", true},
		{"1.\tđơn đá 300 lít", "1", "đơn đá 300 lít", true},
		{"3) đơn đá 20 lít", "", "", false},
		{"1.không có khoảng trắng", "", "", false},
		{"1.   ", "", "", false},
		{"Báo cáo ngày 19/10/2026", "", "", false},
	}
	for _, tc := range cases {
		id, body, ok := matchDefaultPDFLine(tc.in)
		if ok != tc.ok || id != tc.id || body != tc.body {
			t.Errorf("matchDefaultPDFLine(%q) = (%q, %q, %v), want (%q, %q, %v)", tc.in, id, body, ok, tc.id, tc.body, tc.ok)
		}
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

func TestConfigurablePDFHeaderLinesAndLinePattern(t *testing.T) {
	dir := t.TempDir()
	pdfPath := filepath.Join(dir, "2026-10-10.pdf")
	if err := os.WriteFile(pdfPath, []byte("%PDF-1.4"), 0o600); err != nil {
		t.Fatal(err)
	}
	stub := stubTextExtractor{
		text: "CONG TY ABC\nBAO CAO NGAY 10/10\n#01: may 03 400 L\n#02: may 04 500 L\n",
	}
	rows, err := readPDFLines(context.Background(), pdfPath, FileSpec{
		Format:      "pdf_lines",
		HeaderLines: 2,
		LinePattern: `^\s*#(\d+):\s+(.+?)\s*$`,
	}, stub)
	if err != nil {
		t.Fatalf("readPDFLines: %v", err)
	}
	if len(rows) != 2 || rows[0]["record_id"] != "01" || rows[1]["record_id"] != "02" {
		t.Fatalf("unexpected pdf rows: %+v", rows)
	}
}

func TestReadPDFLinesRejectsNilExtractor(t *testing.T) {
	if _, err := readPDFLines(context.Background(), "dummy.pdf", FileSpec{Format: "pdf_lines"}, nil); err == nil {
		t.Fatal("readPDFLines must fail safely when TextExtractor is nil")
	}
}
