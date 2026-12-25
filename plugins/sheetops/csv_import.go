package sheetops

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/xuri/excelize/v2"
)

// NormalizeTabularToXLSX converts .csv or .tsv payloads into an in-memory .xlsx
// workbook while preserving leading-zero identifiers (codes, phones, tax IDs).
// If the payload is already a ZIP/XLSX binary, it is returned untouched.
func NormalizeTabularToXLSX(raw []byte, filename string) ([]byte, bool, error) {
	if len(raw) == 0 {
		return raw, false, nil
	}
	lower := strings.ToLower(strings.TrimSpace(filename))
	isCSV := strings.HasSuffix(lower, ".csv") || strings.HasSuffix(lower, ".tsv")
	// PK\x03\x04 marks an existing .xlsx/.zip archive.
	if len(raw) >= 4 && raw[0] == 'P' && raw[1] == 'K' && raw[2] == 0x03 && raw[3] == 0x04 {
		return raw, false, nil
	}
	if !isCSV {
		return raw, false, nil
	}

	cleaned := bytes.TrimPrefix(raw, []byte{0xEF, 0xBB, 0xBF})
	if !utf8.Valid(cleaned) {
		return nil, false, fmt.Errorf("sheetops: tệp CSV không phải UTF-8 — vui lòng lưu lại dạng CSV UTF-8")
	}

	delim := detectCSVDelimiter(cleaned, strings.HasSuffix(lower, ".tsv"))
	r := csv.NewReader(bytes.NewReader(cleaned))
	r.Comma = delim
	r.LazyQuotes = true
	r.FieldsPerRecord = -1

	f := excelize.NewFile()
	defer f.Close()
	const sheetName = "Sheet1"
	textStyle, _ := f.NewStyle(&excelize.Style{NumFmt: 49})

	rowIdx := 1
	for {
		rec, err := r.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, false, fmt.Errorf("sheetops: lỗi đọc dòng %d tệp CSV: %w", rowIdx, err)
		}
		for cIdx, val := range rec {
			cell, _ := excelize.CoordinatesToCellName(cIdx+1, rowIdx)
			trimmed := strings.TrimSpace(val)
			if rowIdx > 1 && trimmed != "" && !looksLikeLeadingZeroCode(trimmed) {
				if num, ok := parseLocaleFloat(trimmed); ok {
					_ = f.SetCellFloat(sheetName, cell, num, -1, 64)
					continue
				}
			}
			if rowIdx > 1 && looksLikeLeadingZeroCode(trimmed) {
				_ = f.SetCellStyle(sheetName, cell, cell, textStyle)
			}
			_ = f.SetCellStr(sheetName, cell, val)
		}
		rowIdx++
	}

	buf, err := f.WriteToBuffer()
	if err != nil {
		return nil, false, err
	}
	return buf.Bytes(), true, nil
}

func detectCSVDelimiter(data []byte, isTSV bool) rune {
	if isTSV {
		return '\t'
	}
	firstLine := string(data)
	if idx := strings.IndexAny(firstLine, "\r\n"); idx >= 0 {
		firstLine = firstLine[:idx]
	}
	sc := strings.Count(firstLine, ";")
	cm := strings.Count(firstLine, ",")
	tb := strings.Count(firstLine, "\t")
	if tb > cm && tb >= sc {
		return '\t'
	}
	if sc > cm {
		return ';'
	}
	return ','
}

// ScanWorkbookHygiene runs lightweight office-focused checks that apply to any
// spreadsheet regardless of industry: duplicate keys and potential PII columns.
func ScanWorkbookHygiene(xlsxBytes []byte) []AuditFinding {
	f, err := excelize.OpenReader(bytes.NewReader(xlsxBytes))
	if err != nil {
		return nil
	}
	defer f.Close()

	piiKeywords := []string{"cccd", "cmnd", "căn cước", "số điện thoại", "sđt", "sdt", "số tài khoản", "stk", "mã số thuế"}
	findings := make([]AuditFinding, 0)

	for _, sheet := range f.GetSheetList() {
		rows, err := f.GetRows(sheet)
		if err != nil || len(rows) < 2 {
			continue
		}
		// 1. Warn on sensitive PII column headers
		for cIdx, h := range rows[0] {
			hl := strings.ToLower(strings.TrimSpace(h))
			if hl == "" {
				continue
			}
			for _, kw := range piiKeywords {
				if strings.Contains(hl, kw) {
					colName, _ := excelize.ColumnNumberToName(cIdx + 1)
					findings = append(findings, AuditFinding{
						Sheet:    sheet,
						Cell:     colName + "1",
						Code:     "PII_COLUMN_WARNING",
						Severity: SeverityWarning,
						Actual:   strings.TrimSpace(h),
						Message:  fmt.Sprintf("Cột '%s' có thể chứa dữ liệu nhạy cảm/cá nhân — cần cân nhắc che thông tin trước khi gửi ra ngoài.", strings.TrimSpace(h)),
					})
					break
				}
			}
		}

		// 2. Warn on duplicate non-empty values in the first identifier column
		keyIdx, keyCol := detectNameColumn(rows, "")
		keyZero := keyIdx - 1
		if keyZero < 0 {
			continue
		}
		seen := make(map[string]int)
		for rIdx := 1; rIdx < len(rows); rIdx++ {
			if keyZero >= len(rows[rIdx]) {
				continue
			}
			val := strings.TrimSpace(rows[rIdx][keyZero])
			if val == "" || rowMatchesKeywords(rows[rIdx], defaultAuditRuleSet().TotalRowKeywords) {
				continue
			}
			norm := strings.ToLower(val)
			if firstRow, dup := seen[norm]; dup {
				findings = append(findings, AuditFinding{
					Sheet:    sheet,
					Cell:     fmt.Sprintf("%s%d", keyCol, rIdx+1),
					Code:     "DUPLICATE_KEY",
					Severity: SeverityWarning,
					Actual:   val,
					Message:  fmt.Sprintf("Trùng giá trị '%s' với dòng %d ở cột %s — nên rà soát để tránh cộng trùng số liệu.", val, firstRow, keyCol),
				})
			} else {
				seen[norm] = rIdx + 1
			}
		}
		// 3. Warn on numeric values stored as text (silently skipped by SUM)
		for rIdx := 1; rIdx < len(rows); rIdx++ {
			for cIdx, rawVal := range rows[rIdx] {
				trimmed := strings.TrimSpace(rawVal)
				if trimmed == "" || looksLikeLeadingZeroCode(trimmed) {
					continue
				}
				if _, isNum := parseLocaleFloat(trimmed); !isNum {
					continue
				}
				colName, cerr := excelize.ColumnNumberToName(cIdx + 1)
				if cerr != nil {
					continue
				}
				cellRef := fmt.Sprintf("%s%d", colName, rIdx+1)
				if ct, terr := f.GetCellType(sheet, cellRef); terr == nil &&
					(ct == excelize.CellTypeSharedString || ct == excelize.CellTypeInlineString) {
					findings = append(findings, AuditFinding{
						Sheet:    sheet,
						Cell:     cellRef,
						Code:     "NUMBER_STORED_AS_TEXT",
						Severity: SeverityWarning,
						Actual:   trimmed,
						Message:  fmt.Sprintf("Ô %s!%s đang lưu số '%s' dưới dạng văn bản — hàm SUM có thể bỏ sót ô này.", sheet, cellRef, trimmed),
					})
				}
			}
		}
	}
	return findings
}
