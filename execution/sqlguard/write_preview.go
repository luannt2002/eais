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

func renderSafeValidationPreview(tpl string, specs []SQLTemplateParam, params map[string]string) (string, error) {
	out := tpl
	for _, p := range specs {
		val := strings.TrimSpace(params[p.Name])
		if val == "" {
			if p.Required {
				return "", fmt.Errorf("%w: %s", ErrMissingTemplateArg, p.Name)
			}
			continue
		}
		if err := validateParamValue(p.Type, val); err != nil {
			return "", fmt.Errorf("%w (%s): %v", ErrUnsafeTemplateValue, p.Name, err)
		}
		ph := "{{" + p.Name + "}}"
		if !strings.Contains(out, ph) {
			continue
		}
		out = strings.ReplaceAll(out, ph, formatValidationLiteral(p.Type, val))
	}
	return out, nil
}

func formatValidationLiteral(paramType, val string) string {
	switch strings.ToLower(strings.TrimSpace(paramType)) {
	case "int", "integer", "bigint", "bool", "boolean", "float", "decimal":
		return val
	default:
		return "'" + strings.ReplaceAll(val, "'", "''") + "'"
	}
}

func renderParameterizedSQL(tpl string, specs []SQLTemplateParam, params map[string]string) (string, []any, error) {
	out := tpl
	var args []any
	for _, p := range specs {
		val := strings.TrimSpace(params[p.Name])
		if val == "" {
			if p.Required {
				return "", nil, fmt.Errorf("%w: %s", ErrMissingTemplateArg, p.Name)
			}
			continue
		}
		if err := validateParamValue(p.Type, val); err != nil {
			return "", nil, fmt.Errorf("%w (%s): %v", ErrUnsafeTemplateValue, p.Name, err)
		}
		ph := "{{" + p.Name + "}}"
		if !strings.Contains(out, ph) {
			continue
		}
		args = append(args, typedTemplateArg(p.Type, val))
		out = strings.ReplaceAll(out, ph, fmt.Sprintf("$%d", len(args)))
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
	if len(allowedTables) > 0 {
		allowed := make(map[string]struct{}, len(allowedTables))
		for _, t := range allowedTables {
			if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
				allowed[k] = struct{}{}
			}
		}
		if _, ok := allowed[target]; !ok {
			return fmt.Errorf("%w: %s", ErrTableNotAllowed, target)
		}
	}
	if isUpdate {
		if hasTopLevelSetOp(flat) {
			return ErrUpdateMissingWhere
		}
		whereClause := extractMainWhereClause(flat)
		if whereClause == "" || hasTopLevelKeyword(whereClause, "or") {
			return ErrUpdateMissingWhere
		}
	}
	return nil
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
