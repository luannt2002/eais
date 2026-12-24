package sheetops

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

var (
	externalLinkRe = regexp.MustCompile(`\[\d+\]`)
	sciNotationRe  = regexp.MustCompile(`(?i)^\d+(?:\.\d+)?e\+\d+$`)
	sumRangeRe     = regexp.MustCompile(`(?i)^=?\s*SUM\(\s*([A-Z]+)(\d+)\s*:\s*([A-Z]+)(\d+)\s*\)$`)
)

func AuditWorkbook(primaryBytes []byte, secondaryBytes []byte, rules AuditRuleSet) (AuditReport, error) {
	rules = mergeDefaultRules(rules)
	sum := sha256.Sum256(primaryBytes)
	report := AuditReport{
		FileSHA256: hex.EncodeToString(sum[:]),
		Findings:   make([]AuditFinding, 0),
	}

	f, err := excelize.OpenReader(bytes.NewReader(primaryBytes))
	if err != nil {
		return AuditReport{}, fmt.Errorf("sheetops: cannot open workbook: %w", err)
	}
	defer f.Close()

	noNegSet := makeSet(rules.NoNegativeSheets)
	summarySet := makeSet(rules.SummarySheets)
	allSheets := f.GetSheetList()
	report.TotalSheets = len(allSheets)
	sheetFilterLower := resolveEffectiveSheetFilter(allSheets, rules.SheetFilter)

	for _, sheet := range allSheets {
		sheetLower := strings.ToLower(strings.TrimSpace(sheet))
		isSummarySheet := summarySet[sheetLower]
		if sheetFilterLower != "" && !strings.Contains(sheetLower, sheetFilterLower) && !isSummarySheet {
			continue
		}
		rows, rerr := f.GetRows(sheet)
		if rerr != nil {
			continue
		}
		report.ScannedSheets = append(report.ScannedSheets, sheet)
		textColSet := resolveHeaderColumnSet(rows, rules.TextCodeCols, rules.TextCodeHeaders)
		reqColSet := resolveHeaderColumnSet(rows, nil, rules.RequiredHeaders)
		checkNoNeg := noNegSet[sheetLower]
		for rIdx, row := range rows {
			if sheetFilterLower != "" && isSummarySheet && !rowContainsFilter(row, sheetFilterLower) {
				continue
			}
			rowNum := rIdx + 1
			isTotalRow := rowMatchesKeywords(row, rules.TotalRowKeywords)
			if len(reqColSet) > 0 && rowNum > 1 && !isTotalRow && rowHasPrimaryLabel(row) {
				auditMissingRequiredCols(sheet, rowNum, row, reqColSet, &report)
			}
			for cIdx, val := range row {
				colName, cerr := excelize.ColumnNumberToName(cIdx + 1)
				if cerr != nil {
					continue
				}
				cellRef := fmt.Sprintf("%s%d", colName, rowNum)
				trimmed := strings.TrimSpace(val)
				formula, _ := f.GetCellFormula(sheet, cellRef)
				formulaTrim := strings.TrimSpace(formula)

				if formulaTrim != "" && externalLinkRe.MatchString(formulaTrim) {
					report.Findings = append(report.Findings, AuditFinding{
						Sheet:    sheet,
						Cell:     cellRef,
						Code:     "EXTERNAL_LINK",
						Severity: SeverityError,
						Actual:   formulaTrim,
						Message:  fmt.Sprintf("Ô %s!%s dính liên kết ngoài (%s), dễ sai tổng khi mở máy khác.", sheet, cellRef, formulaTrim),
					})
				}

				if sciNotationRe.MatchString(trimmed) {
					report.Findings = append(report.Findings, AuditFinding{
						Sheet:    sheet,
						Cell:     cellRef,
						Code:     "SCIENTIFIC_NOTATION_CORRUPTION",
						Severity: SeverityError,
						Actual:   trimmed,
						Message:  fmt.Sprintf("Ô %s!%s bị đổi sang dạng khoa học (%s), cần định dạng Text để giữ nguyên mã/số tài khoản.", sheet, cellRef, trimmed),
					})
				}

				if textColSet[strings.ToLower(colName)] && trimmed != "" && !sciNotationRe.MatchString(trimmed) {
					if ct, terr := f.GetCellType(sheet, cellRef); terr == nil && ct == excelize.CellTypeUnset {
						if _, nerr := strconv.ParseFloat(trimmed, 64); nerr == nil {
							report.Findings = append(report.Findings, AuditFinding{
								Sheet:    sheet,
								Cell:     cellRef,
								Code:     "NUMERIC_CODE_COLUMN",
								Severity: SeverityWarning,
								Actual:   trimmed,
								Message:  fmt.Sprintf("Cột mã %s!%s đang ở kiểu số (%s), dễ mất số 0 đầu khi đối chiếu.", sheet, cellRef, trimmed),
							})
						}
					}
				}

				if checkNoNeg && trimmed != "" {
					if num, ok := parseLocaleFloat(trimmed); ok && num < 0 {
						report.Findings = append(report.Findings, AuditFinding{
							Sheet:    sheet,
							Cell:     cellRef,
							Code:     "NEGATIVE_VALUE",
							Severity: SeverityError,
							Actual:   trimmed,
							Message:  fmt.Sprintf("Ô %s!%s mang giá trị âm (%s) trên sheet cấm số âm.", sheet, cellRef, trimmed),
						})
					}
				}

				if isTotalRow && cIdx > 0 && trimmed != "" {
					if _, ok := parseLocaleFloat(trimmed); ok && formulaTrim == "" {
						report.Findings = append(report.Findings, AuditFinding{
							Sheet:    sheet,
							Cell:     cellRef,
							Code:     "HARDCODED_TOTAL",
							Severity: SeverityError,
							Actual:   trimmed,
							Message:  fmt.Sprintf("Dòng tổng %s!%s đang gõ cứng số (%s) thay vì dùng công thức SUM.", sheet, cellRef, trimmed),
						})
					}
				}

				if formulaTrim != "" {
					auditFormulaCell(f, sheet, cellRef, formulaTrim, trimmed, rows, rowNum, cIdx, &report)
				}
			}
		}
	}

	auditForeignKeys(f, rules.ForeignKeyRules, &report)
	auditThresholds(f, rules.ThresholdRules, &report)
	if len(secondaryBytes) > 0 && rules.CrossFileSumSheet != "" && rules.CrossFileSumCell != "" {
		auditCrossFileTotal(f, secondaryBytes, rules.CrossFileSumSheet, rules.CrossFileSumCell, &report)
	}

	for _, item := range report.Findings {
		if item.Severity == SeverityError {
			report.ErrorCount++
		} else {
			report.WarningCount++
		}
	}
	report.OK = report.ErrorCount == 0
	report.SummaryText = FormatAuditSummary(report)
	return report, nil
}

