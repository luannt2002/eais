package sqlguard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
)

func ExtractGeneratedSQL(raw string) string {
	sqlText, _ := ExtractGeneratedPlan(raw)
	return sqlText
}

func ExtractGeneratedPlan(raw string) (string, string) {
	s := strings.TrimSpace(raw)
	if start := strings.Index(s, "```"); start >= 0 {
		rest := s[start+3:]
		if nl := strings.IndexByte(rest, '\n'); nl >= 0 {
			rest = rest[nl+1:]
		}
		if end := strings.Index(rest, "```"); end >= 0 {
			s = strings.TrimSpace(rest[:end])
		}
	}
	var obj struct {
		SQL   string `json:"sql"`
		Logic string `json:"logic"`
	}
	if first, last := strings.IndexByte(s, '{'), strings.LastIndexByte(s, '}'); first >= 0 && last > first {
		if err := json.Unmarshal([]byte(s[first:last+1]), &obj); err == nil && strings.TrimSpace(obj.SQL) != "" {
			return strings.TrimSpace(obj.SQL), strings.TrimSpace(obj.Logic)
		}
	}
	if low := strings.ToLower(s); !strings.HasPrefix(low, "select ") && !strings.HasPrefix(low, "with ") {
		if idx := strings.Index(low, "select "); idx > 0 {
			return strings.TrimSpace(s[idx:]), ""
		}
	}
	return s, ""
}

var (
	ErrChainedFilter        = errors.New("sqlguard: invalid PostgreSQL syntax — chained FILTER clauses on one aggregate")
	ErrUnknownColumn        = errors.New("sqlguard: unknown column on table")
	ErrMissingSoftDelete    = errors.New("sqlguard: missing soft-delete filter")
	ErrMissingCountDistinct = errors.New("sqlguard: 1-N JOIN with COUNT must use COUNT(DISTINCT <entity>.id)")
	ErrMissingTimezone      = errors.New("sqlguard: relative date query must use Asia/Ho_Chi_Minh (+07:00) timezone bounds")
)

type repairRule struct {
	target error
	hint   string
}

var sqlRepairRules = []repairRule{
	{ErrRawPlaceholder, "Replace $1, $2 parameters with concrete literal values (e.g. 'active', '2026-12-01 00:00:00+07:00')."},
	{ErrSensitiveColumn, "Do NOT use ::text, ::varchar, ::name, CAST(... AS text), format(), or concat(); use ::numeric or plain columns."},
	{ErrStarSelectForbidden, "Replace SELECT * with explicit non-sensitive column names."},
	{ErrChainedFilter, "PostgreSQL allows only ONE FILTER (WHERE ...) per aggregate. Combine conditions inside a single FILTER (WHERE cond1 AND cond2)."},
	{ErrMissingCountDistinct, "Replace COUNT(*) or COUNT(col) across 1-N JOINs with COUNT(DISTINCT <alias>.id)."},
	{ErrUnknownColumn, "Check ALLOWED_DATABASE_SCHEMA carefully and use ONLY columns that exist on that exact table (or JOIN the table that owns the column)."},
	{ErrMissingSoftDelete, "Add (deleted = false OR deleted IS NULL) filter for every table that has a deleted column."},
	{ErrMissingTimezone, "Use explicit '+07:00' literal bounds or AT TIME ZONE 'Asia/Ho_Chi_Minh' for calendar date boundaries."},
	{ErrRowScopeViolation, "Include every MANDATORY_ROW_SCOPE equality filter as a top-level AND condition in the main WHERE clause (no top-level OR, UNION, or nested subqueries)."},
}

func RepairHint(err error) string {
	for _, r := range sqlRepairRules {
		if errors.Is(err, r.target) {
			return r.hint
		}
	}
	return "Fix the query using ONLY allowed tables and valid read-only PostgreSQL SELECT syntax."
}

type SQLExplainer interface {
	ExplainReadOnly(ctx context.Context, sql string) error
}

func ExplainIfSupported(ctx context.Context, runner ReadOnlyRunner, sql string) error {
	if exp, ok := runner.(SQLExplainer); ok && runner != nil {
		return exp.ExplainReadOnly(ctx, sql)
	}
	return nil
}

var (
	tableAliasRe = regexp.MustCompile(`(?i)\b(?:from|join)\s+([a-z_][a-z0-9_]*)(?:\s+(?:as\s+)?([a-z_][a-z0-9_]*))?`)
	qualColRe    = regexp.MustCompile(`(?i)\b([a-z_][a-z0-9_]*)\.([a-z_][a-z0-9_]*)\b`)
	sqlAliasStop = map[string]struct{}{
		"where": {}, "on": {}, "group": {}, "order": {}, "limit": {},
		"having": {}, "left": {}, "right": {}, "inner": {}, "outer": {},
		"join": {}, "cross": {}, "union": {}, "and": {}, "or": {}, "as": {},
	}
)

func extractSQLCodeLower(sqlText string, keepIdent bool) string {
	toks, err := tokenize(sqlText)
	if err != nil {
		return ""
	}
	var b strings.Builder
	for _, tk := range toks {
		switch tk.kind {
		case tokCode:
			b.WriteString(tk.raw)
		case tokIdent:
			b.WriteByte(' ')
			if keepIdent {
				b.WriteString(tk.raw)
			}
		default:
			b.WriteByte(' ')
		}
	}
	return strings.ToLower(b.String())
}

func skipBalancedParens(s string, openIdx int) int {
	depth := 0
	for i := openIdx; i < len(s); i++ {
		if s[i] == '(' {
			depth++
		} else if s[i] == ')' {
			depth--
			if depth == 0 {
				return i + 1
			}
		}
	}
	return len(s)
}

