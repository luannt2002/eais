package sqlguard

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	ErrDeleteAlwaysForbidden = errors.New("sqlguard: DELETE, DROP, TRUNCATE, and ALTER are always forbidden")
	ErrUpdateMissingWhere    = errors.New("sqlguard: UPDATE without top-level WHERE clause is forbidden")
)

var forbiddenWriteWords = map[string]struct{}{
	"delete": {}, "drop": {}, "truncate": {}, "alter": {}, "grant": {}, "revoke": {},
}

type ParameterizedReadOnlyRunner interface {
	QueryReadOnlyArgs(ctx context.Context, sql string, args ...any) ([]string, []map[string]any, error)
}

type WriteTemplateSpec struct {
	ID            string             `json:"id"`
	Name          string             `json:"name"`
	PreviewSQL    string             `json:"preview_sql"`
	WriteSQL      string             `json:"write_sql"`
	AllowedTables []string           `json:"allowed_tables"`
	Parameters    []SQLTemplateParam `json:"parameters"`
}

type WritePreview struct {
	TemplateID     string           `json:"template_id"`
	ApprovalAction string           `json:"approval_action"`
	RenderedWrite  string           `json:"rendered_write"`
	WriteArgs      []any            `json:"write_args,omitempty"`
	BeforeRows     []map[string]any `json:"before_rows,omitempty"`
	DryRun         bool             `json:"dry_run"`
}

func BuildWritePreview(ctx context.Context, policy WritePolicy, spec WriteTemplateSpec, params map[string]string, runner ReadOnlyRunner, extraSensitive ...string) (WritePreview, error) {
	return BuildScopedWritePreview(ctx, policy, spec, params, nil, runner, extraSensitive...)
}

func BuildScopedWritePreview(ctx context.Context, policy WritePolicy, spec WriteTemplateSpec, params map[string]string, rowScope map[string]string, runner ReadOnlyRunner, extraSensitive ...string) (WritePreview, error) {
	parsed, err := ParseWritePolicy(string(policy))
	if err != nil {
		return WritePreview{}, err
	}
	if parsed != WritePolicyTemplatedWithApproval {
		return WritePreview{}, ErrWritePolicyDenied
	}
	renderedWrite, writeArgs, err := renderParameterizedSQL(spec.WriteSQL, spec.Parameters, params)
	if err != nil {
		return WritePreview{}, err
	}
	if err := ValidateApprovedWriteSQL(renderedWrite, spec.AllowedTables...); err != nil {
		return WritePreview{}, err
	}
	if len(rowScope) > 0 && strings.HasPrefix(strings.ToLower(strings.TrimSpace(renderedWrite)), "update ") {
		if err := VerifyRowScope(renderedWrite, rowScope); err != nil {
			return WritePreview{}, err
		}
	}
	var before []map[string]any
	if strings.TrimSpace(spec.PreviewSQL) != "" {
		safePreviewSQL, err := renderSafeValidationPreview(spec.PreviewSQL, spec.Parameters, params)
		if err != nil {
			return WritePreview{}, err
		}
		prep, err := ValidateSQLWithPolicy(safePreviewSQL, WritePolicyReadOnly, spec.AllowedTables, DefaultLimit, extraSensitive...)
		if err != nil {
			return WritePreview{}, err
		}
		if len(rowScope) > 0 {
			if err := VerifyRowScope(prep.SQL, rowScope); err != nil {
				return WritePreview{}, err
			}
		}
		renderedPreview, previewArgs, err := renderParameterizedSQL(spec.PreviewSQL, spec.Parameters, params)
		if err != nil {
			return WritePreview{}, err
		}
		if runner != nil {
			var rows []map[string]any
			if pRunner, ok := runner.(ParameterizedReadOnlyRunner); ok {
				_, rows, err = pRunner.QueryReadOnlyArgs(ctx, WrapReadOnlyLimit(renderedPreview, DefaultLimit, MaxLimit), previewArgs...)
			} else {
				_, rows, err = runner.QueryReadOnly(ctx, WrapReadOnlyLimit(prep.SQL, DefaultLimit, MaxLimit))
			}
			if err != nil {
				return WritePreview{}, err
			}
			for _, r := range rows {
				before = append(before, StripSensitiveRowWithExtra(r, extraSensitive))
			}
		}
	}
	return WritePreview{
		TemplateID:     spec.ID,
		ApprovalAction: "sql.write:" + spec.ID,
		RenderedWrite:  renderedWrite,
		WriteArgs:      writeArgs,
		BeforeRows:     before,
		DryRun:         runner == nil,
	}, nil
}

