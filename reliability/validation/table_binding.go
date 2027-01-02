package validation

import (
	"fmt"
	"math/big"
	"strings"
	"unicode"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/decimal"
	"github.com/luannt2002/eais/data/normalization"
)

type parsedTableRow struct {
	subject     string
	subjectFold string
	nums        []*big.Rat
}

type parsedTable struct {
	headerNums []*big.Rat
	rows       []parsedTableRow
}

var (
	minCrossRowNumber     = big.NewRat(10, 1)
	minHallucinatedRowNum = big.NewRat(1000, 1)
	nearRowRelTolerance   = big.NewRat(15, 100)
	contrastSeparators    = []string{" trong khi ", ", còn ", " còn ", " so với ", " vs "}
	discountCalcCues      = []string{"giam", "chiet khau", "sau giam", "tong cong", "thanh tien"}
)

func TableRowBinding(draft contracts.Draft, ev []contracts.Evidence) []contracts.Violation {
	if strings.TrimSpace(draft.Text) == "" || len(ev) == 0 {
		return nil
	}
	tables := extractEvidenceTables(ev)
	if len(tables) == 0 {
		return nil
	}
	var out []contracts.Violation
	seen := make(map[string]struct{})
	for _, seg := range splitAnswerSegments(draft.Text) {
		for _, tbl := range tables {
			clauses := []string{seg}
			if len(matchingRows(normalization.Fold(seg), tbl.rows)) > 1 {
				clauses = splitContrastClauses(seg)
			}
			for _, clause := range clauses {
				out = append(out, checkTableClause(clause, tbl, seen)...)
			}
		}
	}
	return out
}

func checkTableClause(seg string, tbl parsedTable, seen map[string]struct{}) []contracts.Violation {
	rawNums, _ := CountNumbers(seg)
	if len(rawNums) == 0 {
		return nil
	}
	segFold := normalization.Fold(seg)
	matched := matchingRows(segFold, tbl.rows)
	if len(matched) != 1 {
		return nil
	}
	row := tbl.rows[matched[0]]
	hasCalcContext := hasDiscountCalcCue(segFold) && clauseCitesRowNumber(rawNums, row.nums)
	var out []contracts.Violation
	for _, raw := range rawNums {
		nr, ok := decimal.Parse(raw)
		if !ok || (nr.Cmp(minCrossRowNumber) < 0 && !isSmallUnitNumber(seg, raw)) {
			continue
		}
		if hasRat(row.nums, nr) || hasRat(tbl.headerNums, nr) {
			continue
		}
		if hasCalcContext && isSmallUnitNumber(seg, raw) {
			continue
		}
		if owner, found := findOwnerInOtherRows(tbl.rows, matched[0], nr); found {
			if markSeen(seen, row.subjectFold+"|"+raw) {
				out = append(out, contracts.Violation{
					Validator: "table_row_binding",
					Code:      "CROSS_ROW_NUMBER_MISMATCH",
					Severity:  contracts.SeverityS1,
					Detail:    fmt.Sprintf("chủ thể %s đi kèm số %s nhưng số này thuộc dòng %s trong bảng", contracts.Quote(row.subject), raw, contracts.Quote(owner)),
				})
			}
		} else if !hasCalcContext {
			if expected, near := findNearRowNumber(row.nums, nr); near && markSeen(seen, row.subjectFold+"|"+raw) {
				out = append(out, contracts.Violation{
					Validator: "table_row_binding",
					Code:      "ROW_NUMBER_HALLUCINATION",
					Severity:  contracts.SeverityS1,
					Detail:    fmt.Sprintf("chủ thể %s đi kèm số %s sai lệch so với số đúng %s trên cùng dòng bảng", contracts.Quote(row.subject), raw, expected.FloatString(0)),
				})
			}
		}
	}
	return out
}

func markSeen(seen map[string]struct{}, key string) bool {
	if _, dup := seen[key]; dup {
		return false
	}
	seen[key] = struct{}{}
	return true
}

func splitContrastClauses(seg string) []string {
	parts := []string{seg}
	for _, sep := range contrastSeparators {
		next := make([]string, 0, len(parts))
		for _, p := range parts {
			low := strings.ToLower(p)
			for {
				idx := strings.Index(low, sep)
				if idx < 0 {
					if trimmed := strings.TrimSpace(p); trimmed != "" {
						next = append(next, trimmed)
					}
					break
				}
				if left := strings.TrimSpace(p[:idx]); left != "" {
					next = append(next, left)
				}
				p, low = p[idx+len(sep):], low[idx+len(sep):]
			}
		}
		parts = next
	}
	return parts
}

func isSmallUnitNumber(seg, raw string) bool {
	idx := strings.Index(seg, raw)
	if idx < 0 {
		return false
	}
	after := strings.TrimLeft(seg[idx+len(raw):], " \t")
	if strings.HasPrefix(after, "%") {
		return true
	}
	foldAfter := normalization.Fold(after)
	for _, unit := range []string{"trieu", "tr ", "ty ", "cu ", "phan tram"} {
		if strings.HasPrefix(foldAfter, unit) {
			return true
		}
	}
	return false
}

