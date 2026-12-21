package sqlguard

import (
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"time"
)

type SQLTemplateParam struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	Description string `json:"description,omitempty"`
}

var isoDateStrictRE = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

func ValidateParamValue(kind, val string) error {
	if strings.ContainsAny(val, "';\\()\n\r") || strings.Contains(val, "--") || strings.Contains(val, "/*") || strings.Contains(val, "*/") || strings.Contains(val, "$$") {
		return errors.New("forbidden SQL meta-characters")
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "int", "integer":
		if _, err := strconv.ParseInt(val, 10, 64); err != nil {
			return errors.New("must be integer")
		}
	case "date", "timestamp":
		if !isValidDateOrTimestamp(val) {
			return errors.New("must be YYYY-MM-DD, YYYY-MM-DD HH:MM:SS[+ZZ:ZZ], or RFC3339")
		}
	}
	return nil
}

func isValidDateOrTimestamp(val string) bool {
	if len(val) == 10 && isoDateStrictRE.MatchString(val) {
		return true
	}
	for _, layout := range []string{time.RFC3339, "2006-01-02 15:04:05Z07:00", "2006-01-02 15:04:05"} {
		if _, err := time.Parse(layout, val); err == nil {
			return true
		}
	}
	return false
}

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
		prep, err = ValidateCandidateSQL(rawSQL, allowedSet, limit)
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

func CollectSensitiveColumns(tableCols map[string][]string) map[string][]string {
	out := make(map[string][]string, len(tableCols))
	for tbl, cols := range tableCols {
		var sensitive []string
		for _, c := range cols {
			if IsSensitiveColumn(c) {
				sensitive = append(sensitive, c)
			}
		}
		if len(sensitive) > 0 {
			out[strings.ToLower(strings.TrimSpace(tbl))] = sensitive
		}
	}
	return out
}

func ValidateCandidateSQL(candidate string, allowedSet map[string]struct{}, limit int) (PreparedQuery, error) {
	prep, err := Prepare(candidate, Options{DefaultLimit: limit, MaxLimit: limit})
	if err != nil {
		return PreparedQuery{}, err
	}
	cteNames := ExtractCTENames(prep.SQL)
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

var cteDeclRe = regexp.MustCompile(`(?i)(?:\bWITH\b(?:\s+\bRECURSIVE\b)?|,)\s*("?[A-Za-z_][A-Za-z0-9_]*"?)\s*(?:\([^)]*\)\s*)?\bAS\s+(?:(?:NOT\s+)?MATERIALIZED\s+)?\(`)

func ExtractCTENames(sqlText string) map[string]struct{} {
	toks, err := tokenize(sqlText)
	if err != nil {
		return nil
	}
	var code strings.Builder
	for _, tok := range toks {
		if tok.kind == tokIdent {
			code.WriteByte(' ')
			code.WriteString(tok.raw)
			continue
		}
		if tok.kind == tokCode {
			code.WriteString(tok.raw)
		}
	}
	matches := cteDeclRe.FindAllStringSubmatch(code.String(), -1)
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
