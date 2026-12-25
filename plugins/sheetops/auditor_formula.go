package sheetops

import (
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"

	"github.com/xuri/excelize/v2"
)

var (
	subtotalRangeRe = regexp.MustCompile(`(?i)^=?\s*SUBTOTAL\(\s*(?:9|109)\s*,\s*([A-Z]+)(\d+)\s*:\s*([A-Z]+)(\d+)\s*\)$`)
	excelErrTokens  = []string{"#REF!", "#DIV/0!", "#VALUE!", "#NAME?", "#N/A", "#NUM!", "#NULL!"}
)

func auditFormulaCell(f *excelize.File, sheet, cellRef, formulaTrim, cachedTrim string, rows [][]string, rowNum, cIdx int, report *AuditReport) {
	if formulaTrim == "" {
		return
	}
	checkRangeGap(sheet, cellRef, formulaTrim, rows, rowNum, cIdx, report)

	if isExcelError(cachedTrim) {
		report.Findings = append(report.Findings, AuditFinding{
			Sheet:    sheet,
			Cell:     cellRef,
			Code:     "FORMULA_ERROR",
			Severity: SeverityError,
			Actual:   cachedTrim,
			Message:  fmt.Sprintf("Ô %s!%s đang báo lỗi công thức (%s).", sheet, cellRef, cachedTrim),
		})
		return
	}

	calcRaw, err := f.CalcCellValue(sheet, cellRef)
	if err != nil {
		if tok := findExcelErrorToken(err.Error()); tok != "" && cachedTrim == "" {
			report.Findings = append(report.Findings, AuditFinding{
				Sheet:    sheet,
				Cell:     cellRef,
				Code:     "FORMULA_ERROR",
				Severity: SeverityError,
				Actual:   tok,
				Message:  fmt.Sprintf("Công thức %s!%s (%s) tính ra lỗi %s.", sheet, cellRef, formulaTrim, tok),
			})
		}
		return
	}
	calcTrim := strings.TrimSpace(calcRaw)
	if isExcelError(calcTrim) {
		if cachedTrim == "" {
			report.Findings = append(report.Findings, AuditFinding{
				Sheet:    sheet,
				Cell:     cellRef,
				Code:     "FORMULA_ERROR",
				Severity: SeverityError,
				Actual:   calcTrim,
				Message:  fmt.Sprintf("Công thức %s!%s (%s) tính ra lỗi %s.", sheet, cellRef, formulaTrim, calcTrim),
			})
		}
		return
	}

	calcNum, okCalc := parseLocaleFloat(calcTrim)
	if !okCalc {
		return
	}
	if cachedTrim == "" && calcNum != 0 {
		report.Findings = append(report.Findings, AuditFinding{
			Sheet:    sheet,
			Cell:     cellRef,
			Code:     "UNCACHED_FORMULA_VALUE",
			Severity: SeverityWarning,
			Expected: calcTrim,
			Actual:   "",
			Message:  fmt.Sprintf("Ô %s!%s (%s) chưa lưu kết quả cache (giá trị đúng: %s), mở xem nhanh có thể bị trống.", sheet, cellRef, formulaTrim, calcTrim),
		})
		return
	}
	if cachedNum, okCached := parseLocaleFloat(cachedTrim); okCached {
		if math.Abs(cachedNum-calcNum) > 0.01 {
			report.Findings = append(report.Findings, AuditFinding{
				Sheet:    sheet,
				Cell:     cellRef,
				Code:     "FORMULA_VALUE_MISMATCH",
				Severity: SeverityError,
				Expected: calcTrim,
				Actual:   cachedTrim,
				Message:  fmt.Sprintf("Ô %s!%s (%s) hiển thị %s nhưng công thức tính ra %s.", sheet, cellRef, formulaTrim, cachedTrim, calcTrim),
			})
		}
	}
}

func checkRangeGap(sheet, cellRef, formulaTrim string, rows [][]string, rowNum, cIdx int, report *AuditReport) {
	m := sumRangeRe.FindStringSubmatch(formulaTrim)
	fnName := "SUM"
	if len(m) != 5 {
		m = subtotalRangeRe.FindStringSubmatch(formulaTrim)
		fnName = "SUBTOTAL(9,"
	}
	if len(m) != 5 || !strings.EqualFold(m[1], m[3]) {
		return
	}
	endRow, _ := strconv.Atoi(m[4])
	if endRow <= 0 || rowNum-endRow <= 1 {
		return
	}
	gap := countNonEmptyNumericBetween(rows, cIdx, endRow+1, rowNum-1)
	if gap <= 0 {
		return
	}
	expected := fmt.Sprintf("SUM(%s%s:%s%d)", m[1], m[2], m[3], rowNum-1)
	if fnName != "SUM" {
		expected = fmt.Sprintf("SUBTOTAL(9,%s%s:%s%d)", m[1], m[2], m[3], rowNum-1)
	}
	report.Findings = append(report.Findings, AuditFinding{
		Sheet:    sheet,
		Cell:     cellRef,
		Code:     "SUM_RANGE_GAP",
		Severity: SeverityError,
		Expected: expected,
		Actual:   formulaTrim,
		Message:  fmt.Sprintf("Công thức %s!%s (%s) bỏ sót %d dòng có số liệu ngay phía trên.", sheet, cellRef, formulaTrim, gap),
	})
}

func isExcelError(val string) bool {
	return findExcelErrorToken(val) != ""
}

func findExcelErrorToken(val string) string {
	upper := strings.ToUpper(strings.TrimSpace(val))
	for _, tok := range excelErrTokens {
		if strings.Contains(upper, tok) {
			return tok
		}
	}
	return ""
}

