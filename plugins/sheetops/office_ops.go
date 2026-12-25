package sheetops

import (
	"archive/zip"
	"bytes"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"

	"github.com/xuri/excelize/v2"
)

type DiffRowItem struct {
	Key        string  `json:"key"`
	Label      string  `json:"label,omitempty"`
	Status     string  `json:"status"` // added | removed | changed
	BaseValue  string  `json:"base_value,omitempty"`
	NewValue   string  `json:"new_value,omitempty"`
	HasNumeric bool    `json:"has_numeric,omitempty"`
	Delta      float64 `json:"delta,omitempty"`
}

type WorkbookDiffReport struct {
	BaseSheet      string        `json:"base_sheet"`
	TargetSheet    string        `json:"target_sheet"`
	KeyCol         string        `json:"key_col"`
	ValueCol       string        `json:"value_col"`
	AddedCount     int           `json:"added_count"`
	RemovedCount   int           `json:"removed_count"`
	ChangedCount   int           `json:"changed_count"`
	UnchangedCount int           `json:"unchanged_count"`
	BaseTotal      float64       `json:"base_total"`
	TargetTotal    float64       `json:"target_total"`
	TotalDelta     float64       `json:"total_delta"`
	Items          []DiffRowItem `json:"items"`
	SummaryText    string        `json:"summary_text"`
}

type NamedWorkbook struct {
	Name string
	Data []byte
}

type MergeFileStat struct {
	Name           string `json:"name"`
	Sheet          string `json:"sheet"`
	RowCount       int    `json:"row_count"`
	HeaderMismatch bool   `json:"header_mismatch,omitempty"`
}

type MergeSummary struct {
	FileCount  int             `json:"file_count"`
	TotalRows  int             `json:"total_rows"`
	Headers    []string        `json:"headers"`
	Files      []MergeFileStat `json:"files"`
	TargetName string          `json:"target_sheet"`
}

