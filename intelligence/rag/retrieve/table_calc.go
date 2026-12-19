package retrieve

import (
	"fmt"
	"math/big"
	"slices"
	"strings"
	"unicode"

	"github.com/luannt2002/eais/core/decimal"
	"github.com/luannt2002/eais/data/normalization"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
)

type TableOp string

const (
	TableOpSum    TableOp = "SUM"
	TableOpAvg    TableOp = "AVG"
	TableOpCount  TableOp = "COUNT"
	TableOpMin    TableOp = "MIN"
	TableOpMax    TableOp = "MAX"
	TableOpMedian TableOp = "MEDIAN"
)

type TableCalcResult struct {
	Value       *big.Rat
	Formatted   string
	MatchedRows int
	Column      string
}

type markdownTable struct {
	headers []string
	rows    [][]string
}

var tableOpAggregators = map[TableOp]func([]*big.Rat) *big.Rat{
	TableOpSum:    ratSum,
	TableOpAvg:    ratAvg,
	TableOpMin:    ratMin,
	TableOpMax:    ratMax,
	TableOpMedian: ratMedian,
}

func CalculateMarkdownTable(markdown, column string, op TableOp, filterColumn, filterValue string) (TableCalcResult, error) {
	tables := extractMarkdownTables(markdown)
	if len(tables) == 0 {
		return TableCalcResult{}, fmt.Errorf("table_calc: no markdown tables found")
	}
	for _, tbl := range tables {
		colIdx := matchTableColumn(tbl.headers, column)
		if colIdx < 0 {
			continue
		}
		filterIdx := -1
		if strings.TrimSpace(filterColumn) != "" {
			filterIdx = matchTableColumn(tbl.headers, filterColumn)
			if filterIdx < 0 {
				continue
			}
		}
		return evalTableColumn(tbl, colIdx, filterIdx, filterValue, op)
	}
	return TableCalcResult{}, fmt.Errorf("table_calc: column %q not found", column)
}

func evalTableColumn(tbl markdownTable, colIdx, filterIdx int, filterValue string, op TableOp) (TableCalcResult, error) {
	var vals []*big.Rat
	matched := 0
	filterNeedle := foldCell(filterValue)
	for _, row := range tbl.rows {
		if filterIdx >= 0 && !strings.Contains(foldCell(row[filterIdx]), filterNeedle) {
			continue
		}
		matched++
		if op == TableOpCount {
			continue
		}
		if r, ok := parseTableNumber(row[colIdx]); ok {
			vals = append(vals, r)
		}
	}
	if op == TableOpCount {
		v := big.NewRat(int64(matched), 1)
		return TableCalcResult{Value: v, Formatted: decimal.Format(v), MatchedRows: matched, Column: tbl.headers[colIdx]}, nil
	}
	if len(vals) == 0 {
		return TableCalcResult{}, fmt.Errorf("table_calc: no numeric values in column %q", tbl.headers[colIdx])
	}
	agg, ok := tableOpAggregators[op]
	if !ok {
		return TableCalcResult{}, fmt.Errorf("table_calc: unsupported operation %q", op)
	}
	val := agg(vals)
	return TableCalcResult{
		Value:       val,
		Formatted:   decimal.Format(val),
		MatchedRows: len(vals),
		Column:      tbl.headers[colIdx],
	}, nil
}

func extractMarkdownTables(markdown string) []markdownTable {
	lines := strings.Split(strings.ReplaceAll(markdown, "\r\n", "\n"), "\n")
	var out []markdownTable
	for i := 0; i+1 < len(lines); i++ {
		h := strings.TrimSpace(lines[i])
		next := strings.TrimSpace(lines[i+1])
		if !strings.HasPrefix(h, "|") || ragchunk.IsTableSeparator(h) {
			continue
		}
		headers := ragchunk.Cells(h)
		if len(headers) == 0 {
			continue
		}
		switch {
		case ragchunk.IsTableSeparator(next):
			i += 2
		case strings.HasPrefix(next, "|") && len(ragchunk.Cells(next)) == len(headers):
			i++
		default:
			continue
		}
		var rows [][]string
		for i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), "|") {
			line := strings.TrimSpace(lines[i])
			if ragchunk.IsTableSeparator(line) {
				i++
				continue
			}
			row := ragchunk.Cells(line)
			for len(row) < len(headers) {
				row = append(row, "")
			}
			rows = append(rows, row[:len(headers)])
			i++
		}
		out = append(out, markdownTable{headers: headers, rows: rows})
		i--
	}
	return out
}