func expandTemplatePlaceholders(tpl string, resolve func(name string) (string, error)) (string, error) {
	var b strings.Builder
	b.Grow(len(tpl))
	i := 0
	for i < len(tpl) {
		if i+1 < len(tpl) && tpl[i] == '{' && tpl[i+1] == '{' {
			end := strings.Index(tpl[i+2:], "}}")
			if end < 0 {
				return "", fmt.Errorf("%w: unclosed template placeholder", ErrUnsafeTemplateValue)
			}
			name := strings.TrimSpace(tpl[i+2 : i+2+end])
			rep, err := resolve(name)
			if err != nil {
				return "", err
			}
			b.WriteString(rep)
			i = i + 2 + end + 2
			continue
		}
		b.WriteByte(tpl[i])
		i++
	}
	return b.String(), nil
}

func validateTemplateParams(specs []SQLTemplateParam, params map[string]string) (map[string]SQLTemplateParam, map[string]string, error) {
	specByName := make(map[string]SQLTemplateParam, len(specs))
	cleanVals := make(map[string]string, len(specs))
	for _, p := range specs {
		specByName[p.Name] = p
		val := strings.TrimSpace(params[p.Name])
		if val == "" {
			if p.Required {
				return nil, nil, fmt.Errorf("%w: %s", ErrMissingTemplateArg, p.Name)
			}
			continue
		}
		if err := ValidateParamValue(p.Type, val); err != nil {
			return nil, nil, fmt.Errorf("%w (%s): %v", ErrUnsafeTemplateValue, p.Name, err)
		}
		cleanVals[p.Name] = val
	}
	return specByName, cleanVals, nil
}

func renderSafeValidationPreview(tpl string, specs []SQLTemplateParam, params map[string]string) (string, error) {
	specByName, cleanVals, err := validateTemplateParams(specs, params)
	if err != nil {
		return "", err
	}
	return expandTemplatePlaceholders(tpl, func(name string) (string, error) {
		spec, ok := specByName[name]
		if !ok {
			return "", fmt.Errorf("%w: unknown parameter %s", ErrUnsafeTemplateValue, name)
		}
		val, ok := cleanVals[name]
		if !ok {
			return "", fmt.Errorf("%w: %s", ErrMissingTemplateArg, name)
		}
		return formatValidationLiteral(spec.Type, val), nil
	})
}

func escapeSingleQuotes(val string) string {
	var b strings.Builder
	b.Grow(len(val) + 2)
	b.WriteByte('\'')
	for i := 0; i < len(val); i++ {
		if val[i] == '\'' {
			b.WriteString("''")
			continue
		}
		b.WriteByte(val[i])
	}
	b.WriteByte('\'')
	return b.String()
}

func formatValidationLiteral(paramType, val string) string {
	switch strings.ToLower(strings.TrimSpace(paramType)) {
	case "int", "integer", "bigint", "bool", "boolean", "float", "decimal":
		return val
	default:
		return escapeSingleQuotes(val)
	}
}

func renderParameterizedSQL(tpl string, specs []SQLTemplateParam, params map[string]string) (string, []any, error) {
	specByName, cleanVals, err := validateTemplateParams(specs, params)
	if err != nil {
		return "", nil, err
	}
	used := map[string]bool{}
	if _, err := expandTemplatePlaceholders(tpl, func(name string) (string, error) {
		if _, ok := specByName[name]; !ok {
			return "", fmt.Errorf("%w: unknown parameter %s", ErrUnsafeTemplateValue, name)
		}
		if _, ok := cleanVals[name]; !ok {
			return "", fmt.Errorf("%w: %s", ErrMissingTemplateArg, name)
		}
		used[name] = true
		return "", nil
	}); err != nil {
		return "", nil, err
	}
	posByName := make(map[string]int, len(used))
	var args []any
	for _, p := range specs {
		if !used[p.Name] {
			continue
		}
		args = append(args, typedTemplateArg(p.Type, cleanVals[p.Name]))
		posByName[p.Name] = len(args)
	}
	out, err := expandTemplatePlaceholders(tpl, func(name string) (string, error) {
		return fmt.Sprintf("$%d", posByName[name]), nil
	})
	if err != nil {
		return "", nil, err
	}
	return out, args, nil
}