func CompareWorkbooks(baseBytes, targetBytes []byte, sheetHint, keyColHint, valueColHint string) (WorkbookDiffReport, error) {
	baseFile, err := excelize.OpenReader(bytes.NewReader(baseBytes))
	if err != nil {
		return WorkbookDiffReport{}, fmt.Errorf("sheetops: cannot open base workbook: %w", err)
	}
	defer baseFile.Close()

	targetFile, err := excelize.OpenReader(bytes.NewReader(targetBytes))
	if err != nil {
		return WorkbookDiffReport{}, fmt.Errorf("sheetops: cannot open target workbook: %w", err)
	}
	defer targetFile.Close()

	baseSheet := pickSheet(baseFile.GetSheetList(), sheetHint)
	targetSheet := pickSheet(targetFile.GetSheetList(), sheetHint)
	if baseSheet == "" || targetSheet == "" {
		return WorkbookDiffReport{}, fmt.Errorf("sheetops: workbook contains no sheets")
	}

	baseRows, err := baseFile.GetRows(baseSheet)
	if err != nil {
		return WorkbookDiffReport{}, err
	}
	targetRows, err := targetFile.GetRows(targetSheet)
	if err != nil {
		return WorkbookDiffReport{}, err
	}

	keyIdx, keyCol := detectNameColumn(baseRows, keyColHint)
	valIdx, valCol := detectValueColumn(baseRows, valueColHint, keyIdx)
	keyZero := keyIdx - 1
	valZero := valIdx - 1

	type rowEntry struct {
		display string
		normKey string
		val     string
		num     float64
		isNum   bool
	}

	extract := func(rows [][]string) (map[string]rowEntry, []string, float64) {
		m := make(map[string]rowEntry)
		order := make([]string, 0)
		var total float64
		for rIdx, row := range rows {
			if rIdx == 0 {
				continue
			}
			if keyZero < 0 || keyZero >= len(row) {
				continue
			}
			kDisplay := strings.TrimSpace(row[keyZero])
			if kDisplay == "" || rowMatchesKeywords(row, defaultAuditRuleSet().TotalRowKeywords) {
				continue
			}
			kNorm := normalizeHeader(kDisplay)
			v := ""
			if valZero >= 0 && valZero < len(row) {
				v = strings.TrimSpace(row[valZero])
			}
			num, ok := parseLocaleFloat(v)
			if ok {
				total += num
			}
			if _, exists := m[kNorm]; !exists {
				order = append(order, kNorm)
			}
			m[kNorm] = rowEntry{display: kDisplay, normKey: kNorm, val: v, num: num, isNum: ok}
		}
		return m, order, total
	}

	baseMap, baseOrder, baseTotal := extract(baseRows)
	targetMap, targetOrder, targetTotal := extract(targetRows)

	rep := WorkbookDiffReport{
		BaseSheet:   baseSheet,
		TargetSheet: targetSheet,
		KeyCol:      keyCol,
		ValueCol:    valCol,
		BaseTotal:   math.Round(baseTotal*100) / 100,
		TargetTotal: math.Round(targetTotal*100) / 100,
		TotalDelta:  math.Round((targetTotal-baseTotal)*100) / 100,
		Items:       make([]DiffRowItem, 0),
	}

	seen := make(map[string]bool, len(baseMap)+len(targetMap))
	for _, k := range baseOrder {
		seen[k] = true
		b := baseMap[k]
		t, exists := targetMap[k]
		if !exists {
			rep.RemovedCount++
			rep.Items = append(rep.Items, DiffRowItem{
				Key:        b.display,
				Status:     "removed",
				BaseValue:  b.val,
				HasNumeric: b.isNum,
				Delta:      -b.num,
			})
			continue
		}
		if b.isNum && t.isNum {
			diff := math.Round((t.num-b.num)*100) / 100
			if math.Abs(diff) > 0.0001 {
				rep.ChangedCount++
				rep.Items = append(rep.Items, DiffRowItem{
					Key:        b.display,
					Status:     "changed",
					BaseValue:  b.val,
					NewValue:   t.val,
					HasNumeric: true,
					Delta:      diff,
				})
			} else {
				rep.UnchangedCount++
			}
		} else if b.val != t.val {
			rep.ChangedCount++
			rep.Items = append(rep.Items, DiffRowItem{
				Key:       b.display,
				Status:    "changed",
				BaseValue: b.val,
				NewValue:  t.val,
			})
		} else {
			rep.UnchangedCount++
		}
	}

	for _, k := range targetOrder {
		if seen[k] {
			continue
		}
		t := targetMap[k]
		rep.AddedCount++
		rep.Items = append(rep.Items, DiffRowItem{
			Key:        t.display,
			Status:     "added",
			NewValue:   t.val,
			HasNumeric: t.isNum,
			Delta:      t.num,
		})
	}

	rep.SummaryText = fmt.Sprintf(
		"ĐỐI CHIẾU 2 BẢNG TÍNH (%s!%s:%s)\n- Thêm mới: %d dòng\n- Đã xóa: %d dòng\n- Thay đổi: %d dòng\n- Không đổi: %d dòng\n- Tổng bản gốc: %.0f → Bản mới: %.0f (Chênh: %+.0f)",
		baseSheet, keyCol, valCol, rep.AddedCount, rep.RemovedCount, rep.ChangedCount, rep.UnchangedCount, rep.BaseTotal, rep.TargetTotal, rep.TotalDelta,
	)
	return rep, nil
}

