package ingestion

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func buildTestWorkbook(t *testing.T, path string) {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()

	f.SetSheetName("Sheet1", "Pricing")
	rows := [][]any{
		{"Category", "Item", "Price"},
		{"Cloud", "Tier A", "1200000"},
		{"", "Tier B", "2500000"},
		{"", "Tier C", "300000"},
	}
	for r, row := range rows {
		for c, val := range row {
			cell, err := excelize.CoordinatesToCellName(c+1, r+1)
			if err != nil {
				t.Fatalf("CoordinatesToCellName: %v", err)
			}
			if err := f.SetCellValue("Pricing", cell, val); err != nil {
				t.Fatalf("SetCellValue: %v", err)
			}
		}
	}
	if err := f.MergeCell("Pricing", "A2", "A4"); err != nil {
		t.Fatalf("MergeCell: %v", err)
	}

	if _, err := f.NewSheet("ScratchPad"); err != nil {
		t.Fatalf("NewSheet: %v", err)
	}
	_ = f.SetCellValue("ScratchPad", "A1", "Internal")
	_ = f.SetCellValue("ScratchPad", "A2", "Noise")

	if err := f.SaveAs(path); err != nil {
		t.Fatalf("SaveAs: %v", err)
	}
}

func TestParseXLSXFilePropagatesVerticalMergesAndExcludesSheets(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := filepath.Join(dir, "catalog.xlsx")
	buildTestWorkbook(t, xlsxPath)

	md, err := ParseXLSXFile(xlsxPath, []string{"scratchpad"})
	if err != nil {
		t.Fatalf("ParseXLSXFile: %v", err)
	}
	if strings.Contains(md, "ScratchPad") || strings.Contains(md, "Noise") {
		t.Fatalf("excluded sheet leaked into output:\n%s", md)
	}
	if !strings.Contains(md, "## Pricing") {
		t.Fatalf("missing Pricing heading:\n%s", md)
	}
	if strings.Count(md, "| Cloud |") != 3 {
		t.Fatalf("expected vertical merge 'Cloud' propagated to all 3 rows, got:\n%s", md)
	}
	if !strings.Contains(md, "| Cloud | Tier B | 2500000 |") {
		t.Fatalf("expected Tier B row, got:\n%s", md)
	}
}

func TestRenderXLSXSheetSwitchesToRowCardsForWideSheets(t *testing.T) {
	header := []string{"C1", "C2", "C3", "C4", "C5", "C6", "C7", "C8", "C9"}
	row := []string{"V1", "", "V3", "", "", "", "", "", "V9"}
	md := renderXLSXSheet("WideMatrix", [][]string{header, row})
	if !strings.Contains(md, "### Row 1") || !strings.Contains(md, "- C1: V1") || !strings.Contains(md, "- C9: V9") {
		t.Fatalf("expected row_card rendering for >8 cols:\n%s", md)
	}
	if strings.Contains(md, "- C2:") {
		t.Fatalf("empty cells should be omitted in row_card mode:\n%s", md)
	}
}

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

func TestReadXLSXVerticalMergedCells(t *testing.T) {
	dir := t.TempDir()
	xlsxPath := filepath.Join(dir, "merged.xlsx")

	f := excelize.NewFile()
	sheet := "Sheet1"
	_ = f.SetCellValue(sheet, "A1", "record_id")
	_ = f.SetCellValue(sheet, "B1", "date")
	_ = f.SetCellValue(sheet, "C1", "entity")
	_ = f.SetCellValue(sheet, "D1", "quantity")

	_ = f.SetCellValue(sheet, "A2", "R1")
	_ = f.SetCellValue(sheet, "B2", "2026-10-10")
	_ = f.SetCellValue(sheet, "C2", "EX-01")
	_ = f.SetCellValue(sheet, "D2", "100")

	_ = f.SetCellValue(sheet, "A3", "R2")
	_ = f.SetCellValue(sheet, "D3", "250")
	_ = f.MergeCell(sheet, "B2", "B3")
	_ = f.MergeCell(sheet, "C2", "C3")

	if err := f.SaveAs(xlsxPath); err != nil {
		t.Fatalf("save xlsx: %v", err)
	}
	_ = f.Close()

	rows, err := readXLSX(xlsxPath, sheet, 0)
	if err != nil {
		t.Fatalf("readXLSX: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("expected 2 rows, got %d", len(rows))
	}
	if rows[1]["date"] != "2026-10-10" || rows[1]["entity"] != "EX-01" {
		t.Fatalf("vertical merge not forward-filled: %+v", rows[1])
	}
}