func HasChainedFilter(sqlText string) bool {
	s := extractSQLCodeLower(sqlText, false)
	for off := 0; off < len(s); {
		idx := strings.Index(s[off:], "filter")
		if idx < 0 {
			return false
		}
		pos := off + idx
		if pos > 0 && isIdentByte(s[pos-1]) {
			off = pos + 6
			continue
		}
		rest := strings.TrimLeft(s[pos+6:], " \t\n\r")
		if !strings.HasPrefix(rest, "(") {
			off = pos + 6
			continue
		}
		after := strings.TrimLeft(rest[skipBalancedParens(rest, 0):], " \t\n\r")
		if strings.HasPrefix(after, "filter") && (len(after) == 6 || !isIdentByte(after[6])) {
			return true
		}
		off = pos + 6
	}
	return false
}

func HasSelectWildcard(sqlText string) bool {
	s := extractSQLCodeLower(sqlText, true)
	for off := 0; off < len(s); {
		idx := strings.Index(s[off:], "select")
		if idx < 0 {
			return false
		}
		pos := off + idx
		endKw := pos + 6
		if (pos > 0 && isIdentByte(s[pos-1])) || (endKw < len(s) && isIdentByte(s[endKw])) {
			off = endKw
			continue
		}
		if selectProjectionHasWildcard(s[endKw:]) {
			return true
		}
		off = endKw
	}
	return false
}

func selectProjectionHasWildcard(rest string) bool {
	s := strings.TrimLeft(rest, " \t\n\r")
	if strings.HasPrefix(s, "distinct") && (len(s) == 8 || !isIdentByte(s[8])) {
		s = strings.TrimLeft(s[8:], " \t\n\r")
		if strings.HasPrefix(s, "on") && (len(s) == 2 || !isIdentByte(s[2])) {
			afterOn := strings.TrimLeft(s[2:], " \t\n\r")
			if strings.HasPrefix(afterOn, "(") {
				s = strings.TrimLeft(afterOn[skipBalancedParens(afterOn, 0):], " \t\n\r")
			}
		}
	}
	depth := 0
	itemStart := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if ch == '(' {
			depth++
			continue
		}
		if ch == ')' {
			if depth == 0 {
				return projectionItemIsWildcard(s[itemStart:i])
			}
			depth--
			continue
		}
		if depth != 0 {
			continue
		}
		if ch == ',' {
			if projectionItemIsWildcard(s[itemStart:i]) {
				return true
			}
			itemStart = i + 1
			continue
		}
		if ch == ';' {
			return projectionItemIsWildcard(s[itemStart:i])
		}
		if isSelectListStopAt(s, i) {
			return projectionItemIsWildcard(s[itemStart:i])
		}
	}
	return projectionItemIsWildcard(s[itemStart:])
}

func isSelectListStopAt(s string, i int) bool {
	if i > 0 && isIdentByte(s[i-1]) {
		return false
	}
	for _, kw := range []string{"from", "where", "group", "having", "order", "limit", "union", "intersect", "except"} {
		klen := len(kw)
		if i+klen <= len(s) && s[i:i+klen] == kw && (i+klen == len(s) || !isIdentByte(s[i+klen])) {
			return true
		}
	}
	return false
}

func projectionItemIsWildcard(item string) bool {
	trimmed := strings.TrimSpace(item)
	return trimmed == "*" || strings.HasSuffix(trimmed, ".*")
}

func ValidateQualifiedColumns(sql string, tableCols map[string][]string) error {
	if HasChainedFilter(sql) {
		return ErrChainedFilter
	}
	cteNames := ExtractCTENames(sql)
	colsByTable := make(map[string]map[string]struct{}, len(tableCols))
	for tbl, cols := range tableCols {
		m := make(map[string]struct{}, len(cols))
		for _, c := range cols {
			m[strings.ToLower(strings.TrimSpace(c))] = struct{}{}
		}
		colsByTable[strings.ToLower(strings.TrimSpace(tbl))] = m
	}
	aliasToTable := make(map[string]string)
	ambiguousAlias := make(map[string]struct{})
	for _, m := range tableAliasRe.FindAllStringSubmatch(sql, -1) {
		tbl := strings.ToLower(m[1])
		al := ""
		if len(m) > 2 && m[2] != "" {
			cand := strings.ToLower(m[2])
			if _, stop := sqlAliasStop[cand]; !stop {
				al = cand
			}
		}
		if _, isCTE := cteNames[tbl]; isCTE {
			if al != "" {
				ambiguousAlias[al] = struct{}{}
			}
			continue
		}
		if _, ok := colsByTable[tbl]; !ok {
			continue
		}
		aliasToTable[tbl] = tbl
		if al != "" {
			if prev, exists := aliasToTable[al]; exists && prev != tbl {
				ambiguousAlias[al] = struct{}{}
			} else {
				aliasToTable[al] = tbl
			}
		}
	}
	for _, m := range qualColRe.FindAllStringSubmatch(sql, -1) {
		al, col := strings.ToLower(m[1]), strings.ToLower(m[2])
		if _, amb := ambiguousAlias[al]; amb {
			continue
		}
		tbl, ok := aliasToTable[al]
		if !ok {
			continue
		}
		if _, exists := colsByTable[tbl][col]; !exists {
			return fmt.Errorf("%w: column %q does not exist on table %q", ErrUnknownColumn, col, tbl)
		}
	}
	return nil
}