func MergeWorkbooks(files []NamedWorkbook, sheetHint string) ([]byte, MergeSummary, error) {
	if len(files) == 0 {
		return nil, MergeSummary{}, fmt.Errorf("sheetops: no workbooks provided for merge")
	}
	const targetSheet = "TongHop"
	out := excelize.NewFile()
	defer out.Close()
	defaultSheet := out.GetSheetName(0)
	_ = out.SetSheetName(defaultSheet, targetSheet)

	summary := MergeSummary{
		FileCount:  len(files),
		TargetName: targetSheet,
		Files:      make([]MergeFileStat, 0, len(files)),
	}

	var canonicalHeaders []string
	colIndexByNorm := make(map[string]int) // normalized header -> 0-based index in canonicalHeaders
	nextRow := 2
	headerWritten := false

	writeHeaderCell := func(cIdx int, label string) {
		cell, _ := excelize.CoordinatesToCellName(cIdx+1, 1)
		_ = out.SetCellStr(targetSheet, cell, label)
	}

	for _, nw := range files {
		f, err := excelize.OpenReader(bytes.NewReader(nw.Data))
		if err != nil {
			return nil, MergeSummary{}, fmt.Errorf("sheetops: cannot open %s: %w", nw.Name, err)
		}
		sh := pickSheet(f.GetSheetList(), sheetHint)
		if sh == "" {
			_ = f.Close()
			continue
		}
		rows, err := f.GetRows(sh)
		_ = f.Close()
		if err != nil || len(rows) == 0 {
			summary.Files = append(summary.Files, MergeFileStat{Name: nw.Name, Sheet: sh, RowCount: 0})
			continue
		}
		srcHeader := trimRow(rows[0])
		mismatch := false
		if !headerWritten {
			writeHeaderCell(0, "Nguồn tệp")
			canonicalHeaders = make([]string, 0, len(srcHeader))
			for _, h := range srcHeader {
				norm := normalizeHeader(h)
				if norm == "" {
					continue
				}
				if _, exists := colIndexByNorm[norm]; !exists {
					colIndexByNorm[norm] = len(canonicalHeaders)
					canonicalHeaders = append(canonicalHeaders, h)
					writeHeaderCell(colIndexByNorm[norm]+1, h)
				}
			}
			headerWritten = true
		} else {
			mismatch = !headersEqualNormalized(canonicalHeaders, srcHeader)
			for _, h := range srcHeader {
				norm := normalizeHeader(h)
				if norm == "" {
					continue
				}
				if _, exists := colIndexByNorm[norm]; !exists {
					colIndexByNorm[norm] = len(canonicalHeaders)
					canonicalHeaders = append(canonicalHeaders, h)
					writeHeaderCell(colIndexByNorm[norm]+1, h)
				}
			}
		}

		// Map each source column index -> target column index (0-based in canonicalHeaders)
		srcToTarget := make([]int, len(srcHeader))
		for cIdx, h := range srcHeader {
			if targetIdx, ok := colIndexByNorm[normalizeHeader(h)]; ok {
				srcToTarget[cIdx] = targetIdx
			} else {
				srcToTarget[cIdx] = -1
			}
		}

		dataCount := 0
		for _, r := range rows[1:] {
			if isEmptyRow(r) {
				continue
			}
			srcCell, _ := excelize.CoordinatesToCellName(1, nextRow)
			_ = out.SetCellStr(targetSheet, srcCell, nw.Name)
			for cIdx, val := range r {
				if cIdx >= len(srcToTarget) || srcToTarget[cIdx] < 0 {
					continue
				}
				cell, _ := excelize.CoordinatesToCellName(srcToTarget[cIdx]+2, nextRow)
				trimmed := strings.TrimSpace(val)
				if num, ok := parseLocaleFloat(trimmed); ok && !looksLikeLeadingZeroCode(trimmed) {
					_ = out.SetCellFloat(targetSheet, cell, num, -1, 64)
				} else {
					_ = out.SetCellStr(targetSheet, cell, val)
				}
			}
			nextRow++
			dataCount++
		}
		summary.TotalRows += dataCount
		summary.Files = append(summary.Files, MergeFileStat{
			Name:           nw.Name,
			Sheet:          sh,
			RowCount:       dataCount,
			HeaderMismatch: mismatch,
		})
	}
	if headerWritten {
		summary.Headers = append([]string{"Nguồn tệp"}, canonicalHeaders...)
	}

	buf, err := out.WriteToBuffer()
	if err != nil {
		return nil, MergeSummary{}, err
	}
	return buf.Bytes(), summary, nil
}

func ExtractDocxPlaceholders(docxBytes []byte) ([]string, []string, error) {
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return nil, nil, fmt.Errorf("sheetops: invalid docx file: %w", err)
	}
	varsSet := make(map[string]bool)
	rowSet := make(map[string]bool)
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "word/") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			continue
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			continue
		}
		normalized := normalizeDocxPlaceholders(string(raw))
		for _, match := range placeholderRe.FindAllString(normalized, -1) {
			name := strings.TrimSpace(strings.TrimSuffix(strings.TrimPrefix(match, "{{"), "}}"))
			if name == "" {
				continue
			}
			if strings.HasPrefix(name, "row.") {
				rowSet[strings.TrimPrefix(name, "row.")] = true
			} else {
				varsSet[name] = true
			}
		}
	}
	vars := mapKeysSorted(varsSet)
	rows := mapKeysSorted(rowSet)
	return vars, rows, nil
}

func pickSheet(sheets []string, hint string) string {
	if len(sheets) == 0 {
		return ""
	}
	h := strings.TrimSpace(hint)
	if h == "" {
		return sheets[0]
	}
	for _, s := range sheets {
		if strings.EqualFold(strings.TrimSpace(s), h) {
			return s
		}
	}
	hLower := strings.ToLower(h)
	for _, s := range sheets {
		if strings.Contains(strings.ToLower(s), hLower) {
			return s
		}
	}
	return sheets[0]
}