func typedTemplateArg(paramType, val string) any {
	switch strings.ToLower(strings.TrimSpace(paramType)) {
	case "int", "integer", "bigint":
		if n, err := strconv.ParseInt(val, 10, 64); err == nil {
			return n
		}
	case "bool", "boolean":
		if b, err := strconv.ParseBool(val); err == nil {
			return b
		}
	}
	return val
}

func ValidateApprovedWriteSQL(rawSQL string, allowedTables ...string) error {
	trimmed := strings.TrimRight(strings.TrimSpace(rawSQL), "; \t\r\n")
	if trimmed == "" {
		return ErrDeleteAlwaysForbidden
	}
	tokens, err := tokenize(trimmed)
	if err != nil {
		return err
	}
	var flatBuf, codeBuf strings.Builder
	for _, tok := range tokens {
		if tok.kind == tokCode && strings.Contains(tok.raw, ";") {
			return ErrMultipleStmt
		}
		if tok.kind == tokCode {
			codeBuf.WriteString(tok.raw)
			codeBuf.WriteByte(' ')
		}
		if tok.kind == tokCode || tok.kind == tokIdent || tok.kind == tokString {
			flatBuf.WriteString(tok.raw)
			flatBuf.WriteByte(' ')
		}
	}
	for _, w := range strings.Fields(strings.ToLower(codeBuf.String())) {
		clean := strings.Trim(w, "(),;.")
		if _, banned := forbiddenWriteWords[clean]; banned {
			return fmt.Errorf("%w: %s", ErrDeleteAlwaysForbidden, clean)
		}
	}
	flat := strings.TrimSpace(flatBuf.String())
	target, isUpdate, ok := parseWriteTarget(flat)
	if !ok {
		return ErrDeleteAlwaysForbidden
	}
	allowed := make(map[string]struct{}, len(allowedTables))
	for _, t := range allowedTables {
		if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
			allowed[k] = struct{}{}
		}
	}
	if len(allowed) == 0 {
		return ErrEmptyAllowedTable
	}
	if _, ok := allowed[target]; !ok {
		return fmt.Errorf("%w: %s", ErrTableNotAllowed, target)
	}
	if isUpdate {
		if hasTopLevelSetOp(flat) {
			return ErrUpdateMissingWhere
		}
		whereClause := unwrapOuterParens(extractMainWhereClause(flat))
		if whereClause == "" || hasTopLevelKeyword(whereClause, "or") {
			return ErrUpdateMissingWhere
		}
	}
	return nil
}

func unwrapOuterParens(s string) string {
	for {
		s = strings.TrimSpace(s)
		if len(s) < 2 || s[0] != '(' || s[len(s)-1] != ')' {
			return s
		}
		if skipBalancedParens(s, 0) != len(s) {
			return s
		}
		s = s[1 : len(s)-1]
	}
}

func parseWriteTarget(flat string) (table string, isUpdate bool, ok bool) {
	fields := strings.Fields(flat)
	if len(fields) < 3 {
		return "", false, false
	}
	verb := strings.ToLower(fields[0])
	switch verb {
	case "update":
		return cleanTableIdent(fields[1]), true, true
	case "insert":
		if strings.ToLower(fields[1]) != "into" {
			return "", false, false
		}
		return cleanTableIdent(fields[2]), false, true
	default:
		return "", false, false
	}
}

func cleanTableIdent(raw string) string {
	s := strings.ToLower(strings.Trim(strings.TrimSpace(raw), `"`))
	if idx := strings.IndexByte(s, '('); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.LastIndexByte(s, '.'); idx >= 0 {
		s = s[idx+1:]
	}
	return strings.Trim(s, `"`)
}