func auditForeignKeys(f *excelize.File, rules []ForeignKeyRule, report *AuditReport) {
	for _, rule := range rules {
		toRows, err := f.GetRows(rule.ToSheet)
		if err != nil {
			continue
		}
		toIdx, toColName, okTo := resolveColumnIndex(toRows, rule.ToCol, rule.ToHeader)
		if !okTo {
			continue
		}
		fromRows, err := f.GetRows(rule.FromSheet)
		if err != nil {
			continue
		}
		fromIdx, fromColName, okFrom := resolveColumnIndex(fromRows, rule.FromCol, rule.FromHeader)
		if !okFrom {
			continue
		}
		validKeys := make(map[string]struct{}, len(toRows))
		start := max(rule.StartRow, 2)
		for r := start - 1; r < len(toRows); r++ {
			if toIdx-1 < len(toRows[r]) {
				if k := strings.TrimSpace(toRows[r][toIdx-1]); k != "" {
					validKeys[k] = struct{}{}
				}
			}
		}
		for r := start - 1; r < len(fromRows); r++ {
			if fromIdx-1 >= len(fromRows[r]) {
				continue
			}
			val := strings.TrimSpace(fromRows[r][fromIdx-1])
			if val == "" {
				continue
			}
			if _, ok := validKeys[val]; !ok {
				cellRef := fmt.Sprintf("%s%d", fromColName, r+1)
				report.Findings = append(report.Findings, AuditFinding{
					Sheet:    rule.FromSheet,
					Cell:     cellRef,
					Code:     "CROSS_SHEET_FK_MISSING",
					Severity: SeverityError,
					Actual:   val,
					Expected: fmt.Sprintf("exist in %s!%s", rule.ToSheet, toColName),
					Message:  fmt.Sprintf("Mã %q tại %s!%s không tồn tại trên sheet %s cột %s.", val, rule.FromSheet, cellRef, rule.ToSheet, toColName),
				})
			}
		}
	}
}

