package sheetops

import (
	"bytes"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

var externalPrefixRe = regexp.MustCompile(`\[\d+\]`)

type AutoFixChange struct {
	Sheet  string `json:"sheet"`
	Cell   string `json:"cell"`
	Action string `json:"action"`
	Before string `json:"before"`
	After  string `json:"after"`
}

func AutoFixWorkbook(xlsxBytes []byte, rules AuditRuleSet) ([]byte, []AutoFixChange, error) {
	rules = mergeDefaultRules(rules)
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return nil, nil, fmt.Errorf("sheetops: cannot open workbook for autofix: %w", err)
	}
	defer f.Close()

	textStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 49})
	changes := make([]AutoFixChange, 0)
	allSheets := f.GetSheetList()
	sheetFilterLower := resolveEffectiveSheetFilter(allSheets, rules.SheetFilter)
	summarySet := makeSet(rules.SummarySheets)

	for _, sheet := range allSheets {
		sheetLower := strings.ToLower(strings.TrimSpace(sheet))
		if sheetFilterLower != "" && !strings.Contains(sheetLower, sheetFilterLower) && !summarySet[sheetLower] {
			continue
		}
		rows, rerr := f.GetRows(sheet)
		if rerr != nil {
			continue
		}
		textColSet := resolveHeaderColumnSet(rows, rules.TextCodeCols, rules.TextCodeHeaders)
		for rIdx, row := range rows {
			rowNum := rIdx + 1
			for cIdx, val := range row {
				colName, cerr := excelize.ColumnNumberToName(cIdx + 1)
				if cerr != nil {
					continue
				}
				cellRef := fmt.Sprintf("%s%d", colName, rowNum)
				formula, _ := f.GetCellFormula(sheet, cellRef)
				formulaTrim := strings.TrimSpace(formula)
				if formulaTrim != "" && externalPrefixRe.MatchString(formulaTrim) {
					fixedFormula := externalPrefixRe.ReplaceAllString(formulaTrim, "")
					if f.SetCellFormula(sheet, cellRef, fixedFormula) == nil {
						changes = append(changes, AutoFixChange{
							Sheet:  sheet,
							Cell:   cellRef,
							Action: "STRIP_EXTERNAL_LINK",
							Before: formulaTrim,
							After:  fixedFormula,
						})
						formulaTrim = fixedFormula
					}
				}
				if formulaTrim != "" {
					if fixedSum, changed := expandSumRangeGap(formulaTrim, rows, rowNum, cIdx); changed {
						if f.SetCellFormula(sheet, cellRef, fixedSum) == nil {
							changes = append(changes, AutoFixChange{
								Sheet:  sheet,
								Cell:   cellRef,
								Action: "EXPAND_SUM_RANGE",
								Before: formulaTrim,
								After:  fixedSum,
							})
						}
					}
				}
				if rowNum > 1 && textColSet[strings.ToLower(colName)] && strings.TrimSpace(val) != "" {
					if ct, terr := f.GetCellType(sheet, cellRef); terr == nil && ct == excelize.CellTypeUnset {
						_ = f.SetCellStyle(sheet, cellRef, cellRef, textStyle)
						_ = f.SetCellStr(sheet, cellRef, strings.TrimSpace(val))
						changes = append(changes, AutoFixChange{
							Sheet:  sheet,
							Cell:   cellRef,
							Action: "ENFORCE_TEXT_FORMAT",
							Before: val,
							After:  strings.TrimSpace(val),
						})
					}
				}
			}
		}
	}

	for _, rule := range rules.ThresholdRules {
		if rule.ScaleDivisor <= 0 {
			continue
		}
		rows, err := f.GetRows(rule.Sheet)
		if err != nil {
			continue
		}
		colIdx, colName, ok := resolveColumnIndex(rows, rule.Col, rule.ColHeader)
		if !ok {
			continue
		}
		pairedIdx, pairedCol, hasPaired := 0, "", false
		if strings.TrimSpace(rule.PairedColHeader) != "" {
			pairedIdx, pairedCol, hasPaired = resolveColumnIndex(rows, "", rule.PairedColHeader)
		}
		start := max(rule.StartRow, 2)
		for r := start - 1; r < len(rows); r++ {
			if colIdx-1 >= len(rows[r]) {
				continue
			}
			num, okNum := parseLocaleFloat(rows[r][colIdx-1])
			if !okNum || num <= rule.MaxValue {
				continue
			}
			cellRef := fmt.Sprintf("%s%d", colName, r+1)
			newVal := math.Round((num/rule.ScaleDivisor)*100) / 100
			if f.SetCellValue(rule.Sheet, cellRef, newVal) == nil {
				changes = append(changes, AutoFixChange{
					Sheet:  rule.Sheet,
					Cell:   cellRef,
					Action: "SCALE_THRESHOLD_VALUE",
					Before: fmt.Sprintf("%.2f", num),
					After:  fmt.Sprintf("%.2f", newVal),
				})
			}
			if hasPaired && pairedIdx-1 < len(rows[r]) {
				if pNum, okP := parseLocaleFloat(rows[r][pairedIdx-1]); okP && pNum > 0 {
					pRef := fmt.Sprintf("%s%d", pairedCol, r+1)
					newP := math.Round(pNum * rule.ScaleDivisor)
					if f.SetCellValue(rule.Sheet, pRef, newP) == nil {
						changes = append(changes, AutoFixChange{
							Sheet:  rule.Sheet,
							Cell:   pRef,
							Action: "SCALE_PAIRED_VALUE",
							Before: fmt.Sprintf("%.0f", pNum),
							After:  fmt.Sprintf("%.0f", newP),
						})
					}
				}
			}
		}
	}

	var out bytes.Buffer
	if err := f.Write(&out); err != nil {
		return nil, nil, fmt.Errorf("sheetops: cannot serialize autofixed workbook: %w", err)
	}
	return out.Bytes(), changes, nil
}

func expandSumRangeGap(formulaTrim string, rows [][]string, rowNum, cIdx int) (string, bool) {
	m := sumRangeRe.FindStringSubmatch(formulaTrim)
	isSubtotal := false
	if len(m) != 5 {
		m = subtotalRangeRe.FindStringSubmatch(formulaTrim)
		isSubtotal = true
	}
	if len(m) != 5 || !strings.EqualFold(m[1], m[3]) {
		return "", false
	}
	endRow, _ := strconv.Atoi(m[4])
	if endRow <= 0 || rowNum-endRow <= 1 {
		return "", false
	}
	if countNonEmptyNumericBetween(rows, cIdx, endRow+1, rowNum-1) <= 0 {
		return "", false
	}
	if isSubtotal {
		return fmt.Sprintf("SUBTOTAL(9,%s%s:%s%d)", m[1], m[2], m[3], rowNum-1), true
	}
	return fmt.Sprintf("SUM(%s%s:%s%d)", m[1], m[2], m[3], rowNum-1), true
}
