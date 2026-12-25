package sheetops

import (
	"archive/zip"
	"bytes"
	"testing"

	"github.com/xuri/excelize/v2"
)

func buildSimpleXlsx(t *testing.T, sheet string, rows [][]any) []byte {
	t.Helper()
	f := excelize.NewFile()
	defer f.Close()
	_ = f.SetSheetName(f.GetSheetName(0), sheet)
	for rIdx, r := range rows {
		for cIdx, v := range r {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rIdx+1)
			_ = f.SetCellValue(sheet, cell, v)
		}
	}
	buf, err := f.WriteToBuffer()
	if err != nil {
		t.Fatalf("write xlsx: %v", err)
	}
	return buf.Bytes()
}

func TestCompareWorkbooksDetectsAddedRemovedAndChanged(t *testing.T) {
	base := buildSimpleXlsx(t, "BaoCao", [][]any{
		{"Hạng mục", "Số tiền"},
		{"Chi phí A", 1000},
		{"Chi phí B", 2000},
		{"Chi phí C", 3000},
	})
	target := buildSimpleXlsx(t, "BaoCao", [][]any{
		{"Hạng mục", "Số tiền"},
		{"Chi phí A", 1000},
		{"Chi phí B", 2500},
		{"Chi phí D", 500},
	})

	rep, err := CompareWorkbooks(base, target, "", "A", "B")
	if err != nil {
		t.Fatalf("CompareWorkbooks: %v", err)
	}
	if rep.AddedCount != 1 || rep.RemovedCount != 1 || rep.ChangedCount != 1 || rep.UnchangedCount != 1 {
		t.Fatalf("unexpected diff counts: %+v", rep)
	}
	if rep.TotalDelta != -2000 {
		t.Fatalf("expected total delta -2000, got %v", rep.TotalDelta)
	}
}

func TestMergeWorkbooksConsolidatesWithSourceColumn(t *testing.T) {
	w1 := buildSimpleXlsx(t, "Data", [][]any{
		{"Mã", "Tên", "Số tiền"},
		{"001", "Mục 1", 100},
	})
	w2 := buildSimpleXlsx(t, "Data", [][]any{
		{"Mã", "Tên", "Số tiền"},
		{"002", "Mục 2", 250},
	})
	mergedBytes, sum, err := MergeWorkbooks([]NamedWorkbook{
		{Name: "phong_a.xlsx", Data: w1},
		{Name: "phong_b.xlsx", Data: w2},
	}, "")
	if err != nil {
		t.Fatalf("MergeWorkbooks: %v", err)
	}
	if sum.FileCount != 2 || sum.TotalRows != 2 {
		t.Fatalf("unexpected merge summary: %+v", sum)
	}
	f, err := excelize.OpenReader(bytes.NewReader(mergedBytes))
	if err != nil {
		t.Fatalf("open merged: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows("TongHop")
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 rows in TongHop, got %d (err=%v)", len(rows), err)
	}
	if rows[0][0] != "Nguồn tệp" || rows[1][0] != "phong_a.xlsx" || rows[2][0] != "phong_b.xlsx" {
		t.Fatalf("unexpected source column values: %+v", rows)
	}
	if rows[1][1] != "001" {
		t.Fatalf("expected leading zero preserved for 001, got %q", rows[1][1])
	}
}

func TestExtractDocxPlaceholders(t *testing.T) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	w, _ := zw.Create("word/document.xml")
	_, _ = w.Write([]byte(`<w:document><w:body><w:p><w:r><w:t>{{org_name}}</w:t></w:r><w:r><w:t>{{doc_</w:t></w:r><w:r><w:t>code}}</w:t></w:r><w:r><w:t>{{row.amount}}</w:t></w:r></w:p></w:body></w:document>`))
	_ = zw.Close()

	vars, rowFields, err := ExtractDocxPlaceholders(buf.Bytes())
	if err != nil {
		t.Fatalf("ExtractDocxPlaceholders: %v", err)
	}
	if len(vars) != 2 || vars[0] != "doc_code" || vars[1] != "org_name" {
		t.Fatalf("unexpected vars: %+v", vars)
	}
	if len(rowFields) != 1 || rowFields[0] != "amount" {
		t.Fatalf("unexpected row fields: %+v", rowFields)
	}
}

