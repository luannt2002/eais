package sqlguard

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
)

var (
	ErrEmptyQuestion     = errors.New("sqlguard: question is required for SQL generation")
	ErrEmptyAllowedTable = errors.New("sqlguard: at least one allowed table is required")
	ErrSchemaEmpty       = errors.New("sqlguard: no whitelisted tables found in schema")
	ErrTableNotAllowed   = errors.New("sqlguard: generated SQL references table outside whitelist")
	ErrNoGenerator       = errors.New("sqlguard: SQL generator is not configured")
)

const nl2sqlSystemPrompt = `You are a strict PostgreSQL read-only SQL generator.
Generate ONLY ONE safe PostgreSQL SELECT (or WITH ... SELECT) query using ONLY the tables, columns, joins, enum values, and business rules listed in the provided Semantic Model.
When counting distinct entities across 1-to-many joins, ALWAYS use COUNT(DISTINCT <entity_alias>.id) to prevent row fan-out.
NEVER generate INSERT, UPDATE, DELETE, DROP, ALTER, TRUNCATE, GRANT, REVOKE, semicolons, or pg_catalog/system function calls.
Return ONLY a JSON object: {"sql":"SELECT ..."}`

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

type ReadOnlyRunner interface {
	QueryReadOnly(ctx context.Context, sql string) ([]string, []map[string]any, error)
}

type NL2SQLRequest struct {
	Question      string   `json:"question"`
	AllowedTables []string `json:"allowed_tables"`
	MaxLimit      int      `json:"max_limit,omitempty"`
	DryRun        bool     `json:"dry_run"`
}

