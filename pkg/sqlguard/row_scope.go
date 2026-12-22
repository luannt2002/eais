package sqlguard

import (
	"errors"
	"fmt"
	"strings"
)

var ErrRowScopeViolation = errors.New("sqlguard: query violates mandatory row_scope_filters")

func unwrapReadOnlySubquery(rawSQL string) string {
	const prefix = "SELECT * FROM ("
	const suffix = ") AS _eais_ro_query LIMIT "
	s := strings.TrimSpace(rawSQL)
	if strings.HasPrefix(s, prefix) {
		if idx := strings.LastIndex(s, suffix); idx > len(prefix) {
			return strings.TrimSpace(s[len(prefix):idx])
		}
	}
	return s
}

func VerifyRowScope(rawSQL string, rowScope map[string]string) error {
	if len(rowScope) == 0 {
		return nil
	}
	tokens, err := tokenize(unwrapReadOnlySubquery(rawSQL))
	if err != nil {
		return err
	}
	var code strings.Builder
	for _, tok := range tokens {
		if tok.kind == tokCode || tok.kind == tokIdent || tok.kind == tokString {
			code.WriteString(tok.raw)
			code.WriteByte(' ')
		}
	}
	flat := strings.TrimSpace(code.String())
	if hasTopLevelSetOp(flat) {
		return fmt.Errorf("%w: set operations are forbidden with row_scope", ErrRowScopeViolation)
	}
	lowFlat := strings.ToLower(flat)
	if strings.HasPrefix(lowFlat, "with ") {
		if hasKeywordAnywhere(lowFlat, "values") {
			return fmt.Errorf("%w: synthetic VALUES CTE is forbidden with row_scope", ErrRowScopeViolation)
		}
		for _, op := range []string{"union", "intersect", "except"} {
			if hasKeywordAnywhere(lowFlat, op) {
				return fmt.Errorf("%w: set operations inside CTE are forbidden with row_scope", ErrRowScopeViolation)
			}
		}
		idx := findMainSelectAfterCTE(flat)
		if idx < 0 {
			return fmt.Errorf("%w: invalid CTE structure for row_scope", ErrRowScopeViolation)
		}
		ctePart := flat[:idx]
		mainPart := flat[idx:]
		if hasNestedSelect(mainPart) || hasDeepNestedSelect(ctePart, 2) {
			return fmt.Errorf("%w: nested subqueries are forbidden with row_scope", ErrRowScopeViolation)
		}
		if cteContainsStringLiteral(ctePart) {
			return fmt.Errorf("%w: string literal projection in CTE is forbidden with row_scope", ErrRowScopeViolation)
		}
		if hasTopLevelKeyword(mainPart, "join") {
			return fmt.Errorf("%w: JOIN with CTE is forbidden with row_scope", ErrRowScopeViolation)
		}
	} else if hasNestedSelect(flat) {
		return fmt.Errorf("%w: nested subqueries are forbidden with row_scope", ErrRowScopeViolation)
	}
	whereClause := extractMainWhereClause(flat)
	if whereClause == "" {
		return fmt.Errorf("%w: missing top-level WHERE clause", ErrRowScopeViolation)
	}
	if hasTopLevelKeyword(whereClause, "or") {
		return fmt.Errorf("%w: top-level OR is forbidden in scoped WHERE", ErrRowScopeViolation)
	}
	conjuncts := splitTopLevelAND(whereClause)
	for col, val := range rowScope {
		c := strings.ToLower(strings.TrimSpace(col))
		v := strings.ReplaceAll(strings.TrimSpace(val), "'", "''")
		if c == "" || v == "" {
			continue
		}
		if idx := strings.LastIndexByte(c, '.'); idx >= 0 {
			c = c[idx+1:]
		}
		if !hasEqualityConjunct(conjuncts, c, strings.ToLower(v)) {
			return fmt.Errorf("%w: missing %s = '%s'", ErrRowScopeViolation, col, val)
		}
	}
	return nil
}

func hasTopLevelSetOp(s string) bool {
	for _, op := range []string{"union", "intersect", "except"} {
		if hasTopLevelKeyword(s, op) {
			return true
		}
	}
	return false
}

func hasTopLevelKeyword(s, kw string) bool {
	return indexTopLevelKeyword(s, kw, 0) >= 0
}

func indexTopLevelKeyword(s, kw string, start int) int {
	depth := 0
	inStr := false
	low := strings.ToLower(s)
	n := len(low)
	klen := len(kw)
	for i := start; i < n; i++ {
		ch := low[i]
		if ch == '\'' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		if ch == '(' {
			depth++
			continue
		}
		if ch == ')' && depth > 0 {
			depth--
			continue
		}
		if depth != 0 || i+klen > n {
			continue
		}
		if low[i:i+klen] == kw && (i == 0 || !isIdentByte(low[i-1])) && (i+klen == n || !isIdentByte(low[i+klen])) {
			return i
		}
	}
	return -1
}

