package nl2sql

import (
	"errors"
	"fmt"
	"strings"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

func (p SQLPack) Validate() error {
	allowedSet := make(map[string]struct{}, len(p.AllowedTables))
	for _, t := range p.AllowedTables {
		if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
			allowedSet[k] = struct{}{}
		}
	}
	if len(allowedSet) == 0 {
		return sqlguard.ErrEmptyAllowedTable
	}
	if _, err := sqlguard.ParseWritePolicy(string(p.WritePolicy)); err != nil {
		return err
	}
	for _, rel := range p.Relationships {
		from := strings.ToLower(strings.TrimSpace(rel.FromTable))
		to := strings.ToLower(strings.TrimSpace(rel.ToTable))
		if from != "" {
			if _, ok := allowedSet[from]; !ok {
				return fmt.Errorf("%w: relationship from_table %s", sqlguard.ErrTableNotAllowed, rel.FromTable)
			}
		}
		if to != "" {
			if _, ok := allowedSet[to]; !ok {
				return fmt.Errorf("%w: relationship to_table %s", sqlguard.ErrTableNotAllowed, rel.ToTable)
			}
		}
	}
	for _, rule := range p.RowScopeRules {
		col := strings.ToLower(strings.TrimSpace(rule.Column))
		if dot := strings.IndexByte(col, '.'); dot > 0 {
			tbl := col[:dot]
			if _, ok := allowedSet[tbl]; !ok {
				return fmt.Errorf("%w: row_scope_rule table %s", sqlguard.ErrTableNotAllowed, tbl)
			}
		}
	}
	for _, tpl := range p.SQLTemplates {
		if strings.TrimSpace(tpl.ID) == "" || strings.TrimSpace(tpl.SQLTemplate) == "" {
			return errors.New("nl2sql: template id and sql_template are required")
		}
		sampleSQL := renderTemplateSampleForValidation(tpl)
		if _, err := sqlguard.ValidateSQLWithPolicy(sampleSQL, sqlguard.WritePolicyReadOnly, p.AllowedTables, sqlguard.DefaultLimit, p.SensitiveColumns...); err != nil {
			return fmt.Errorf("template %s: %w", tpl.ID, err)
		}
	}
	return nil
}

func renderTemplateSampleForValidation(tpl SQLReportTemplate) string {
	out := tpl.SQLTemplate
	for _, param := range tpl.Parameters {
		ph := "{{" + param.Name + "}}"
		if !strings.Contains(out, ph) {
			continue
		}
		var sample string
		switch strings.ToLower(strings.TrimSpace(param.Type)) {
		case "int", "integer", "bigint", "float", "decimal":
			sample = "1"
		case "bool", "boolean":
			sample = "true"
		case "date":
			sample = "'2026-01-01'"
		default:
			sample = "'sample'"
		}
		out = strings.ReplaceAll(out, ph, sample)
	}
	return out
}

func ExtractRowScopeFilters(rules []RowScopeRule, attrs map[string]string) map[string]string {
	var out map[string]string
	for _, rule := range rules {
		val := strings.TrimSpace(attrs[rule.Claim])
		col := strings.TrimSpace(rule.Column)
		if val == "" || col == "" {
			continue
		}
		if out == nil {
			out = make(map[string]string)
		}
		out[col] = val
	}
	return out
}