type NL2SQLResult struct {
	SQL      string           `json:"sql"`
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
		BusinessRules:    snap.BusinessRules,
		VerifiedExamples: snap.VerifiedExamples,
	}
	for _, tbl := range snap.Tables {
		if _, ok := allowed[strings.ToLower(strings.TrimSpace(tbl.Name))]; !ok {
			continue
		}
		var safeCols []ColumnSchema
		for _, col := range tbl.Columns {
			if IsSensitiveColumn(col.Name) {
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
		if okFrom && okTo && !IsSensitiveColumn(rel.FromColumn) && !IsSensitiveColumn(rel.ToColumn) {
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
		fmt.Fprintf(&sb, "CATALOG_CONTEXT: %s\n", snap.CatalogName)
	}
	sb.WriteString("ALLOWED_DATABASE_SCHEMA:\n")
	for _, tbl := range snap.Tables {
		fmt.Fprintf(&sb, "- TABLE %s", tbl.Name)
		if tbl.Description != "" {
			fmt.Fprintf(&sb, " (%s)", tbl.Description)
		}
		sb.WriteString(":\n")
		for _, col := range tbl.Columns {
			fmt.Fprintf(&sb, "    * %s %s", col.Name, col.DataType)
			if col.Unit != "" {
				fmt.Fprintf(&sb, " [unit=%s]", col.Unit)
			}
			if col.Description != "" {
				fmt.Fprintf(&sb, " — %s", col.Description)
			}
			if len(col.EnumValues) > 0 {
				keys := make([]string, 0, len(col.EnumValues))
				for k := range col.EnumValues {
					keys = append(keys, k)
				}
				slices.Sort(keys)
				sb.WriteString(" [enum: ")
				for i, k := range keys {
					if i > 0 {
						sb.WriteString(", ")
					}
					fmt.Fprintf(&sb, "%s=%s", k, col.EnumValues[k])
				}
				sb.WriteByte(']')
			}
			sb.WriteByte('\n')
		}
	}
	if len(snap.Relationships) > 0 {
		sb.WriteString("ALLOWED_JOIN_PATHS:\n")
		for _, r := range snap.Relationships {
			fmt.Fprintf(&sb, "- %s.%s = %s.%s", r.FromTable, r.FromColumn, r.ToTable, r.ToColumn)
			if r.Kind != "" {
				fmt.Fprintf(&sb, " (%s)", r.Kind)
			}
			sb.WriteByte('\n')
		}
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
		limit := min(len(snap.VerifiedExamples), 6)
		for _, ex := range snap.VerifiedExamples[:limit] {
			fmt.Fprintf(&sb, "- Q: %s => SQL: %s\n", strings.TrimSpace(ex.Question), strings.TrimSpace(ex.SQL))
		}
	}
	return sb.String()
}

func ExtractGeneratedSQL(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(s, "```json")
	s = strings.TrimPrefix(s, "```sql")
	s = strings.TrimPrefix(s, "```")
	s = strings.TrimSuffix(s, "```")
	s = strings.TrimSpace(s)
	var obj struct {
		SQL string `json:"sql"`
	}
	if err := json.Unmarshal([]byte(s), &obj); err == nil && strings.TrimSpace(obj.SQL) != "" {
		return strings.TrimSpace(obj.SQL)
	}
	if first := strings.IndexByte(s, '{'); first >= 0 {
		if last := strings.LastIndexByte(s, '}'); last > first {
			if err := json.Unmarshal([]byte(s[first:last+1]), &obj); err == nil && strings.TrimSpace(obj.SQL) != "" {
				return strings.TrimSpace(obj.SQL)
			}
		}
	}
	return s
}

func GenerateAndValidateSQL(ctx context.Context, req NL2SQLRequest, snap SchemaSnapshot, gen SQLGenerator, runner ReadOnlyRunner) (NL2SQLResult, error) {
	q := strings.TrimSpace(req.Question)
	if q == "" {
		return NL2SQLResult{}, ErrEmptyQuestion
	}
	if len(req.AllowedTables) == 0 {
		return NL2SQLResult{}, ErrEmptyAllowedTable
	}
	if gen == nil {
		return NL2SQLResult{}, ErrNoGenerator
	}
	filtered := FilterSchema(snap, req.AllowedTables)
	if len(filtered.Tables) == 0 {
		return NL2SQLResult{}, ErrSchemaEmpty
	}
	allowedSet := make(map[string]struct{}, len(filtered.Tables))
	for _, tbl := range filtered.Tables {
		allowedSet[strings.ToLower(strings.TrimSpace(tbl.Name))] = struct{}{}
	}
	limit := req.MaxLimit
	if limit <= 0 || limit > MaxLimit {
		limit = DefaultLimit
	}

	sensitiveByTable := collectSensitiveColumns(snap)
	basePrompt := FormatSchemaPrompt(filtered) + "\nUSER_QUESTION: " + q
	var prep PreparedQuery
	var lastErr error
	attempts := 0
	for attempt := 1; attempt <= 2; attempt++ {
		attempts = attempt
		prompt := basePrompt
		if lastErr != nil {
			prompt += fmt.Sprintf("\nPREVIOUS_SQL_REJECTED: %s\nFix the query using ONLY allowed tables and valid read-only PostgreSQL SELECT syntax.", lastErr.Error())
		}
		rawOut, err := gen.GenerateSQL(ctx, nl2sqlSystemPrompt, prompt)
		if err != nil {
			return NL2SQLResult{}, err
		}
		prep, lastErr = validateCandidateSQL(ExtractGeneratedSQL(rawOut), allowedSet, limit)
		if lastErr == nil && prep.HasStar {
			lastErr = CheckStarAgainstTables(prep.Tables, sensitiveByTable)
		}
		if lastErr == nil {
			break
		}
		if errors.Is(lastErr, ErrNonReadOnly) || errors.Is(lastErr, ErrForbiddenKeyword) || errors.Is(lastErr, ErrMultipleStmt) {
			break
		}
	}
	if lastErr != nil {
		return NL2SQLResult{}, lastErr
	}

	safeSQL := WrapReadOnlyLimit(prep.SQL, limit, MaxLimit)
	res := NL2SQLResult{
		SQL:      safeSQL,
		Tables:   prep.Tables,
		Attempts: attempts,
		DryRun:   req.DryRun || runner == nil,
	}
	if res.DryRun {
		return res, nil
	}
	cols, rows, err := runner.QueryReadOnly(ctx, safeSQL)
	if err != nil {
		return NL2SQLResult{}, err
	}
	scrubbed := make([]map[string]any, 0, len(rows))
	for _, row := range rows {
		scrubbed = append(scrubbed, StripSensitiveRow(row))
	}
	res.Columns = cols
	res.Rows = scrubbed
	res.RowCount = len(scrubbed)
	return res, nil
}
