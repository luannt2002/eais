package sheetops

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"strings"
	"testing"

	"github.com/xuri/excelize/v2"
)

func buildTestWorkbook(t *testing.T, fn func(f *excelize.File)) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	fn(f)
	var buf bytes.Buffer
	if err := f.Write(&buf); err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	return buf.Bytes()
}

func TestAuditWorkbookDetectsAllClassicSpreadsheetDefects(t *testing.T) {
	raw := buildTestWorkbook(t, func(f *excelize.File) {
		_ = f.SetSheetName("Sheet1", "Budget")
		_ = f.SetCellValue("Budget", "A1", "Code")
		_ = f.SetCellValue("Budget", "B1", "Amount")
		_ = f.SetCellValue("Budget", "C1", "Minutes")

		_ = f.SetCellStr("Budget", "A2", "4.8132E+12")
		_ = f.SetCellValue("Budget", "B2", 1000)
		_ = f.SetCellValue("Budget", "C2", 12000)

		_ = f.SetCellStr("Budget", "A3", "00123")
		_ = f.SetCellValue("Budget", "B3", -500)
		_ = f.SetCellValue("Budget", "C3", 500)

		_ = f.SetCellValue("Budget", "A4", "Row 4")
		_ = f.SetCellValue("Budget", "B4", 200)

		_ = f.SetCellValue("Budget", "A5", "Tổng cộng")
		_ = f.SetCellValue("Budget", "B5", 700)
		_ = f.SetCellFormula("Budget", "C5", "=[1]External!C5")

		_ = f.SetCellValue("Budget", "A6", "Sub total")
		_ = f.SetCellFormula("Budget", "B6", "=SUM(B2:B3)")

		_, _ = f.NewSheet("Catalog")
		_ = f.SetCellValue("Catalog", "A1", "Code")
		_ = f.SetCellStr("Catalog", "A2", "00123")
	})

	rules := AuditRuleSet{
		NoNegativeSheets: []string{"Budget"},
		ForeignKeyRules: []ForeignKeyRule{
			{FromSheet: "Budget", FromCol: "A", ToSheet: "Catalog", ToCol: "A", StartRow: 2},
		},
		ThresholdRules: []ThresholdRule{
			{Sheet: "Budget", Col: "C", StartRow: 2, MaxValue: 10560},
		},
	}

	rep, err := AuditWorkbook(raw, nil, rules)
	if err != nil {
		t.Fatalf("AuditWorkbook: %v", err)
	}
	if rep.OK || rep.ErrorCount < 6 {
		t.Fatalf("expected >= 6 errors, got ok=%v errors=%d findings=%+v", rep.OK, rep.ErrorCount, rep.Findings)
	}

	codes := map[string]bool{}
	for _, fd := range rep.Findings {
		codes[fd.Code] = true
	}
	for _, want := range []string{
		"SCIENTIFIC_NOTATION_CORRUPTION",
		"NEGATIVE_VALUE",
		"HARDCODED_TOTAL",
		"EXTERNAL_LINK",
		"SUM_RANGE_GAP",
		"CROSS_SHEET_FK_MISSING",
		"THRESHOLD_EXCEEDED",
	} {
		if !codes[want] {
			t.Errorf("missing expected finding code %q; got %+v", want, rep.Findings)
		}
	}
	if !strings.Contains(rep.SummaryText, "lỗi cần sửa") {
		t.Fatalf("expected Vietnamese summary text, got %q", rep.SummaryText)
	}
}

func TestSolveReverseAllocationEnforcesFloorUnderBudgetCap(t *testing.T) {
	req := AllocationRequest{
		BudgetCap: 111208320,
		RoundStep: 1000,
		Members: []AllocationMember{
			{ID: "u1", Name: "Member A", Weight: "1.2", Period1Base: "2340000", Period1Mult: "6", Period2Base: "2530000", Period2Mult: "6"},
			{ID: "u2", Name: "Member B", Weight: "1.0", Period1Base: "2340000", Period1Mult: "6", Period2Base: "2530000", Period2Mult: "6"},
			{ID: "u3", Name: "Member C", Weight: "0.8", Period1Base: "2340000", Period1Mult: "6", Period2Base: "2530000", Period2Mult: "6"},
			{ID: "u4", Name: "Excluded Staff", Weight: "1.0", Period1Base: "2340000", Period1Mult: "6", Excluded: true},
		},
	}
	res, err := SolveReverseAllocation(req)
	if err != nil {
		t.Fatalf("SolveReverseAllocation: %v", err)
	}
	if res.ActiveCount != 3 {
		t.Fatalf("expected 3 active members, got %d", res.ActiveCount)
	}
	if res.TotalAllocated > req.BudgetCap {
		t.Fatalf("total allocated %d exceeded budget cap %d", res.TotalAllocated, req.BudgetCap)
	}
	if res.TotalAllocated+res.RemainingBudget != req.BudgetCap {
		t.Fatalf("accounting identity broken: %d + %d != %d", res.TotalAllocated, res.RemainingBudget, req.BudgetCap)
	}
	if res.Items[3].Allocated != 0 {
		t.Fatalf("excluded member must receive 0, got %d", res.Items[3].Allocated)
	}
	if res.Items[0].Allocated <= res.Items[1].Allocated || res.Items[1].Allocated <= res.Items[2].Allocated {
		t.Fatalf("expected strict weight ordering u1 > u2 > u3, got %+v", res.Items)
	}
}