func hasDiscountCalcCue(segFold string) bool {
	for _, cue := range discountCalcCues {
		if strings.Contains(segFold, cue) {
			return true
		}
	}
	return false
}

func clauseCitesRowNumber(rawNums []string, rowNums []*big.Rat) bool {
	for _, raw := range rawNums {
		if nr, ok := decimal.Parse(raw); ok && nr.Cmp(minHallucinatedRowNum) >= 0 && hasRat(rowNums, nr) {
			return true
		}
	}
	return false
}

func extractEvidenceTables(ev []contracts.Evidence) []parsedTable {
	var tables []parsedTable
	for _, e := range ev {
		var cur []parsedTableRow
		var curHeaderNums []*big.Rat
		flush := func() {
			if len(cur) >= 2 {
				tables = append(tables, parsedTable{headerNums: curHeaderNums, rows: cur})
			}
			cur, curHeaderNums = nil, nil
		}
		headerSkipped := false
		for _, line := range strings.Split(e.Text, "\n") {
			trimmed := strings.TrimSpace(line)
			if !strings.HasPrefix(trimmed, "|") || strings.Count(trimmed, "|") < 2 {
				flush()
				headerSkipped = false
				continue
			}
			cells := splitMarkdownCells(trimmed)
			if len(cells) < 2 {
				continue
			}
			if isMarkdownSeparator(cells) {
				headerSkipped = true
				continue
			}
			if !headerSkipped && len(cur) == 0 {
				curHeaderNums = parseRowNumbers(cells, 0)
				headerSkipped = true
				continue
			}
			subj, subjIdx := pickRowSubject(cells)
			if subj == "" {
				continue
			}
			if rowNums := parseRowNumbers(cells, subjIdx); len(rowNums) > 0 {
				cur = append(cur, parsedTableRow{subject: subj, subjectFold: normalization.Fold(subj), nums: rowNums})
			}
		}
		flush()
	}
	return tables
}

func splitMarkdownCells(line string) []string {
	parts := strings.Split(strings.Trim(strings.TrimSpace(line), "|"), "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func isMarkdownSeparator(cells []string) bool {
	for _, c := range cells {
		if strings.Trim(strings.TrimSpace(c), ":-") != "" {
			return false
		}
	}
	return true
}

func pickRowSubject(cells []string) (string, int) {
	for i := 0; i < len(cells) && i < 2; i++ {
		c := strings.TrimSpace(cells[i])
		runes := []rune(c)
		if !containsLetter(c) {
			continue
		}
		if len(runes) >= 4 || (len(runes) >= 3 && containsDigit(c)) {
			return c, i
		}
	}
	return "", -1
}

func containsLetter(s string) bool {
	for _, r := range s {
		if unicode.IsLetter(r) {
			return true
		}
	}
	return false
}

func containsDigit(s string) bool {
	for _, r := range s {
		if unicode.IsDigit(r) {
			return true
		}
	}
	return false
}

func parseRowNumbers(cells []string, startIdx int) []*big.Rat {
	var out []*big.Rat
	for i := max(0, startIdx); i < len(cells); i++ {
		nums, _ := CountNumbers(cells[i])
		for _, n := range nums {
			if r, ok := decimal.Parse(n); ok {
				out = append(out, r)
			}
		}
	}
	return out
}

func splitAnswerSegments(text string) []string {
	var out []string
	for _, line := range strings.Split(text, "\n") {
		for _, part := range strings.Split(line, ";") {
			if s := strings.TrimSpace(part); s != "" {
				out = append(out, s)
			}
		}
	}
	return out
}

func matchingRows(segFold string, rows []parsedTableRow) []int {
	var idx []int
	for i, r := range rows {
		if r.subjectFold != "" && strings.Contains(segFold, r.subjectFold) {
			idx = append(idx, i)
		}
	}
	return idx
}

func hasRat(list []*big.Rat, target *big.Rat) bool {
	for _, r := range list {
		if r.Cmp(target) == 0 {
			return true
		}
	}
	return false
}

func findOwnerInOtherRows(rows []parsedTableRow, selfIdx int, target *big.Rat) (string, bool) {
	for i, r := range rows {
		if i != selfIdx && hasRat(r.nums, target) {
			return r.subject, true
		}
	}
	return "", false
}

func findNearRowNumber(nums []*big.Rat, target *big.Rat) (*big.Rat, bool) {
	if target.Cmp(minHallucinatedRowNum) < 0 {
		return nil, false
	}
	for _, r := range nums {
		if r.Cmp(minHallucinatedRowNum) < 0 {
			continue
		}
		diff := new(big.Rat).Abs(new(big.Rat).Sub(target, r))
		ratio := new(big.Rat).Quo(diff, r)
		if ratio.Sign() > 0 && ratio.Cmp(nearRowRelTolerance) <= 0 {
			return r, true
		}
	}
	return nil, false
}