func resolveColumnIndex(rows [][]string, colLetter, headerQuery string) (int, string, bool) {
	if q := normalizeHeader(headerQuery); q != "" {
		limit := min(len(rows), 10)
		for r := 0; r < limit; r++ {
			for c, cell := range rows[r] {
				norm := normalizeHeader(cell)
				if norm == q || (len(q) >= 3 && strings.Contains(norm, q)) {
					colName, err := excelize.ColumnNumberToName(c + 1)
					if err == nil {
						return c + 1, colName, true
					}
				}
			}
		}
	}
	if col := strings.TrimSpace(colLetter); col != "" {
		idx, err := excelize.ColumnNameToNumber(col)
		if err == nil {
			return idx, strings.ToUpper(col), true
		}
	}
	return 0, "", false
}

func resolveHeaderColumnSet(rows [][]string, staticCols []string, headerQueries []string) map[string]bool {
	out := makeSet(staticCols)
	for _, q := range headerQueries {
		if _, colName, ok := resolveColumnIndex(rows, "", q); ok {
			out[strings.ToLower(colName)] = true
		}
	}
	return out
}

func FormatAuditSummary(rep AuditReport) string {
	if rep.OK && rep.WarningCount == 0 {
		return "File đạt chuẩn kiểm toán: 0 lỗi, 0 cảnh báo."
	}
	var b strings.Builder
	fmt.Fprintf(&b, "Kết quả rà soát file: %d lỗi cần sửa, %d cảnh báo.\n", rep.ErrorCount, rep.WarningCount)
	limit := min(len(rep.Findings), 12)
	for i := 0; i < limit; i++ {
		f := rep.Findings[i]
		fmt.Fprintf(&b, "- [%s] %s\n", f.Code, f.Message)
	}
	if len(rep.Findings) > limit {
		fmt.Fprintf(&b, "... và còn %d mục khác.", len(rep.Findings)-limit)
	}
	return strings.TrimSpace(b.String())
}

func normalizeHeader(s string) string {
	fields := strings.Fields(strings.ToLower(strings.TrimSpace(s)))
	return strings.Join(fields, " ")
}

func rowContainsFilter(row []string, filterLower string) bool {
	for _, cell := range row {
		if strings.Contains(strings.ToLower(strings.TrimSpace(cell)), filterLower) {
			return true
		}
	}
	return false
}

func rowHasPrimaryLabel(row []string) bool {
	limit := min(len(row), 3)
	for i := 0; i < limit; i++ {
		if len(strings.TrimSpace(row[i])) >= 2 {
			return true
		}
	}
	return false
}

func auditMissingRequiredCols(sheet string, rowNum int, row []string, reqColSet map[string]bool, report *AuditReport) {
	for colLower := range reqColSet {
		colIdx, err := excelize.ColumnNameToNumber(strings.ToUpper(colLower))
		if err != nil {
			continue
		}
		val := ""
		if colIdx-1 < len(row) {
			val = strings.TrimSpace(row[colIdx-1])
		}
		if val == "" {
			cellRef := fmt.Sprintf("%s%d", strings.ToUpper(colLower), rowNum)
			report.Findings = append(report.Findings, AuditFinding{
				Sheet:    sheet,
				Cell:     cellRef,
				Code:     "MISSING_REQUIRED_VALUE",
				Severity: SeverityWarning,
				Message:  fmt.Sprintf("Ô bắt buộc %s!%s đang để trống.", sheet, cellRef),
			})
		}
	}
}

func resolveEffectiveSheetFilter(allSheets []string, rawFilter string) string {
	filterLower := strings.ToLower(strings.TrimSpace(rawFilter))
	if filterLower == "" {
		return ""
	}
	for _, sheet := range allSheets {
		if strings.Contains(strings.ToLower(strings.TrimSpace(sheet)), filterLower) {
			return filterLower
		}
	}
	return ""
}

func makeSet(items []string) map[string]bool {
	out := make(map[string]bool, len(items))
	for _, s := range items {
		if k := strings.ToLower(strings.TrimSpace(s)); k != "" {
			out[k] = true
		}
	}
	return out
}

func rowMatchesKeywords(row []string, keywords []string) bool {
	if len(row) == 0 {
		return false
	}
	head := strings.ToLower(strings.TrimSpace(row[0]))
	if len(row) > 1 && head == "" {
		head = strings.ToLower(strings.TrimSpace(row[1]))
	}
	for _, kw := range keywords {
		if k := strings.ToLower(strings.TrimSpace(kw)); k != "" && strings.Contains(head, k) {
			return true
		}
	}
	return false
}

func countNonEmptyNumericBetween(rows [][]string, colIdx, startRow, endRow int) int {
	n := 0
	for r := startRow; r <= endRow && r-1 < len(rows); r++ {
		if colIdx < len(rows[r-1]) {
			if _, ok := parseLocaleFloat(rows[r-1][colIdx]); ok {
				n++
			}
		}
	}
	return n
}

func parseLocaleFloat(raw string) (float64, bool) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return 0, false
	}
	s = strings.ReplaceAll(s, " ", "")
	if strings.Count(s, ",") == 1 && strings.Count(s, ".") > 1 {
		s = strings.ReplaceAll(s, ".", "")
		s = strings.ReplaceAll(s, ",", ".")
	} else if strings.Count(s, ".") > 1 && strings.Count(s, ",") == 0 {
		s = strings.ReplaceAll(s, ".", "")
	} else if strings.Count(s, ",") > 0 && strings.Count(s, ".") == 0 {
		s = strings.ReplaceAll(s, ",", "")
	}
	v, err := strconv.ParseFloat(s, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
