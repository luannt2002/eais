package nl2sql

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

var (
	ErrEmptyQuestion = errors.New("nl2sql: question is required for SQL generation")
	ErrSchemaEmpty   = errors.New("nl2sql: no whitelisted tables found in schema")
	ErrNoGenerator   = errors.New("nl2sql: SQL generator is not configured")
)

const nl2sqlSystemPrompt = `You are a strict PostgreSQL read-only SQL generator.
Generate ONLY ONE safe PostgreSQL SELECT (or WITH ... SELECT) query using ONLY the tables, columns, joins, enum values, and business rules listed in the provided Semantic Model.
Use the MINIMUM number of tables needed; NEVER join extra tables if the question can be answered from a single table.
NEVER use SELECT *; ALWAYS list explicit non-sensitive column names and accurate aliases matching the counted entity.
When counting distinct entities across 1-to-many joins, ALWAYS use COUNT(DISTINCT <entity_alias>.id) to prevent row fan-out.
NEVER chain two FILTER (...) clauses on the same aggregate; combine conditions into ONE FILTER (WHERE cond1 AND cond2).
When using CTEs, ensure the final SELECT actually returns every requested metric/row from the CTEs rather than leaving CTEs unused.
For relative dates, ALWAYS use Asia/Ho_Chi_Minh (+07:00) bounds; for tables with a deleted column, ALWAYS filter (deleted = false OR deleted IS NULL).
For PostgreSQL identifiers containing uppercase letters (camelCase/PascalCase like "deletedAt", "ownerId"), ALWAYS wrap them in double quotes.
NEVER use $1 or $2 parameters; ALWAYS inline concrete literal values (e.g. WHERE status = 'active').
NEVER generate INSERT, UPDATE, DELETE, DROP, ALTER, TRUNCATE, GRANT, REVOKE, semicolons, or pg_catalog/system functions.
Return ONLY a JSON object with no prose: {"sql":"SELECT ...","logic":"1-2 concise Vietnamese sentences explaining exact joins, filters, date bounds, and edge cases used in this query"}`

type ColumnSchema struct {
	Name        string            `json:"name"`
	DataType    string            `json:"data_type"`
	Description string            `json:"description,omitempty"`
	Unit        string            `json:"unit,omitempty"`
	EnumValues  map[string]string `json:"enum_values,omitempty"`
}

type TableSchema struct {
	Name        string         `json:"name"`
	Description string         `json:"description,omitempty"`
	Columns     []ColumnSchema `json:"columns"`
}

type JoinRelation struct {
	FromTable  string `json:"from_table"`
	FromColumn string `json:"from_column"`
	ToTable    string `json:"to_table"`
	ToColumn   string `json:"to_column"`
	Kind       string `json:"kind,omitempty"`
}

type VerifiedSQLExample struct {
	Question string `json:"question"`
	SQL      string `json:"sql"`
}

type SchemaSnapshot struct {
	CatalogName      string               `json:"catalog_name,omitempty"`
	Tables           []TableSchema        `json:"tables"`
	Relationships    []JoinRelation       `json:"relationships,omitempty"`
	BusinessRules    []string             `json:"business_rules,omitempty"`
	VerifiedExamples []VerifiedSQLExample `json:"verified_examples,omitempty"`
}

type SQLGenerator interface {
	GenerateSQL(ctx context.Context, systemPrompt, userPrompt string) (string, error)
}

func schemaTableColumns(snap SchemaSnapshot) map[string][]string {
	out := make(map[string][]string, len(snap.Tables))
	for _, t := range snap.Tables {
		cols := make([]string, 0, len(t.Columns))
		for _, c := range t.Columns {
			cols = append(cols, c.Name)
		}
		out[t.Name] = cols
	}
	return out
}

