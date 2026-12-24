package sheetops

import (
	"bytes"
	"fmt"
	"math"
	"strings"

	"github.com/xuri/excelize/v2"
)

func ParseWorkbookLines(xlsxBytes []byte, sheet, nameCol, valCol string, startRow int) (ParsedWorkbookLines, error) {
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return ParsedWorkbookLines{}, fmt.Errorf("sheetops: cannot open workbook: %w", err)
	}
	defer f.Close()

	sheets := f.GetSheetList()
	if len(sheets) == 0 {
		return ParsedWorkbookLines{}, fmt.Errorf("sheetops: workbook has no sheets")
	}
	targetSheet := strings.TrimSpace(sheet)
	if targetSheet == "" {
		targetSheet = sheets[0]
	} else if idx, _ := f.GetSheetIndex(targetSheet); idx < 0 {
		filterLower := strings.ToLower(targetSheet)
		targetSheet = sheets[0]
		for _, s := range sheets {
			if strings.Contains(strings.ToLower(strings.TrimSpace(s)), filterLower) {
				targetSheet = s
				break
			}
		}
	}
	rows, err := f.GetRows(targetSheet)
	if err != nil {
		return ParsedWorkbookLines{}, fmt.Errorf("sheetops: cannot read sheet %q: %w", targetSheet, err)
	}

	nameIdx, nameColName := detectNameColumn(rows, nameCol)
	valIdx, valColName := detectValueColumn(rows, valCol, nameIdx)
	if valIdx <= 0 {
		return ParsedWorkbookLines{}, fmt.Errorf("sheetops: could not detect numeric value column on sheet %q", targetSheet)
	}
	if startRow <= 0 {
		startRow = 2
	}

	defaultKeywords := []string{"tổng", "cộng", "tong", "cong", "total", "subtotal"}
	lines := make([]BalanceLine, 0, len(rows))
	var totalSum int64
	for r := startRow - 1; r < len(rows); r++ {
		row := rows[r]
		if rowMatchesKeywords(row, defaultKeywords) {
			continue
		}
		if valIdx-1 >= len(row) {
			continue
		}
		cellRef := fmt.Sprintf("%s%d", valColName, r+1)
		if formula, _ := f.GetCellFormula(targetSheet, cellRef); sumRangeRe.MatchString(strings.TrimSpace(formula)) || subtotalRangeRe.MatchString(strings.TrimSpace(formula)) {
			continue
		}
		rawVal := strings.TrimSpace(row[valIdx-1])
		if rawVal == "" {
			if calc, cerr := f.CalcCellValue(targetSheet, cellRef); cerr == nil {
				rawVal = strings.TrimSpace(calc)
			}
		}
		num, ok := parseLocaleFloat(rawVal)
		if !ok {
			continue
		}
		name := fmt.Sprintf("Row %d", r+1)
		if nameIdx > 0 && nameIdx-1 < len(row) {
			if t := strings.TrimSpace(row[nameIdx-1]); t != "" {
				name = t
			}
		}
		rounded := int64(math.Round(num))
		totalSum += rounded
		lines = append(lines, BalanceLine{
			ID:       fmt.Sprintf("r%d", r+1),
			Name:     name,
			Current:  rounded,
			Locked:   false,
			MinValue: 0,
			CellRef:  cellRef,
		})
	}
	if len(lines) == 0 {
		return ParsedWorkbookLines{}, fmt.Errorf("sheetops: no numeric data rows found on sheet %q", targetSheet)
	}
	return ParsedWorkbookLines{
		Sheets:   sheets,
		Sheet:    targetSheet,
		NameCol:  nameColName,
		ValueCol: valColName,
		StartRow: startRow,
		TotalSum: totalSum,
		Lines:    lines,
	}, nil
}

func PatchWorkbookCells(xlsxBytes []byte, sheet string, patches map[string]int64) ([]byte, error) {
	if len(patches) == 0 {
		return nil, fmt.Errorf("sheetops: patches must not be empty")
	}
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return nil, fmt.Errorf("sheetops: cannot open workbook for patching: %w", err)
	}
	defer f.Close()

	targetSheet := strings.TrimSpace(sheet)
	if targetSheet == "" {
		sheets := f.GetSheetList()
		if len(sheets) == 0 {
			return nil, fmt.Errorf("sheetops: workbook has no sheets")
		}
		targetSheet = sheets[0]
	}
	for cellRef, val := range patches {
		ref := strings.ToUpper(strings.TrimSpace(cellRef))
		if ref == "" {
			continue
		}
		if err := f.SetCellInt(targetSheet, ref, val); err != nil {
			return nil, fmt.Errorf("sheetops: cannot patch cell %s!%s: %w", targetSheet, ref, err)
		}
	}
	var out bytes.Buffer
	if err := f.Write(&out); err != nil {
		return nil, fmt.Errorf("sheetops: cannot write patched workbook: %w", err)
	}
	return out.Bytes(), nil
}

func detectNameColumn(rows [][]string, explicit string) (int, string) {
	if idx, col, ok := resolveColumnIndex(rows, explicit, explicit); ok {
		return idx, col
	}
	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	bestCol, bestScore := 1, -1
	for c := 0; c < maxCols; c++ {
		score := 0
		for r := 1; r < len(rows) && r < 40; r++ {
			if c >= len(rows[r]) {
				continue
			}
			v := strings.TrimSpace(rows[r][c])
			if v == "" {
				continue
			}
			if _, ok := parseLocaleFloat(v); !ok && len(v) >= 3 {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestCol = c + 1
		}
	}
	colName, _ := excelize.ColumnNumberToName(bestCol)
	return bestCol, colName
}

func detectValueColumn(rows [][]string, explicit string, nameIdx int) (int, string) {
	if idx, col, ok := resolveColumnIndex(rows, explicit, explicit); ok {
		return idx, col
	}
	maxCols := 0
	for _, r := range rows {
		if len(r) > maxCols {
			maxCols = len(r)
		}
	}
	bestCol, bestScore := 0, 0
	for c := 0; c < maxCols; c++ {
		if c+1 == nameIdx {
			continue
		}
		score := 0
		for r := 1; r < len(rows) && r < 40; r++ {
			if c >= len(rows[r]) {
				continue
			}
			if num, ok := parseLocaleFloat(rows[r][c]); ok && math.Abs(num) >= 100 {
				score++
			}
		}
		if score > bestScore {
			bestScore = score
			bestCol = c + 1
		}
	}
	if bestCol == 0 {
		return 0, ""
	}
	colName, _ := excelize.ColumnNumberToName(bestCol)
	return bestCol, colName
}
