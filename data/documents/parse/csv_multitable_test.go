package parse

import (
	"strings"
	"testing"
)

func TestCSVToMarkdown_TwoRowHeaderCollapse(t *testing.T) {
	csvData := strings.Join([]string{
		"STT,Tên kho,Mã hàng,,,",
		",,,Ngày nhập,Ngày xuất,Ghi chú",
		"1,Kho HN,SP01,2026-11-01,2026-11-10,Tốt",
	}, "\n")
	md := CSVToMarkdown(csvData, "TonKho", 25, 550)
	if !strings.Contains(md, "| STT | Tên kho | Mã hàng | Ngày nhập | Ngày xuất | Ghi chú |") {
		t.Fatalf("expected collapsed 2-row header, got:\n%s", md)
	}
	if strings.Contains(md, "Col4") {
		t.Fatalf("expected no Col4 placeholder after collapse, got:\n%s", md)
	}
}

func TestCSVToMarkdown_MultiTableAndNoDuplicateSectionPrefix(t *testing.T) {
	csvData := strings.Join([]string{
		"STT,Dịch vụ,Giá",
		"1,Gói A,100000",
		"- Bao gồm chăm sóc cơ bản,,",
		"Bước 2: Bảng giá phụ,,",
		"STT,Khu vực,Giá lẻ",
		"1,Vùng X,200000",
	}, "\n")
	md := CSVToMarkdown(csvData, "BangGia", 25, 550)
	if !strings.Contains(md, "100000 ; - Bao gồm chăm sóc cơ bản") {
		t.Fatalf("expected orphan continuation merged into previous row, got:\n%s", md)
	}
	if !strings.Contains(md, "## Bước 2: Bảng giá phụ") {
		t.Fatalf("expected clean H2 subsection heading, got:\n%s", md)
	}
	if strings.Contains(md, "BangGia › Bước 2") {
		t.Fatalf("must not duplicate root title in subsection heading, got:\n%s", md)
	}
}