type NL2SQLRequest struct {
	Question         string            `json:"question"`
	AllowedTables    []string          `json:"allowed_tables"`
	SensitiveColumns []string          `json:"sensitive_columns,omitempty"`
	RowScopeFilters  map[string]string `json:"row_scope_filters,omitempty"`
	MaxLimit         int               `json:"max_limit,omitempty"`
	DryRun           bool              `json:"dry_run"`
}

type NL2SQLResult struct {
	SQL      string           `json:"sql"`
	Logic    string           `json:"logic,omitempty"`
	Tables   []string         `json:"tables"`
	Columns  []string         `json:"columns,omitempty"`
	Rows     []map[string]any `json:"rows,omitempty"`
	RowCount int              `json:"row_count"`
	Attempts int              `json:"attempts"`
	DryRun   bool             `json:"dry_run"`
}

func FilterSchema(snap SchemaSnapshot, allowedTables []string) SchemaSnapshot {
	allowed := make(map[string]struct{}, len(allowedTables))
	for _, t := range allowedTables {
		if k := strings.ToLower(strings.TrimSpace(t)); k != "" {
			allowed[k] = struct{}{}
		}
	}
	out := SchemaSnapshot{
		CatalogName:      strings.TrimSpace(snap.CatalogName),
		BusinessRules:    filterBusinessRules(snap.BusinessRules, snap.Tables, allowed),
		VerifiedExamples: filterVerifiedExamples(snap.VerifiedExamples, allowed),
	}
	for _, tbl := range snap.Tables {
		if _, ok := allowed[strings.ToLower(strings.TrimSpace(tbl.Name))]; !ok {
			continue
		}
		var safeCols []ColumnSchema
		for _, col := range tbl.Columns {
			if sqlguard.IsSensitiveColumn(col.Name) {
				continue
			}
			safeCols = append(safeCols, col)
		}
		if len(safeCols) > 0 {
			out.Tables = append(out.Tables, TableSchema{Name: tbl.Name, Description: tbl.Description, Columns: safeCols})
		}
	}
	for _, rel := range snap.Relationships {
		_, okFrom := allowed[strings.ToLower(strings.TrimSpace(rel.FromTable))]
		_, okTo := allowed[strings.ToLower(strings.TrimSpace(rel.ToTable))]
		if okFrom && okTo && !sqlguard.IsSensitiveColumn(rel.FromColumn) && !sqlguard.IsSensitiveColumn(rel.ToColumn) {
			out.Relationships = append(out.Relationships, rel)
		}
	}
	return out
}
func MergeSchemaSemantic(base, overlay SchemaSnapshot) SchemaSnapshot {
	if len(base.Tables) == 0 {
		return overlay
	}
	merged := SchemaSnapshot{
		CatalogName:      overlay.CatalogName,
		Relationships:    append([]JoinRelation(nil), base.Relationships...),
		BusinessRules:    overlay.BusinessRules,
		VerifiedExamples: overlay.VerifiedExamples,
	}
	if merged.CatalogName == "" {
		merged.CatalogName = base.CatalogName
	}
	overlayTables := make(map[string]TableSchema, len(overlay.Tables))
	for _, tbl := range overlay.Tables {
		overlayTables[strings.ToLower(strings.TrimSpace(tbl.Name))] = tbl
	}
	for _, tbl := range base.Tables {
		ov, hasOv := overlayTables[strings.ToLower(strings.TrimSpace(tbl.Name))]
		if !hasOv {
			merged.Tables = append(merged.Tables, tbl)
			continue
		}
		if ov.Description != "" {
			tbl.Description = ov.Description
		}
		ovCols := make(map[string]ColumnSchema, len(ov.Columns))
		for _, c := range ov.Columns {
			ovCols[strings.ToLower(strings.TrimSpace(c.Name))] = c
		}
		for i, c := range tbl.Columns {
			if oc, ok := ovCols[strings.ToLower(strings.TrimSpace(c.Name))]; ok {
				if oc.Description != "" {
					tbl.Columns[i].Description = oc.Description
				}
				if oc.Unit != "" {
					tbl.Columns[i].Unit = oc.Unit
				}
				if len(oc.EnumValues) > 0 {
					tbl.Columns[i].EnumValues = oc.EnumValues
				}
			}
		}
		merged.Tables = append(merged.Tables, tbl)
	}
	merged.Relationships = append(merged.Relationships, overlay.Relationships...)
	return merged
}
func FormatSchemaPrompt(snap SchemaSnapshot) string {
	var sb strings.Builder
	if snap.CatalogName != "" {
		fmt.Fprintf(&sb, "CATALOG: %s\n", snap.CatalogName)
	}
	sb.WriteString("ALLOWED_DATABASE_SCHEMA:\n")
	for _, tbl := range snap.Tables {
		fmt.Fprintf(&sb, "- %s", tbl.Name)
		if tbl.Description != "" {
			fmt.Fprintf(&sb, " (%s)", tbl.Description)
		}
		sb.WriteString(": ")
		for idx, col := range tbl.Columns {
			if idx > 0 {
				sb.WriteString(", ")
			}
			fmt.Fprintf(&sb, "%s(%s", col.Name, col.DataType)
			if col.Unit != "" {
				fmt.Fprintf(&sb, ",%s", col.Unit)
			}
			if len(col.EnumValues) > 0 {
				keys := make([]string, 0, len(col.EnumValues))
				for k := range col.EnumValues {
					keys = append(keys, k)
				}
				slices.Sort(keys)
				limit := min(len(keys), DefaultMaxEnumSamples)
				sb.WriteString(" enum:")
				for i, k := range keys[:limit] {
					if i > 0 {
						sb.WriteByte('|')
					}
					fmt.Fprintf(&sb, "%s=%s", k, col.EnumValues[k])
				}
				if len(keys) > limit {
					sb.WriteString("|...")
				}
			}
			sb.WriteByte(')')
		}
		sb.WriteByte('\n')
	}
	if len(snap.Relationships) > 0 {
		sb.WriteString("ALLOWED_JOIN_PATHS: ")
		for i, r := range snap.Relationships {
			if i > 0 {
				sb.WriteString("; ")
			}
			fmt.Fprintf(&sb, "%s.%s=%s.%s", r.FromTable, r.FromColumn, r.ToTable, r.ToColumn)
			if r.Kind != "" {
				fmt.Fprintf(&sb, "(%s)", r.Kind)
			}
		}
		sb.WriteByte('\n')
	}
	if len(snap.BusinessRules) > 0 {
		sb.WriteString("BUSINESS_RULES:\n")
		for _, rule := range snap.BusinessRules {
			if s := strings.TrimSpace(rule); s != "" {
				fmt.Fprintf(&sb, "- %s\n", s)
			}
		}
	}
	if len(snap.VerifiedExamples) > 0 {
		sb.WriteString("VERIFIED_SQL_EXAMPLES:\n")
		limit := min(len(snap.VerifiedExamples), 4)
		for _, ex := range snap.VerifiedExamples[:limit] {
			fmt.Fprintf(&sb, "- Q: %s => %s\n", strings.TrimSpace(ex.Question), strings.TrimSpace(ex.SQL))
		}
	}
	return sb.String()
}
func GenerateAndValidateSQL(ctx context.Context, req NL2SQLRequest, snap SchemaSnapshot, gen SQLGenerator, runner sqlguard.ReadOnlyRunner) (NL2SQLResult, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return NL2SQLResult{}, ErrEmptyQuestion
	}
	if len(req.AllowedTables) == 0 {
		return NL2SQLResult{}, sqlguard.ErrEmptyAllowedTable
	}
	if gen == nil {
		return NL2SQLResult{}, ErrNoGenerator
	}
	filtered := FilterSchemaWithSensitive(snap, req.AllowedTables, req.SensitiveColumns)
	if len(filtered.Tables) == 0 {
		return NL2SQLResult{}, ErrSchemaEmpty
	}
	allowedSet := make(map[string]struct{}, len(filtered.Tables))
	for _, tbl := range filtered.Tables {
		allowedSet[strings.ToLower(strings.TrimSpace(tbl.Name))] = struct{}{}
	}
	limit := req.MaxLimit
	if limit <= 0 || limit > sqlguard.MaxLimit {
		limit = sqlguard.DefaultLimit
	}
	sensitiveByTable := sqlguard.CollectSensitiveColumns(schemaTableColumns(snap))
	sysPrompt := nl2sqlSystemPrompt + "\n\n" + FormatSchemaPromptWithBudget(filtered, DefaultMaxSchemaPromptChars)
	basePrompt := "USER_QUESTION: " + q
	var prep sqlguard.PreparedQuery
	var lastErr error
	var lastSQL string
	var lastLogic string
	attempts := 0
	for attempt := 1; attempt <= 3; attempt++ {
		attempts = attempt
		prompt := basePrompt
		if lastErr != nil {
			if lastSQL != "" {
				prompt += "\nPREVIOUS_REJECTED_SQL: " + lastSQL
			}
			prompt += fmt.Sprintf("\nPREVIOUS_SQL_REJECTED: %s\n%s", lastErr.Error(), sqlguard.RepairHint(lastErr))
		}
		rawOut, err := gen.GenerateSQL(ctx, sysPrompt, prompt)
		if err != nil {
			return NL2SQLResult{}, err
		}
		lastSQL, lastLogic = sqlguard.ExtractGeneratedPlan(rawOut)
		lastSQL = quoteMixedCaseIdentifiers(lastSQL, filtered)
		prep, lastErr = sqlguard.ValidateCandidateSQL(lastSQL, allowedSet, limit)
		if lastErr == nil && prep.HasStar {
			lastErr = sqlguard.CheckStarAgainstTables(prep.Tables, sensitiveByTable)
		}
		if lastErr == nil && sqlguard.HasSelectWildcard(prep.SQL) {
			lastErr = sqlguard.ErrStarSelectForbidden
		}
		if lastErr == nil && len(req.SensitiveColumns) > 0 {
			lastErr = sqlguard.CheckExtraSensitiveColumns(prep.SQL, req.SensitiveColumns)
		}
		if lastErr == nil && len(req.RowScopeFilters) > 0 {
			lastErr = sqlguard.VerifyRowScope(prep.SQL, req.RowScopeFilters)
		}
		if lastErr == nil {
			if lastErr = checkSemanticGuardrails(prep.SQL, prep.Tables, filtered); lastErr == nil {
				lastErr = sqlguard.ExplainIfSupported(ctx, runner, sqlguard.WrapReadOnlyLimit(prep.SQL, limit, sqlguard.MaxLimit))
			}
		}
		if lastErr == nil {
			break
		}
		if errors.Is(lastErr, sqlguard.ErrForbiddenKeyword) || errors.Is(lastErr, sqlguard.ErrMultipleStmt) {
			break
		}
	}
	if lastErr != nil {
		return NL2SQLResult{}, lastErr
	}

	safeSQL := sqlguard.WrapReadOnlyLimit(prep.SQL, limit, sqlguard.MaxLimit)
	res := NL2SQLResult{SQL: safeSQL, Logic: lastLogic, Tables: prep.Tables, Attempts: attempts, DryRun: req.DryRun || runner == nil}
	if res.DryRun {
		return res, nil
	}
	cols, rows, err := runner.QueryReadOnly(ctx, safeSQL)
	if err != nil {
		return NL2SQLResult{}, err
	}
	scrubbed := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		scrubbed = append(scrubbed, sqlguard.StripSensitiveRowWithExtra(row, req.SensitiveColumns))
	}
	res.Columns, res.Rows, res.RowCount = cols, scrubbed, len(scrubbed)
	return res, nil
}