func trimRow(r []string) []string {
	out := make([]string, len(r))
	for i, c := range r {
		out[i] = strings.TrimSpace(c)
	}
	return out
}

func headersEqualNormalized(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if normalizeHeader(a[i]) != normalizeHeader(b[i]) {
			return false
		}
	}
	return true
}

func isEmptyRow(r []string) bool {
	for _, c := range r {
		if strings.TrimSpace(c) != "" {
			return false
		}
	}
	return true
}

func looksLikeLeadingZeroCode(s string) bool {
	return len(s) > 1 && strings.HasPrefix(s, "0") && !strings.HasPrefix(s, "0.") && !strings.HasPrefix(s, "0,")
}

func mapKeysSorted(m map[string]bool) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

type ScenarioRow struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Before int64  `json:"before"`
	After  int64  `json:"after"`
	Delta  int64  `json:"delta"`
	Locked bool   `json:"locked,omitempty"`
}

type ScenarioColumn struct {
	Label       string        `json:"label"`
	TargetTotal int64         `json:"target_total"`
	AfterTotal  int64         `json:"after_total"`
	Discrepancy int64         `json:"discrepancy"`
	Rows        []ScenarioRow `json:"rows"`
}

// BuildScenarioComparisonXLSX renders multiple saved scenarios side-by-side in a
// single presentation-ready Excel sheet for leadership review.
func BuildScenarioComparisonXLSX(title string, scenarios []ScenarioColumn) ([]byte, error) {
	if len(scenarios) == 0 {
		return nil, fmt.Errorf("sheetops: no scenarios provided for comparison")
	}
	f := excelize.NewFile()
	defer f.Close()
	const sheet = "SoSanhPhuongAn"
	_ = f.SetSheetName(f.GetSheetName(0), sheet)

	headerStyle, _ := f.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
	})
	numStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 3})

	docTitle := strings.TrimSpace(title)
	if docTitle == "" {
		docTitle = "BẢNG SO SÁNH PHƯƠNG ÁN"
	}
	_ = f.SetCellStr(sheet, "A1", docTitle)

	// Row 3: headers
	headers := []string{"STT", "Hạng mục", "Trước điều chỉnh"}
	for _, sc := range scenarios {
		lbl := strings.TrimSpace(sc.Label)
		if lbl == "" {
			lbl = "PA"
		}
		headers = append(headers, lbl+" (Sau)", lbl+" (Chênh)")
	}
	for cIdx, h := range headers {
		cell, _ := excelize.CoordinatesToCellName(cIdx+1, 3)
		_ = f.SetCellStr(sheet, cell, h)
		_ = f.SetCellStyle(sheet, cell, cell, headerStyle)
	}

	// Collect unique row keys in stable order from first scenario onward
	rowOrder := make([]string, 0)
	rowMeta := make(map[string]ScenarioRow)
	scLookup := make([]map[string]ScenarioRow, len(scenarios))
	for sIdx, sc := range scenarios {
		m := make(map[string]ScenarioRow, len(sc.Rows))
		for _, r := range sc.Rows {
			k := r.ID
			if strings.TrimSpace(k) == "" {
				k = r.Name
			}
			m[k] = r
			if _, seen := rowMeta[k]; !seen {
				rowMeta[k] = r
				rowOrder = append(rowOrder, k)
			}
		}
		scLookup[sIdx] = m
	}

	// Data rows start at row 4
	rNum := 4
	for idx, k := range rowOrder {
		meta := rowMeta[k]
		sttCell, _ := excelize.CoordinatesToCellName(1, rNum)
		nameCell, _ := excelize.CoordinatesToCellName(2, rNum)
		beforeCell, _ := excelize.CoordinatesToCellName(3, rNum)
		_ = f.SetCellInt(sheet, sttCell, int64(idx+1))
		label := meta.Name
		if meta.Locked {
			label += " (Khóa)"
		}
		_ = f.SetCellStr(sheet, nameCell, label)
		_ = f.SetCellInt(sheet, beforeCell, meta.Before)
		_ = f.SetCellStyle(sheet, beforeCell, beforeCell, numStyle)

		for sIdx := range scenarios {
			afterCell, _ := excelize.CoordinatesToCellName(4+sIdx*2, rNum)
			deltaCell, _ := excelize.CoordinatesToCellName(5+sIdx*2, rNum)
			if r, ok := scLookup[sIdx][k]; ok {
				_ = f.SetCellInt(sheet, afterCell, r.After)
				_ = f.SetCellInt(sheet, deltaCell, r.Delta)
				_ = f.SetCellStyle(sheet, afterCell, afterCell, numStyle)
				_ = f.SetCellStyle(sheet, deltaCell, deltaCell, numStyle)
			}
		}
		rNum++
	}

	// Summary rows
	_ = f.SetCellStr(sheet, fmt.Sprintf("B%d", rNum), "TỔNG MỤC TIÊU / TRẦN")
	_ = f.SetCellStr(sheet, fmt.Sprintf("B%d", rNum+1), "TỔNG SAU TÍNH")
	_ = f.SetCellStr(sheet, fmt.Sprintf("B%d", rNum+2), "SAI SỐ / CÒN DƯ")
	for sIdx, sc := range scenarios {
		col := 4 + sIdx*2
		cTarget, _ := excelize.CoordinatesToCellName(col, rNum)
		cAfter, _ := excelize.CoordinatesToCellName(col, rNum+1)
		cDiff, _ := excelize.CoordinatesToCellName(col, rNum+2)
		_ = f.SetCellInt(sheet, cTarget, sc.TargetTotal)
		_ = f.SetCellInt(sheet, cAfter, sc.AfterTotal)
		_ = f.SetCellInt(sheet, cDiff, sc.Discrepancy)
		_ = f.SetCellStyle(sheet, cTarget, cDiff, numStyle)
	}

	_ = f.SetColWidth(sheet, "A", "A", 6)
	_ = f.SetColWidth(sheet, "B", "B", 34)
	_ = f.SetColWidth(sheet, "C", "C", 18)

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

