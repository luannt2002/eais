package sheetops

import (
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestNormalizeTabularToXLSXHandlesBOMAndSemicolonAndLeadingZero(t *testing.T) {
	csvData := append([]byte{0xEF, 0xBB, 0xBF}, []byte("Mã;Tên;Số tiền\n00123;Khoản A;1500\n00456;Khoản B;2500\n")...)
	xlsxBytes, converted, err := NormalizeTabularToXLSX(csvData, "export.csv")
	if err != nil {
		t.Fatalf("NormalizeTabularToXLSX: %v", err)
	}
	if !converted {
		t.Fatalf("expected converted=true")
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows("Sheet1")
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d (err=%v)", len(rows), err)
	}
	if rows[1][0] != "00123" || rows[2][0] != "00456" {
		t.Fatalf("expected leading zeros preserved, got %+v", rows)
	}
}

func TestScanWorkbookHygieneDetectsPIIAndDuplicateKeys(t *testing.T) {
	wb := buildSimpleXlsx(t, "NhanSu", [][]any{
		{"Họ tên", "Số CCCD", "Lương"},
		{"Nguyen Van A", "001234567890", 1000},
		{"Nguyen Van B", "001234567891", 2000},
		{"Nguyen Van A", "001234567890", 1000},
	})
	findings := ScanWorkbookHygiene(wb)
	hasPII := false
	hasDup := false
	for _, fd := range findings {
		if fd.Code == "PII_COLUMN_WARNING" {
			hasPII = true
		}
		if fd.Code == "DUPLICATE_KEY" {
			hasDup = true
		}
	}
	if !hasPII || !hasDup {
		t.Fatalf("expected both PII_COLUMN_WARNING and DUPLICATE_KEY, got %+v", findings)
	}
}

func TestScanWorkbookHygieneDetectsNumberStoredAsText(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetCellValue("Sheet1", "A1", "Hạng mục")
	_ = f.SetCellValue("Sheet1", "B1", "Số tiền")
	_ = f.SetCellValue("Sheet1", "A2", "Mục 1")
	_ = f.SetCellStr("Sheet1", "B2", "1.500.000")
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatal(err)
	}
	findings := ScanWorkbookHygiene(buf.Bytes())
	found := false
	for _, fd := range findings {
		if fd.Code == "NUMBER_STORED_AS_TEXT" && fd.Cell == "B2" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected NUMBER_STORED_AS_TEXT at B2, got %+v", findings)
	}
}