func TestSolveLockedBalancePreservesLockedAndZeroDiscrepancy(t *testing.T) {
	req := BalanceRequest{
		TargetTotal: 100000,
		RoundStep:   100,
		Lines: []BalanceLine{
			{ID: "edu", Name: "Protected Line", Current: 60000, Locked: true},
			{ID: "ops1", Name: "Flexible A", Current: 30000, Locked: false, MinValue: 5000},
			{ID: "ops2", Name: "Flexible B", Current: 20000, Locked: false, MinValue: 5000},
		},
	}
	res, err := SolveLockedBalance(req)
	if err != nil {
		t.Fatalf("SolveLockedBalance: %v", err)
	}
	if res.Discrepancy != 0 || res.AfterTotal != 100000 {
		t.Fatalf("expected exact 100000 with 0 discrepancy, got %+v", res)
	}
	if res.DiffRows[0].After != 60000 || res.DiffRows[0].Delta != 0 {
		t.Fatalf("locked line must not change: %+v", res.DiffRows[0])
	}
	for _, r := range res.DiffRows[1:] {
		if r.After < 5000 {
			t.Fatalf("flexible line violated min bound: %+v", r)
		}
	}
}

func TestBuildExportBundleCreatesXlsxAndDocxWithTextPreservation(t *testing.T) {
	var docxTpl bytes.Buffer
	zw := zip.NewWriter(&docxTpl)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document><w:body><w:p><w:t>Total: {{total_amount}} &amp; {{unit_name}}</w:t></w:p></w:body></w:document>`))
	_ = zw.Close()

	bundle, err := BuildExportBundle(context.Background(), ExportRequest{
		Title:        "Budget Report 2027",
		SheetName:    "Summary",
		Headers:      []string{"Code", "Amount"},
		TextColIndex: []int{0},
		Rows:         [][]string{{"00109527", "111208320"}},
		Placeholders: map[string]string{"total_amount": "111.208.320", "unit_name": "Unit A & B"},
	}, docxTpl.Bytes())
	if err != nil {
		t.Fatalf("BuildExportBundle: %v", err)
	}

	zr, err := zip.NewReader(bytes.NewReader(bundle), int64(len(bundle)))
	if err != nil {
		t.Fatalf("open bundle zip: %v", err)
	}
	foundXlsx, foundDocx := false, false
	for _, f := range zr.File {
		rc, _ := f.Open()
		data, _ := io.ReadAll(rc)
		_ = rc.Close()
		if strings.HasSuffix(f.Name, ".xlsx") {
			foundXlsx = true
			ef, err := excelize.OpenReader(bytes.NewReader(data))
			if err != nil {
				t.Fatalf("open exported xlsx: %v", err)
			}
			v, _ := ef.GetCellValue("Summary", "A2")
			_ = ef.Close()
			if v != "00109527" {
				t.Fatalf("leading zeros lost in exported xlsx: got %q", v)
			}
		}
		if strings.HasSuffix(f.Name, ".docx") {
			foundDocx = true
			dzr, _ := zip.NewReader(bytes.NewReader(data), int64(len(data)))
			for _, df := range dzr.File {
				if df.Name == "word/document.xml" {
					drc, _ := df.Open()
					xmlBytes, _ := io.ReadAll(drc)
					_ = drc.Close()
					if !strings.Contains(string(xmlBytes), "111.208.320") || !strings.Contains(string(xmlBytes), "Unit A &amp; B") {
						t.Fatalf("unexpected docx xml: %s", string(xmlBytes))
					}
				}
			}
		}
	}
	if !foundXlsx || !foundDocx {
		t.Fatalf("expected both xlsx and docx in bundle, got xlsx=%v docx=%v", foundXlsx, foundDocx)
	}
}
