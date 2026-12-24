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

var minCrossRowNumber = big.NewRat(10, 1)

func TableRowBinding(draft contracts.Draft, ev []contracts.Evidence) []contracts.Violation {
	if strings.TrimSpace(draft.Text) == "" || len(ev) == 0 {
		return nil
	}
	tables := extractEvidenceTables(ev)
	if len(tables) == 0 {
		return nil
	}
	segments := splitAnswerSegments(draft.Text)
	var out []contracts.Violation
	seen := make(map[string]struct{})
	for _, seg := range segments {
		segFold := normalization.Fold(seg)
		rawNums, _ := CountNumbers(seg)
		if len(rawNums) == 0 {
			continue
		}
		for _, tbl := range tables {
			matched := matchingRows(segFold, tbl.rows)
			if len(matched) != 1 {
				continue
			}
			row := tbl.rows[matched[0]]
			for _, raw := range rawNums {
				nr, ok := decimal.Parse(raw)
				if !ok || nr.Cmp(minCrossRowNumber) < 0 {
					continue
				}
				if hasRat(row.nums, nr) || hasRat(tbl.headerNums, nr) {
					continue
				}
				if owner, found := findOwnerInOtherRows(tbl.rows, matched[0], nr); found {
					key := row.subjectFold + "|" + raw
					if _, dup := seen[key]; dup {
						continue
					}
					seen[key] = struct{}{}
					out = append(out, contracts.Violation{
						Validator: "table_row_binding",
						Code:      "CROSS_ROW_NUMBER_MISMATCH",
						Severity:  contracts.SeverityS1,
						Detail:    fmt.Sprintf("chủ thể %s đi kèm số %s nhưng số này thuộc dòng %s trong bảng", contracts.Quote(row.subject), raw, contracts.Quote(owner)),
					})
				} else if expected, near := findNearRowNumber(row.nums, nr); near {
					key := row.subjectFold + "|" + raw
					if _, dup := seen[key]; dup {
						continue
					}
					seen[key] = struct{}{}
					out = append(out, contracts.Violation{
						Validator: "table_row_binding",
						Code:      "ROW_NUMBER_HALLUCINATION",
						Severity:  contracts.SeverityS1,
						Detail:    fmt.Sprintf("chủ thể %s đi kèm số %s sai lệch so với số đúng %s trên cùng dòng bảng", contracts.Quote(row.subject), raw, expected.FloatString(0)),
					})
				}
			}
		}
	}
	return out
}

func extractEvidenceTables(ev []contracts.Evidence) []parsedTable {
	var tables []parsedTable
	for _, e := range ev {
		lines := strings.Split(e.Text, "\n")
		var cur []parsedTableRow
		var curHeaderNums []*big.Rat
		flush := func() {
			if len(cur) >= 2 {
				tables = append(tables, parsedTable{headerNums: curHeaderNums, rows: cur})
			}
			cur = nil
			curHeaderNums = nil
		}
		headerSkipped := false
		for _, line := range lines {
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
			rowNums := parseRowNumbers(cells, subjIdx)
			if len(rowNums) == 0 {
				continue
			}
			cur = append(cur, parsedTableRow{
				subject:     subj,
				subjectFold: normalization.Fold(subj),
				nums:        rowNums,
			})
		}
		flush()
	}
	return tables
}

func splitMarkdownCells(line string) []string {
	trimmed := strings.Trim(strings.TrimSpace(line), "|")
	parts := strings.Split(trimmed, "|")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		out = append(out, strings.TrimSpace(p))
	}
	return out
}

func isMarkdownSeparator(cells []string) bool {
	for _, c := range cells {
		cleaned := strings.Trim(strings.TrimSpace(c), ":-")
		if cleaned != "" {
			return false
		}
	}
	return true
}

func pickRowSubject(cells []string) (string, int) {
	for i := 0; i < len(cells) && i < 2; i++ {
		c := strings.TrimSpace(cells[i])
		if len([]rune(c)) < 4 || !containsLetter(c) {
			continue
		}
		return c, i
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

func parseRowNumbers(cells []string, startIdx int) []*big.Rat {
	var out []*big.Rat
	if startIdx < 0 {
		startIdx = 0
	}
	for i := startIdx; i < len(cells); i++ {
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
		if i == selfIdx {
			continue
		}
		if hasRat(r.nums, target) {
			return r.subject, true
		}
	}
	return "", false
}

var (
	minHallucinatedRowNum = big.NewRat(1000, 1)
	nearRowRelTolerance   = big.NewRat(15, 100)
)

func findNearRowNumber(nums []*big.Rat, target *big.Rat) (*big.Rat, bool) {
	if target.Cmp(minHallucinatedRowNum) < 0 {
		return nil, false
	}
	for _, r := range nums {
		if r.Cmp(minHallucinatedRowNum) < 0 {
			continue
		}
		diff := new(big.Rat).Sub(target, r)
		diff.Abs(diff)
		ratio := new(big.Rat).Quo(diff, r)
		if ratio.Sign() > 0 && ratio.Cmp(nearRowRelTolerance) <= 0 {
			return r, true
		}
	}
	return nil, false
}