type AggregateGroupItem struct {
	Group    string  `json:"group"`
	RowCount int     `json:"row_count"`
	Total    float64 `json:"total"`
	SharePct float64 `json:"share_pct"`
}

type AggregateReport struct {
	Sheet      string               `json:"sheet"`
	GroupCol   string               `json:"group_col"`
	ValueCol   string               `json:"value_col"`
	GroupCount int                  `json:"group_count"`
	TotalRows  int                  `json:"total_rows"`
	GrandTotal float64              `json:"grand_total"`
	Items      []AggregateGroupItem `json:"items"`
	SummaryTxt string               `json:"summary_text"`
}

// AggregateWorkbook produces a Pivot-style Group-By & Sum summary table plus a
// clean Excel workbook containing a live SUM formula on the grand total row.
func AggregateWorkbook(xlsxBytes []byte, sheetHint, groupColHint, valueColHint string) (AggregateReport, []byte, error) {
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return AggregateReport{}, nil, fmt.Errorf("sheetops: cannot open workbook for aggregate: %w", err)
	}
	defer f.Close()

	sh := pickSheet(f.GetSheetList(), sheetHint)
	if sh == "" {
		return AggregateReport{}, nil, fmt.Errorf("sheetops: workbook contains no sheets")
	}
	rows, err := f.GetRows(sh)
	if err != nil {
		return AggregateReport{}, nil, err
	}
	gIdx, gCol := detectNameColumn(rows, groupColHint)
	vIdx, vCol := detectValueColumn(rows, valueColHint, gIdx)
	gZero := gIdx - 1
	vZero := vIdx - 1

	type acc struct {
		label string
		count int
		sum   float64
	}
	groups := make(map[string]*acc)
	var grandTotal float64
	var totalRows int
	totalKeywords := defaultAuditRuleSet().TotalRowKeywords

	for rIdx := 1; rIdx < len(rows); rIdx++ {
		r := rows[rIdx]
		if gZero < 0 || gZero >= len(r) {
			continue
		}
		if rowMatchesKeywords(r, totalKeywords) {
			continue
		}
		lbl := strings.TrimSpace(r[gZero])
		if lbl == "" {
			continue
		}
		norm := normalizeHeader(lbl)
		entry, ok := groups[norm]
		if !ok {
			entry = &acc{label: lbl}
			groups[norm] = entry
		}
		entry.count++
		totalRows++
		if vZero >= 0 && vZero < len(r) {
			if num, okNum := parseLocaleFloat(strings.TrimSpace(r[vZero])); okNum {
				entry.sum += num
				grandTotal += num
			}
		}
	}

	items := make([]AggregateGroupItem, 0, len(groups))
	for _, entry := range groups {
		pct := 0.0
		if grandTotal != 0 {
			pct = math.Round((entry.sum/grandTotal)*10000) / 100
		}
		items = append(items, AggregateGroupItem{
			Group:    entry.label,
			RowCount: entry.count,
			Total:    math.Round(entry.sum*100) / 100,
			SharePct: pct,
		})
	}
	sort.Slice(items, func(i, j int) bool {
		if items[i].Total != items[j].Total {
			return items[i].Total > items[j].Total
		}
		return items[i].Group < items[j].Group
	})

	rep := AggregateReport{
		Sheet:      sh,
		GroupCol:   gCol,
		ValueCol:   vCol,
		GroupCount: len(items),
		TotalRows:  totalRows,
		GrandTotal: math.Round(grandTotal*100) / 100,
		Items:      items,
	}

	var sb strings.Builder
	sb.WriteString(fmt.Sprintf("TỔNG HỢP THEO NHÓM (%s!%s → %s)\n", sh, gCol, vCol))
	sb.WriteString(fmt.Sprintf("- Số nhóm: %d · Tổng dòng: %d · Tổng cộng: %.0f\n", rep.GroupCount, rep.TotalRows, rep.GrandTotal))
	limit := len(items)
	if limit > 15 {
		limit = 15
	}
	for i := 0; i < limit; i++ {
		it := items[i]
		sb.WriteString(fmt.Sprintf("%d. %s: %.0f (%d dòng, %.1f%%)\n", i+1, it.Group, it.Total, it.RowCount, it.SharePct))
	}
	rep.SummaryTxt = strings.TrimSpace(sb.String())

	// Build presentation-ready XLSX with live SUM formula
	out := excelize.NewFile()
	defer out.Close()
	const outSheet = "TongHopNhom"
	_ = out.SetSheetName(out.GetSheetName(0), outSheet)
	headerStyle, _ := out.NewStyle(&excelize.Style{
		Font: &excelize.Font{Bold: true},
		Fill: excelize.Fill{Type: "pattern", Color: []string{"F1F5F9"}, Pattern: 1},
	})
	numStyle, _ := out.NewStyle(&excelize.Style{NumFmt: 3})
	headers := []string{"STT", "Nhóm phân loại", "Số dòng", "Tổng cộng", "Tỷ trọng (%)"}
	for i, h := range headers {
		c, _ := excelize.CoordinatesToCellName(i+1, 1)
		_ = out.SetCellStr(outSheet, c, h)
		_ = out.SetCellStyle(outSheet, c, c, headerStyle)
	}
	for idx, it := range items {
		rNum := idx + 2
		_ = out.SetCellInt(outSheet, fmt.Sprintf("A%d", rNum), int64(idx+1))
		_ = out.SetCellStr(outSheet, fmt.Sprintf("B%d", rNum), it.Group)
		_ = out.SetCellInt(outSheet, fmt.Sprintf("C%d", rNum), int64(it.RowCount))
		_ = out.SetCellFloat(outSheet, fmt.Sprintf("D%d", rNum), it.Total, -1, 64)
		_ = out.SetCellStyle(outSheet, fmt.Sprintf("D%d", rNum), fmt.Sprintf("D%d", rNum), numStyle)
		_ = out.SetCellFloat(outSheet, fmt.Sprintf("E%d", rNum), it.SharePct, 2, 64)
	}
	if len(items) > 0 {
		totRow := len(items) + 2
		_ = out.SetCellStr(outSheet, fmt.Sprintf("B%d", totRow), "TỔNG CỘNG")
		_ = out.SetCellFormula(outSheet, fmt.Sprintf("C%d", totRow), fmt.Sprintf("SUM(C2:C%d)", totRow-1))
		_ = out.SetCellFormula(outSheet, fmt.Sprintf("D%d", totRow), fmt.Sprintf("SUM(D2:D%d)", totRow-1))
		_ = out.SetCellStyle(outSheet, fmt.Sprintf("D%d", totRow), fmt.Sprintf("D%d", totRow), numStyle)
	}
	_ = out.SetColWidth(outSheet, "B", "B", 34)
	_ = out.SetColWidth(outSheet, "D", "D", 18)
	buf, err := out.WriteToBuffer()
	if err != nil {
		return AggregateReport{}, nil, err
	}
	return rep, buf.Bytes(), nil
}