func extractMainWhereClause(s string) string {
	mainStart := 0
	if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), "with ") {
		if idx := findMainSelectAfterCTE(s); idx >= 0 {
			mainStart = idx
		}
	}
	whereIdx := indexTopLevelKeyword(s, "where", mainStart)
	if whereIdx < 0 {
		return ""
	}
	bodyStart := whereIdx + len("where")
	end := len(s)
	for _, stop := range []string{"group", "having", "order", "limit", "offset"} {
		if idx := indexTopLevelKeyword(s, stop, bodyStart); idx >= 0 && idx < end {
			end = idx
		}
	}
	return strings.TrimSpace(s[bodyStart:end])
}

func findMainSelectAfterCTE(s string) int {
	depth := 0
	inStr := false
	low := strings.ToLower(s)
	lastSelect := -1
	for i := 0; i < len(low); i++ {
		if low[i] == '\'' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		if low[i] == '(' {
			depth++
			continue
		}
		if low[i] == ')' && depth > 0 {
			depth--
			continue
		}
		if depth == 0 && i+6 <= len(low) && low[i:i+6] == "select" && (i == 0 || !isIdentByte(low[i-1])) && (i+6 == len(low) || !isIdentByte(low[i+6])) {
			lastSelect = i
		}
	}
	return lastSelect
}

func splitTopLevelAND(s string) []string {
	var out []string
	cur := 0
	for {
		idx := indexTopLevelKeyword(s, "and", cur)
		if idx < 0 {
			out = append(out, strings.TrimSpace(s[cur:]))
			break
		}
		out = append(out, strings.TrimSpace(s[cur:idx]))
		cur = idx + 3
	}
	return out
}

func hasEqualityConjunct(conjuncts []string, col, val string) bool {
	targetVal := "'" + val + "'"
	for _, c := range conjuncts {
		parts := strings.SplitN(c, "=", 2)
		if len(parts) != 2 {
			continue
		}
		lhs := strings.ToLower(strings.Trim(strings.TrimSpace(parts[0]), `"`))
		rhs := strings.ToLower(strings.TrimSpace(parts[1]))
		if idx := strings.LastIndexByte(lhs, '.'); idx >= 0 {
			lhs = strings.Trim(lhs[idx+1:], `"`)
		}
		if lhs == col && rhs == targetVal {
			return true
		}
	}
	return false
}

func hasNestedSelect(s string) bool {
	return hasDeepNestedSelect(s, 1)
}

func hasDeepNestedSelect(s string, minDepth int) bool {
	depth := 0
	inStr := false
	low := strings.ToLower(s)
	n := len(low)
	for i := 0; i < n; i++ {
		ch := low[i]
		if ch == '\'' {
			inStr = !inStr
			continue
		}
		if inStr {
			continue
		}
		if ch == '(' {
			depth++
			continue
		}
		if ch == ')' && depth > 0 {
			depth--
			continue
		}
		if depth >= minDepth && i+6 <= n && low[i:i+6] == "select" && (i == 0 || !isIdentByte(low[i-1])) && (i+6 == n || !isIdentByte(low[i+6])) {
			return true
		}
	}
	return false
}

func cteContainsStringLiteral(ctePart string) bool {
	low := strings.ToLower(ctePart)
	for off := 0; off < len(low); {
		idx := strings.Index(low[off:], "select")
		if idx < 0 {
			return false
		}
		pos := off + idx + 6
		if (pos-6 > 0 && isIdentByte(low[pos-7])) || (pos < len(low) && isIdentByte(low[pos])) {
			off = pos
			continue
		}
		end := len(low)
		for i := pos; i < len(low); i++ {
			if low[i] == '\'' {
				return true
			}
			if i+4 <= len(low) && low[i:i+4] == "from" && (i == 0 || !isIdentByte(low[i-1])) && (i+4 == len(low) || !isIdentByte(low[i+4])) {
				end = i + 4
				break
			}
		}
		off = end
	}
	return false
}

func hasKeywordAnywhere(low, kw string) bool {
	inStr := false
	n, klen := len(low), len(kw)
	for i := 0; i < n; i++ {
		if low[i] == '\'' {
			inStr = !inStr
			continue
		}
		if inStr || i+klen > n {
			continue
		}
		if low[i:i+klen] == kw && (i == 0 || !isIdentByte(low[i-1])) && (i+klen == n || !isIdentByte(low[i+klen])) {
			return true
		}
	}
	return false
}

func isIdentByte(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || (b >= '0' && b <= '9') || b == '_'
}
