package sqlguard

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

type WritePolicy string

const (
	WritePolicyReadOnly              WritePolicy = "read_only"
	WritePolicyTemplatedWithApproval WritePolicy = "templated_with_approval"
)

var (
	ErrInvalidWritePolicy = errors.New("sqlguard: invalid write_policy (must be read_only or templated_with_approval)")
	ErrWritePolicyDenied  = errors.New("sqlguard: write SQL requires a parameterized template with 4-eyes approval; delete is always forbidden")
)

func ParseWritePolicy(raw string) (WritePolicy, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", string(WritePolicyReadOnly):
		return WritePolicyReadOnly, nil
	case string(WritePolicyTemplatedWithApproval):
		return WritePolicyTemplatedWithApproval, nil
	default:
		return "", ErrInvalidWritePolicy
	}
}

func ValidateSQLWithPolicy(rawSQL string, policy WritePolicy, allowedTables []string, limit int, extraSensitiveCols ...string) (PreparedQuery, error) {
	parsed, err := ParseWritePolicy(string(policy))
	if err != nil {
		return PreparedQuery{}, err
	}
	if limit <= 0 || limit > MaxLimit {
		limit = DefaultLimit
	}
	var prep PreparedQuery
	if len(allowedTables) > 0 {
		allowedSet := make(map[string]struct{}, len(allowedTables))
		for _, t := range allowedTables {
			if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
				allowedSet[k] = struct{}{}
			}
		}
		if len(allowedSet) == 0 {
			return PreparedQuery{}, ErrEmptyAllowedTable
		}
		prep, err = validateCandidateSQL(rawSQL, allowedSet, limit)
	} else {
		prep, err = Prepare(rawSQL, Options{DefaultLimit: limit, MaxLimit: limit})
	}
	if err != nil {
		if parsed == WritePolicyTemplatedWithApproval && errors.Is(err, ErrNonReadOnly) {
			return PreparedQuery{}, fmt.Errorf("%w: %v", ErrWritePolicyDenied, err)
		}
		return PreparedQuery{}, err
	}
	if len(extraSensitiveCols) > 0 {
		if err := checkExtraSensitiveColumns(rawSQL, extraSensitiveCols); err != nil {
			return PreparedQuery{}, err
		}
	}
	return prep, nil
}

func checkExtraSensitiveColumns(rawSQL string, cols []string) error {
	low := strings.ToLower(rawSQL)
	for _, c := range cols {
		col := strings.ToLower(strings.TrimSpace(c))
		if col == "" {
			continue
		}
		for _, loc := range identRe.FindAllStringIndex(low, -1) {
			if low[loc[0]:loc[1]] == col {
				return fmt.Errorf("%w: %s", ErrSensitiveColumn, c)
			}
		}
	}
	return nil
}

func collectSensitiveColumns(snap SchemaSnapshot) map[string][]string {
	out := make(map[string][]string, len(snap.Tables))
	for _, tbl := range snap.Tables {
		var cols []string
		for _, c := range tbl.Columns {
			if IsSensitiveColumn(c.Name) {
				cols = append(cols, c.Name)
			}
		}
		if len(cols) > 0 {
			out[strings.ToLower(strings.TrimSpace(tbl.Name))] = cols
		}
	}
	return out
}

func validateCandidateSQL(candidate string, allowedSet map[string]struct{}, limit int) (PreparedQuery, error) {
	prep, err := Prepare(candidate, Options{DefaultLimit: limit, MaxLimit: limit})
	if err != nil {
		return PreparedQuery{}, err
	}
	cteNames := extractCTENames(prep.SQL)
	for _, ref := range prep.Tables {
		cleanRef := strings.ToLower(strings.Trim(ref, `"`))
		if _, isCTE := cteNames[cleanRef]; isCTE {
			continue
		}
		if idx := strings.LastIndexByte(cleanRef, '.'); idx >= 0 {
			cleanRef = cleanRef[idx+1:]
		}
		if _, ok := allowedSet[cleanRef]; !ok {
			return PreparedQuery{}, fmt.Errorf("%w: %s", ErrTableNotAllowed, ref)
		}
	}
	return prep, nil
}

var cteDeclRe = regexp.MustCompile(`(?i)(?:\bWITH\b(?:\s+\bRECURSIVE\b)?|,)\s*("?[A-Za-z_][A-Za-z0-9_]*"?)\s*(?:\([^)]*\)\s*)?\bAS\s*\(`)

func extractCTENames(sqlText string) map[string]struct{} {
	toks, err := tokenize(sqlText)
	if err != nil {
		return nil
	}
	var topCode strings.Builder
	depth := 0
	for _, tok := range toks {
		if tok.kind == tokIdent && depth == 0 {
			topCode.WriteByte(' ')
			topCode.WriteString(tok.raw)
			continue
		}
		if tok.kind != tokCode {
			continue
		}
		for i := 0; i < len(tok.raw); i++ {
			ch := tok.raw[i]
			if depth == 0 {
				topCode.WriteByte(ch)
			}
			if ch == '(' {
				depth++
			} else if ch == ')' && depth > 0 {
				depth--
			}
		}
	}
	matches := cteDeclRe.FindAllStringSubmatch(topCode.String(), -1)
	if len(matches) == 0 {
		return nil
	}
	out := make(map[string]struct{}, len(matches))
	for _, m := range matches {
		if len(m) >= 2 {
			out[strings.ToLower(strings.Trim(m[1], `"`))] = struct{}{}
		}
	}
	return out
}