func matchTableColumn(headers []string, target string) int {
	normTarget := foldCell(target)
	if normTarget == "" {
		return -1
	}
	for i, h := range headers {
		if foldCell(h) == normTarget {
			return i
		}
	}
	for i, h := range headers {
		if strings.Contains(foldCell(h), normTarget) {
			return i
		}
	}
	return -1
}

func foldCell(s string) string {
	return strings.Join(strings.Fields(normalization.Fold(strings.ToLower(normalization.NFC(s)))), " ")
}

func parseTableNumber(raw string) (*big.Rat, bool) {
	var b strings.Builder
	for _, r := range raw {
		if unicode.IsDigit(r) || r == '.' || r == ',' || r == '+' || r == '-' {
			b.WriteRune(r)
		}
	}
	s := b.String()
	if s == "" {
		return nil, false
	}
	sign := ""
	if strings.HasPrefix(s, "-") {
		sign = "-"
		s = s[1:]
	} else if strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	if s == "" || strings.ContainsAny(s, "+-") {
		return nil, false
	}
	rat, ok := decimal.Parse(sign + normalizeDecimalSeparators(s))
	if !ok {
		return nil, false
	}
	return rat, true
}

func normalizeDecimalSeparators(s string) string {
	hasDot := strings.Contains(s, ".")
	hasComma := strings.Contains(s, ",")
	switch {
	case hasDot && hasComma:
		if strings.LastIndex(s, ",") > strings.LastIndex(s, ".") {
			return strings.ReplaceAll(strings.ReplaceAll(s, ".", ""), ",", ".")
		}
		return strings.ReplaceAll(s, ",", "")
	case strings.Count(s, ".") > 1:
		return strings.ReplaceAll(s, ".", "")
	case strings.Count(s, ",") > 1:
		return strings.ReplaceAll(s, ",", "")
	case hasDot:
		l, r, _ := strings.Cut(s, ".")
		if len(r) == 3 && len(l) >= 1 && len(l) <= 3 && l[0] != '0' && allDigits(l) && allDigits(r) {
			return l + r
		}
	case hasComma:
		l, r, _ := strings.Cut(s, ",")
		if len(r) == 3 && len(l) >= 1 && len(l) <= 3 && l[0] != '0' && allDigits(l) && allDigits(r) {
			return l + r
		}
		return l + "." + r
	}
	return s
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func ratSum(vals []*big.Rat) *big.Rat {
	sum := new(big.Rat)
	for _, v := range vals {
		sum.Add(sum, v)
	}
	return sum
}

func ratAvg(vals []*big.Rat) *big.Rat {
	return new(big.Rat).Quo(ratSum(vals), big.NewRat(int64(len(vals)), 1))
}

func ratMin(vals []*big.Rat) *big.Rat {
	best := new(big.Rat).Set(vals[0])
	for _, v := range vals[1:] {
		if v.Cmp(best) < 0 {
			best.Set(v)
		}
	}
	return best
}

func ratMax(vals []*big.Rat) *big.Rat {
	best := new(big.Rat).Set(vals[0])
	for _, v := range vals[1:] {
		if v.Cmp(best) > 0 {
			best.Set(v)
		}
	}
	return best
}

func ratMedian(vals []*big.Rat) *big.Rat {
	sorted := slices.Clone(vals)
	slices.SortFunc(sorted, func(a, b *big.Rat) int { return a.Cmp(b) })
	mid := len(sorted) / 2
	if len(sorted)%2 == 1 {
		return new(big.Rat).Set(sorted[mid])
	}
	sum := new(big.Rat).Add(sorted[mid-1], sorted[mid])
	return sum.Quo(sum, big.NewRat(2, 1))
}