func auditThresholds(f *excelize.File, rules []ThresholdRule, report *AuditReport) {
	for _, rule := range rules {
		rows, err := f.GetRows(rule.Sheet)
		if err != nil {
			continue
		}
		colIdx, colName, okCol := resolveColumnIndex(rows, rule.Col, rule.ColHeader)
		if !okCol {
			continue
		}
		start := max(rule.StartRow, 2)
		for r := start - 1; r < len(rows); r++ {
			if colIdx-1 >= len(rows[r]) {
				continue
			}
			raw := strings.TrimSpace(rows[r][colIdx-1])
			num, ok := parseLocaleFloat(raw)
			if ok && num > rule.MaxValue {
				cellRef := fmt.Sprintf("%s%d", colName, r+1)
				report.Findings = append(report.Findings, AuditFinding{
					Sheet:    rule.Sheet,
					Cell:     cellRef,
					Code:     "THRESHOLD_EXCEEDED",
					Severity: SeverityError,
					Actual:   raw,
					Expected: fmt.Sprintf("<= %.2f", rule.MaxValue),
					Message:  fmt.Sprintf("Ô %s!%s vượt ngưỡng tối đa (%.2f > %.2f).", rule.Sheet, cellRef, num, rule.MaxValue),
				})
			}
		}
	}
}

func auditCrossFileTotal(primary *excelize.File, secondaryBytes []byte, sheet, cell string, report *AuditReport) {
	sec, err := excelize.OpenReader(bytes.NewReader(secondaryBytes))
	if err != nil {
		report.Findings = append(report.Findings, AuditFinding{
			Sheet:    sheet,
			Cell:     cell,
			Code:     "SECONDARY_OPEN_ERROR",
			Severity: SeverityError,
			Message:  "Không đọc được file đối chiếu thứ hai.",
		})
		return
	}
	defer sec.Close()
	v1, _ := primary.GetCellValue(sheet, cell)
	if strings.TrimSpace(v1) == "" {
		v1, _ = primary.CalcCellValue(sheet, cell)
	}
	v2, _ := sec.GetCellValue(sheet, cell)
	if strings.TrimSpace(v2) == "" {
		v2, _ = sec.CalcCellValue(sheet, cell)
	}
	n1, ok1 := parseLocaleFloat(v1)
	n2, ok2 := parseLocaleFloat(v2)
	if !ok1 || !ok2 || n1 != n2 {
		report.Findings = append(report.Findings, AuditFinding{
			Sheet:    sheet,
			Cell:     cell,
			Code:     "CROSS_FILE_MISMATCH",
			Severity: SeverityError,
			Expected: strings.TrimSpace(v1),
			Actual:   strings.TrimSpace(v2),
			Message:  fmt.Sprintf("Lệch số đối chiếu tại %s!%s giữa 2 file (%s vs %s).", sheet, cell, strings.TrimSpace(v1), strings.TrimSpace(v2)),
		})
	}
}
