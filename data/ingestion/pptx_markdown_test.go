package ingestion

import (
	"archive/zip"
	"bytes"
	"strings"
	"testing"
)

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