func TestBuildScenarioComparisonXLSXSideBySide(t *testing.T) {
	xlsxBytes, err := BuildScenarioComparisonXLSX("So sánh 2 phương án", []ScenarioColumn{
		{
			Label:       "PA 1",
			TargetTotal: 300,
			AfterTotal:  300,
			Discrepancy: 0,
			Rows: []ScenarioRow{
				{ID: "1", Name: "Mục A", Before: 100, After: 100, Delta: 0, Locked: true},
				{ID: "2", Name: "Mục B", Before: 150, After: 200, Delta: 50},
			},
		},
		{
			Label:       "PA 2",
			TargetTotal: 350,
			AfterTotal:  350,
			Discrepancy: 0,
			Rows: []ScenarioRow{
				{ID: "1", Name: "Mục A", Before: 100, After: 100, Delta: 0, Locked: true},
				{ID: "2", Name: "Mục B", Before: 150, After: 250, Delta: 100},
			},
		},
	})
	if err != nil {
		t.Fatalf("BuildScenarioComparisonXLSX: %v", err)
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatalf("open xlsx: %v", err)
	}
	defer f.Close()
	rows, err := f.GetRows("SoSanhPhuongAn")
	if err != nil || len(rows) < 7 {
		t.Fatalf("expected >=7 rows, got %d (err=%v)", len(rows), err)
	}
	if rows[2][3] != "PA 1 (Sau)" || rows[2][5] != "PA 2 (Sau)" {
		t.Fatalf("unexpected headers: %+v", rows[2])
	}
}

func TestCompareWorkbooksNormalizesMessyKeys(t *testing.T) {
	base := buildSimpleXlsx(t, "BaoCao", [][]any{
		{"Hạng mục", "Số tiền"},
		{"Chi phí   Văn phòng", 1000},
	})
	target := buildSimpleXlsx(t, "BaoCao", [][]any{
		{"Hạng mục", "Số tiền"},
		{"  chi phí văn phòng ", 1500},
	})
	rep, err := CompareWorkbooks(base, target, "", "A", "B")
	if err != nil {
		t.Fatalf("CompareWorkbooks: %v", err)
	}
	if rep.AddedCount != 0 || rep.RemovedCount != 0 || rep.ChangedCount != 1 {
		t.Fatalf("expected 1 changed (0 added/removed), got %+v", rep)
	}
}

func TestMergeWorkbooksMapsReorderedAndExtraColumns(t *testing.T) {
	w1 := buildSimpleXlsx(t, "Data", [][]any{
		{"Mã", "Số tiền", "Tên"},
		{"001", 100, "Mục 1"},
	})
	w2 := buildSimpleXlsx(t, "Data", [][]any{
		{"Tên", "Ghi chú", "Số tiền", "Mã"},
		{"Mục 2", "Bổ sung", 250, "002"},
	})
	mergedBytes, sum, err := MergeWorkbooks([]NamedWorkbook{
		{Name: "a.xlsx", Data: w1},
		{Name: "b.xlsx", Data: w2},
	}, "")
	if err != nil {
		t.Fatalf("MergeWorkbooks: %v", err)
	}
	if !sum.Files[1].HeaderMismatch {
		t.Fatalf("expected header_mismatch=true for reordered/extra columns")
	}
	f, err := excelize.OpenReader(bytes.NewReader(mergedBytes))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	rows, err := f.GetRows("TongHop")
	if err != nil || len(rows) != 3 {
		t.Fatalf("expected 3 rows, got %d (err=%v)", len(rows), err)
	}
	// Header: Nguồn tệp | Mã | Số tiền | Tên | Ghi chú
	if rows[2][1] != "002" || rows[2][2] != "250" || rows[2][3] != "Mục 2" || rows[2][4] != "Bổ sung" {
		t.Fatalf("reordered row mapped incorrectly: %+v", rows[2])
	}
}

func TestAggregateWorkbookGroupsAndSumsAccurately(t *testing.T) {
	wb := buildSimpleXlsx(t, "ChiPhi", [][]any{
		{"Phòng ban", "Số tiền"},
		{"Kế toán", 1000},
		{"  kế toán ", 500},
		{"Nhân sự", 2500},
		{"Tổng cộng", 4000},
	})
	rep, xlsxBytes, err := AggregateWorkbook(wb, "", "A", "B")
	if err != nil {
		t.Fatalf("AggregateWorkbook: %v", err)
	}
	if rep.GroupCount != 2 || rep.TotalRows != 3 || rep.GrandTotal != 4000 {
		t.Fatalf("unexpected aggregate report: %+v", rep)
	}
	if rep.Items[0].Group != "Nhân sự" || rep.Items[0].Total != 2500 {
		t.Fatalf("expected Nhân sự first, got %+v", rep.Items)
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	formula, _ := f.GetCellFormula("TongHopNhom", "D4")
	if formula != "SUM(D2:D3)" {
		t.Fatalf("expected live SUM(D2:D3) formula, got %q", formula)
	}
}
