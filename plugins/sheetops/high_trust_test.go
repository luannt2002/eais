package sheetops

import (
	"archive/zip"
	"bytes"
	"io"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func TestAuditFormulaRecalcAndSubtotalGap(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sh := f.GetSheetName(0)
	_ = f.SetCellValue(sh, "A1", "Item")
	_ = f.SetCellValue(sh, "B1", "Amount")
	_ = f.SetCellValue(sh, "A2", "Row 1")
	_ = f.SetCellValue(sh, "B2", 100)
	_ = f.SetCellValue(sh, "A3", "Row 2")
	_ = f.SetCellValue(sh, "B3", 200)
	_ = f.SetCellValue(sh, "A4", "Row 3")
	_ = f.SetCellValue(sh, "B4", 300)
	_ = f.SetCellValue(sh, "A5", "Total")
	_ = f.SetCellFormula(sh, "B5", "SUBTOTAL(9,B2:B3)")
	_ = f.SetCellFormula(sh, "C5", "1/0")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	rep, err := AuditWorkbook(buf.Bytes(), nil, AuditRuleSet{})
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	hasGap, hasErr := false, false
	for _, item := range rep.Findings {
		if item.Code == "SUM_RANGE_GAP" && item.Cell == "B5" {
			hasGap = true
		}
		if item.Code == "FORMULA_ERROR" && item.Cell == "C5" {
			hasErr = true
		}
	}
	if !hasGap {
		t.Fatalf("expected SUM_RANGE_GAP for SUBTOTAL(9,B2:B3), got: %+v", rep.Findings)
	}
	if !hasErr {
		t.Fatalf("expected FORMULA_ERROR for 1/0, got: %+v", rep.Findings)
	}
}

func TestAuditHeaderAwareColumnResolution(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sh := f.GetSheetName(0)
	_ = f.SetSheetName(sh, "B1")
	_, _ = f.NewSheet("A2")
	_ = f.SetCellValue("A2", "B1", "Task Code")
	_ = f.SetCellValue("A2", "B2", "T01")
	_ = f.SetCellValue("B1", "C1", "Task Code")
	_ = f.SetCellValue("B1", "D1", "Minutes Per Unit")
	_ = f.SetCellValue("B1", "C2", "T99")
	_ = f.SetCellValue("B1", "D2", 12000)

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	rules := AuditRuleSet{
		ForeignKeyRules: []ForeignKeyRule{{
			FromSheet:  "B1",
			FromHeader: "Task Code",
			ToSheet:    "A2",
			ToHeader:   "Task Code",
			StartRow:   2,
		}},
		ThresholdRules: []ThresholdRule{{
			Sheet:     "B1",
			ColHeader: "Minutes Per Unit",
			StartRow:  2,
			MaxValue:  10560,
		}},
	}
	rep, err := AuditWorkbook(buf.Bytes(), nil, rules)
	if err != nil {
		t.Fatalf("audit: %v", err)
	}
	hasFK, hasThresh := false, false
	for _, item := range rep.Findings {
		if item.Code == "CROSS_SHEET_FK_MISSING" && item.Cell == "C2" {
			hasFK = true
		}
		if item.Code == "THRESHOLD_EXCEEDED" && item.Cell == "D2" {
			hasThresh = true
		}
	}
	if !hasFK || !hasThresh {
		t.Fatalf("expected header-resolved FK & threshold findings, got: %+v", rep.Findings)
	}
}

func TestDocxSplitXMLRunsAndDynamicTableRows(t *testing.T) {
	xmlDoc := `<?xml version="1.0" encoding="UTF-8"?>` +
		`<w:document><w:body>` +
		`<w:p><w:r><w:t>Total: </w:t></w:r><w:r><w:t>{{tong_</w:t></w:r><w:r><w:t>tien}}</w:t></w:r><w:r><w:t> VND</w:t></w:r></w:p>` +
		`<w:tbl><w:tr><w:tc><w:p><w:r><w:t>{{row.</w:t></w:r><w:r><w:t>name}}</w:t></w:r></w:p></w:tc>` +
		`<w:tc><w:p><w:r><w:t>{{row.amount}}</w:t></w:r></w:p></w:tc></w:tr></w:tbl>` +
		`</w:body></w:document>`

	var tplBuf bytes.Buffer
	zw := zip.NewWriter(&tplBuf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(xmlDoc))
	_ = zw.Close()

	rendered, err := renderDocxDocument(
		tplBuf.Bytes(),
		map[string]string{"tong_tien": "100.000.000"},
		[]map[string]string{
			{"name": "Unit A", "amount": "60.000.000"},
			{"name": "Unit B", "amount": "40.000.000"},
		},
	)
	if err != nil {
		t.Fatalf("render docx: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(rendered), int64(len(rendered)))
	if err != nil {
		t.Fatalf("open rendered docx: %v", err)
	}
	rc, _ := zr.File[0].Open()
	raw, _ := io.ReadAll(rc)
	_ = rc.Close()
	out := string(raw)
	if strings.Contains(out, "{{") || !strings.Contains(out, "100.000.000") {
		t.Fatalf("split placeholder not replaced cleanly: %s", out)
	}
	if !strings.Contains(out, "Unit A") || !strings.Contains(out, "Unit B") || strings.Count(out, "<w:tr>") != 2 {
		t.Fatalf("dynamic table rows not cloned cleanly: %s", out)
	}
	if err := verifyRenderedDocx(rendered, "100.000.000"); err != nil {
		t.Fatalf("expected post-gate pass, got: %v", err)
	}
	if err := verifyRenderedDocx(rendered, "999.999.999"); err == nil {
		t.Fatalf("expected post-gate to fail on mismatched total")
	}
	if err := verifyRenderedDocx(tplBuf.Bytes(), ""); err == nil {
		t.Fatalf("expected post-gate to fail on unreplaced placeholder")
	}
}

func TestParseWorkbookLinesAndPatchInPlace(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sh := f.GetSheetName(0)
	_ = f.SetCellValue(sh, "A1", "Category")
	_ = f.SetCellValue(sh, "B1", "Budget")
	_ = f.SetCellValue(sh, "A2", "Education")
	_ = f.SetCellValue(sh, "B2", 60000000)
	_ = f.SetCellValue(sh, "A3", "Economy")
	_ = f.SetCellValue(sh, "B3", 25000000)
	_ = f.SetCellValue(sh, "A4", "Operations")
	_ = f.SetCellValue(sh, "B4", 20000000)
	_ = f.SetCellValue(sh, "A5", "Tong cong")
	_ = f.SetCellFormula(sh, "B5", "SUM(B2:B4)")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	parsed, err := ParseWorkbookLines(buf.Bytes(), "", "", "", 2)
	if err != nil {
		t.Fatalf("parse lines: %v", err)
	}
	if len(parsed.Lines) != 3 || parsed.Lines[0].CellRef != "B2" || parsed.TotalSum != 105000000 {
		t.Fatalf("unexpected parsed lines: %+v", parsed)
	}
	parsed.Lines[0].Locked = true
	solved, err := SolveLockedBalance(BalanceRequest{
		TargetTotal: 100000000,
		Lines:       parsed.Lines,
	})
	if err != nil {
		t.Fatalf("solve: %v", err)
	}
	patches := make(map[string]int64, len(solved.DiffRows))
	for i, row := range solved.DiffRows {
		patches[parsed.Lines[i].CellRef] = row.After
	}
	patchedBytes, err := PatchWorkbookCells(buf.Bytes(), parsed.Sheet, patches)
	if err != nil {
		t.Fatalf("patch workbook: %v", err)
	}
	pf, err := excelize.OpenReader(bytes.NewReader(patchedBytes))
	if err != nil {
		t.Fatalf("reopen patched: %v", err)
	}
	defer pf.Close()
	formula, _ := pf.GetCellFormula(sh, "B5")
	if formula != "SUM(B2:B4)" {
		t.Fatalf("expected original formula preserved, got %q", formula)
	}
	calcTotal, err := pf.CalcCellValue(sh, "B5")
	if err != nil || calcTotal != "100000000" {
		t.Fatalf("expected recalculated B5=100000000, got %q (err=%v)", calcTotal, err)
	}
}

func TestAutoFixExpandsSumGapAndRespectsDeclarativeThresholdScaling(t *testing.T) {
	f := excelize.NewFile()
	defer f.Close()
	sheet := f.GetSheetName(0)
	_ = f.SetSheetName(sheet, "Data")
	_ = f.SetCellValue("Data", "A1", "Item")
	_ = f.SetCellValue("Data", "B1", "Amount")
	_ = f.SetCellValue("Data", "C1", "Qty")
	_ = f.SetCellValue("Data", "A2", "Row1")
	_ = f.SetCellValue("Data", "B2", 12000)
	_ = f.SetCellValue("Data", "C2", 2)
	_ = f.SetCellValue("Data", "A3", "Row2")
	_ = f.SetCellValue("Data", "B3", 500)
	_ = f.SetCellValue("Data", "C3", 1)
	_ = f.SetCellValue("Data", "A4", "Total")
	_ = f.SetCellFormula("Data", "B4", "SUM(B2:B2)")

	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatal(err)
	}

	fixedNoScale, changesNoScale, err := AutoFixWorkbook(buf.Bytes(), AuditRuleSet{
		ThresholdRules: []ThresholdRule{{Sheet: "Data", ColHeader: "Amount", StartRow: 2, MaxValue: 10000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f1, _ := excelize.OpenReader(bytes.NewReader(fixedNoScale))
	defer f1.Close()
	if gotFormula, _ := f1.GetCellFormula("Data", "B4"); gotFormula != "SUM(B2:B3)" {
		t.Fatalf("expected SUM(B2:B3), got %q (changes=%+v)", gotFormula, changesNoScale)
	}
	if gotB2, _ := f1.GetCellValue("Data", "B2"); gotB2 != "12000" {
		t.Fatalf("expected B2 untouched without ScaleDivisor, got %q", gotB2)
	}

	fixedScale, _, err := AutoFixWorkbook(buf.Bytes(), AuditRuleSet{
		ThresholdRules: []ThresholdRule{{
			Sheet: "Data", ColHeader: "Amount", StartRow: 2, MaxValue: 10000, ScaleDivisor: 12, PairedColHeader: "Qty",
		}},
	})
	if err != nil {
		t.Fatal(err)
	}
	f2, _ := excelize.OpenReader(bytes.NewReader(fixedScale))
	defer f2.Close()
	if gotB2, _ := f2.GetCellValue("Data", "B2"); gotB2 != "1000" {
		t.Fatalf("expected B2 scaled to 1000, got %q", gotB2)
	}
	if gotC2, _ := f2.GetCellValue("Data", "C2"); gotC2 != "24" {
		t.Fatalf("expected C2 scaled to 24, got %q", gotC2)
	}
}
