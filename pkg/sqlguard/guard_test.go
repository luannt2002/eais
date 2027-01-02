package sqlguard

import (
	"errors"
	"strings"
	"testing"
)

func TestPrepareAllowsReadOnlyAndBindsTemplates(t *testing.T) {
	q, err := Prepare(`SELECT id, name FROM orders WHERE status = ${status} AND code ILIKE '%${prefix}%'`, Options{})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	if !strings.Contains(q.SQL, "$1") || !strings.Contains(q.SQL, "('%' || $2::text || '%')") {
		t.Fatalf("unexpected bound SQL: %s", q.SQL)
	}
	if len(q.Expressions) != 2 || q.Expressions[0] != "status" || q.Expressions[1] != "prefix" {
		t.Fatalf("unexpected expressions: %+v", q.Expressions)
	}
	wrapped := WrapReadOnlyLimit(q.SQL, 50, 1000)
	if !strings.HasSuffix(wrapped, "LIMIT 51") {
		t.Fatalf("unexpected wrapped limit: %s", wrapped)
	}
}

func TestPrepareBlocksAttacksAndEscapeBypass(t *testing.T) {
	cases := []struct {
		name string
		sql  string
		want error
	}{
		{"drop_table", "DROP TABLE users", ErrNonReadOnly},
		{"stacked_query", "SELECT 1; DELETE FROM users", ErrMultipleStmt},
		{"cte_delete", "WITH d AS (DELETE FROM orders RETURNING id) SELECT * FROM d", ErrForbiddenKeyword},
		{"for_update", "SELECT id FROM orders FOR UPDATE", ErrForbiddenKeyword},
		{"pg_sleep", "SELECT pg_sleep(10)", ErrForbiddenFunc},
		{"row_to_json", "SELECT row_to_json(u) FROM users u", ErrForbiddenFunc},
		{"pg_authid", "SELECT * FROM pg_authid", ErrForbiddenTable},
		{"sensitive_col", "SELECT id, password_hash FROM users", ErrSensitiveColumn},
		{"unicode_ident", `SELECT U&"\0070assword" FROM users`, ErrSensitiveColumn},
		{"raw_placeholder", "SELECT id FROM orders WHERE id = $1", ErrRawPlaceholder},
		{"escape_string_smuggle", `SELECT E'hello\\'; DROP TABLE x`, ErrMultipleStmt},
		{"escape_string_unclosed", `SELECT E'hello\'`, ErrUnclosedToken},
		{"param_in_ident", `SELECT "${col}" FROM orders`, ErrInvalidParamCtx},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Prepare(tc.sql, Options{BlockedTables: map[string]struct{}{"audit_secrets": {}}})
			if err == nil {
				t.Fatalf("expected error %v for %q", tc.want, tc.sql)
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("got error %v, want %v", err, tc.want)
			}
		})
	}
}

func TestCheckStarAndStripSensitiveRow(t *testing.T) {
	q, err := Prepare("WITH cte AS (SELECT * FROM users) SELECT * FROM cte, orders", Options{})
	if err != nil {
		t.Fatalf("Prepare: %v", err)
	}
	err = CheckStarAgainstTables(q.Tables, map[string][]string{"users": {"password_hash"}})
	if !errors.Is(err, ErrSensitiveColumn) {
		t.Fatalf("expected ErrSensitiveColumn on CTE SELECT * with sensitive table, got %v", err)
	}
	cleaned := StripSensitiveRow(map[string]any{
		"id":            1,
		"status_cookie": "ok",
		"total_tokens":  500,
		"api_key":       "secret",
		"nested":        map[string]any{"password": "hidden", "title": "safe"},
	})
	if _, leaked := cleaned["api_key"]; leaked {
		t.Fatal("expected api_key to be stripped")
	}
	if cleaned["status_cookie"] != "ok" || cleaned["total_tokens"] != 500 {
		t.Fatal("expected allowlisted columns to be preserved")
	}
	nested := cleaned["nested"].(map[string]any)
	if _, leaked := nested["password"]; leaked {
		t.Fatal("expected nested password to be stripped")
	}
}

func TestPrepareBlocksPostgresExfiltrationBypasses(t *testing.T) {
	blocked := []struct {
		name string
		sql  string
	}{
		{"whole row text cast", "SELECT u::text FROM users u"},
		{"cast as jsonb", "SELECT CAST(u AS jsonb) FROM users u"},
		{"json_agg", "SELECT json_agg(u) FROM users u"},
		{"current_setting", "SELECT current_setting('eais.tenant_id')"},
		{"information_schema", "SELECT table_name FROM information_schema.tables"},
		{"pg_class", "SELECT relname FROM pg_class"},
	}
	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Prepare(tc.sql, Options{}); err == nil {
				t.Fatalf("expected %q to be blocked, got nil error", tc.sql)
			}
		})
	}

	pq, err := Prepare("SELECT * FROM ONLY users", Options{})
	if err != nil {
		t.Fatalf("Prepare(FROM ONLY users): %v", err)
	}
	if err := CheckStarAgainstTables(pq.Tables, map[string][]string{"users": {"password_hash"}}); err == nil {
		t.Fatalf("expected FROM ONLY users to extract table 'users' and block SELECT *, tables=%v", pq.Tables)
	}

	pqExtract, err := Prepare("SELECT EXTRACT(DAY FROM created_at) AS d, COUNT(id) FROM orders GROUP BY d", Options{})
	if err != nil {
		t.Fatalf("Prepare(EXTRACT): %v", err)
	}
	if len(pqExtract.Tables) != 1 || pqExtract.Tables[0] != "orders" {
		t.Fatalf("expected only table 'orders' from EXTRACT query, got %v", pqExtract.Tables)
	}
}

func TestColumnGuardValidatesQualifiedColumns(t *testing.T) {
	tableCols := map[string][]string{
		"bots":  {"id", "name"},
		"convs": {"id", "bot_id"},
		"msgs":  {"id", "conv_id", "deleted"},
	}
	if err := ValidateQualifiedColumns("SELECT b.id, m.missing_col FROM bots b JOIN msgs m ON m.conv_id = b.id", tableCols); err == nil {
		t.Fatalf("expected error for unknown column m.missing_col")
	}
	if err := ValidateQualifiedColumns("SELECT b.id, b.name FROM bots b", tableCols); err != nil {
		t.Fatalf("unexpected error for valid columns: %v", err)
	}
}

func TestPrepareBlocksExtendedRowCastAndFormatBypasses(t *testing.T) {
	blocked := []struct {
		name string
		sql  string
	}{
		{name: "character_varying_cast", sql: "SELECT t::character varying FROM orders t"},
		{name: "bpchar_cast", sql: "SELECT t::bpchar FROM orders t"},
		{name: "name_cast", sql: "SELECT t::name FROM orders t"},
		{name: "ansi_cast_character_varying", sql: "SELECT CAST(t AS character varying) FROM orders t"},
		{name: "format_row_leak", sql: "SELECT format('%s', t) FROM orders t"},
		{name: "concat_row_leak", sql: "SELECT concat(t) FROM orders t"},
		{name: "concat_ws_row_leak", sql: "SELECT concat_ws(',', t) FROM orders t"},
		{name: "record_out_row_leak", sql: "SELECT record_out(t) FROM orders t"},
	}
	for _, tc := range blocked {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Prepare(tc.sql, Options{}); err == nil {
				t.Fatalf("expected %q to be blocked by sqlguard", tc.sql)
			}
		})
	}
	if _, err := Prepare("SELECT id, total FROM orders WHERE id = ${id}", Options{}); err != nil {
		t.Fatalf("expected clean SELECT to pass, got %v", err)
	}
}

func TestSQLGuardLexerDollarQuotesCommentsAndLimitWrapping(t *testing.T) {
	t.Run("WrapReadOnlyLimitClampsBounds", func(t *testing.T) {
		qDefault := WrapReadOnlyLimit("SELECT id FROM orders", 0, 0)
		if !strings.Contains(qDefault, "LIMIT 101") {
			t.Fatalf("expected default limit+1 (101), got %q", qDefault)
		}
		qMax := WrapReadOnlyLimit("SELECT id FROM orders", 50000, 200)
		if !strings.Contains(qMax, "LIMIT 201") {
			t.Fatalf("expected capped maxLimit+1 (201), got %q", qMax)
		}
	})

	t.Run("CheckStarAgainstTablesBlocksSensitiveAndAllowsClean", func(t *testing.T) {
		sens := map[string][]string{"users": {"password_hash"}}
		if err := CheckStarAgainstTables([]string{"orders"}, sens); err != nil {
			t.Fatalf("clean table should pass: %v", err)
		}
		if err := CheckStarAgainstTables([]string{"USERS"}, sens); !errors.Is(err, ErrSensitiveColumn) {
			t.Fatalf("sensitive table SELECT * must fail with ErrSensitiveColumn, got %v", err)
		}
	})

	t.Run("StripSensitiveRowNestedSlicesMapsAndNil", func(t *testing.T) {
		if got := StripSensitiveRow(nil); got != nil {
			t.Fatalf("nil row must stay nil")
		}
		row := map[string]any{
			"id":            1,
			"password_hash": "secret",
			"items": []any{
				map[string]any{"name": "ok", "api_key": "leaked-key"},
				"plain-string",
			},
		}
		clean := StripSensitiveRow(row)
		if _, exists := clean["password_hash"]; exists {
			t.Fatalf("top-level sensitive key must be stripped")
		}
		items := clean["items"].([]any)
		nested := items[0].(map[string]any)
		if _, exists := nested["api_key"]; exists || nested["name"] != "ok" {
			t.Fatalf("nested sensitive key must be stripped while preserving safe fields: %+v", nested)
		}
	})

	t.Run("LexerHandlesDollarQuotesBlockCommentsAndEscapedQuotes", func(t *testing.T) {
		opts := Options{}
		res, err := Prepare(`SELECT id, "total_amount", $tag$DROP TABLE orders; -- safe literal$tag$, 'it''s ok' /* block comment */ FROM orders -- line comment`, opts)
		if err != nil {
			t.Fatalf("valid SELECT with dollar-quoted literal and comments should pass: %v", err)
		}
		if len(res.Tables) != 1 || res.Tables[0] != "orders" {
			t.Fatalf("expected orders table extracted, got %v", res.Tables)
		}

		if _, err := Prepare(`SELECT $bad$unterminated FROM orders`, opts); err == nil {
			t.Fatalf("unterminated dollar quote must fail-closed")
		}
		if _, err := Prepare(`SELECT 1 /* unterminated comment FROM orders`, opts); err == nil {
			t.Fatalf("unterminated block comment must fail-closed")
		}
	})
}

func TestPrepareQuotedSchemaTableAndDeepStripFailClosed(t *testing.T) {
	for _, q := range []string{
		`SELECT * FROM public."users"`,
		`SELECT * FROM "public"."users"`,
	} {
		pq, err := Prepare(q, Options{})
		if err != nil {
			t.Fatalf("Prepare(%q): %v", q, err)
		}
		if err := CheckStarAgainstTables(pq.Tables, map[string][]string{"users": {"password_hash"}}); err == nil {
			t.Fatalf("expected %q to block SELECT * on users, tables=%v", q, pq.Tables)
		}
	}

	deep := map[string]any{"password": "leak"}
	for i := 0; i < 25; i++ {
		deep = map[string]any{"nested": deep}
	}
	deep["safe"] = "keep"
	cur := StripSensitiveRow(deep)
	if cur["safe"] != "keep" {
		t.Fatalf("top-level non-sensitive field must be preserved, got %+v", cur)
	}
	truncatedAt := -1
	for i := 0; i < 25; i++ {
		next, ok := cur["nested"].(map[string]any)
		if !ok {
			truncatedAt = i
			break
		}
		cur = next
	}
	if truncatedAt != maxStripDepth-1 {
		t.Fatalf("expected nested truncation at depth %d, got %d", maxStripDepth-1, truncatedAt)
	}
	exactPrefix := "SELECT 1 AS a FROM orders WHERE note = '"
	exactSQL := exactPrefix + strings.Repeat("x", MaxQueryLength-len(exactPrefix)-1) + "'"
	if _, err := Prepare(exactSQL, Options{}); err != nil {
		t.Fatalf("query of exact MaxQueryLength (%d) must pass, got %v", len(exactSQL), err)
	}
}

func TestHasSelectWildcardDetectsAllProjectionForms(t *testing.T) {
	wildcards := []string{
		"SELECT * FROM users",
		"SELECT DISTINCT * FROM users",
		"SELECT DISTINCT ON (id) * FROM users",
		"SELECT id, * FROM users",
		"SELECT id, u.* FROM users u",
		"SELECT u.*, id FROM users u",
		"SELECT COUNT(*), u.* FROM users u",
		"WITH c AS (SELECT id, u.* FROM users u) SELECT id FROM c",
	}
	for _, sql := range wildcards {
		if !HasSelectWildcard(sql) {
			t.Fatalf("expected HasSelectWildcard=true for %q", sql)
		}
	}
	safe := []string{
		"SELECT COUNT(*) FROM orders",
		"SELECT id, qty * price AS total FROM orders",
		"SELECT id, (qty * price) AS total FROM orders WHERE status = 'paid'",
	}
	for _, sql := range safe {
		if HasSelectWildcard(sql) {
			t.Fatalf("expected HasSelectWildcard=false for %q", sql)
		}
	}
}

func TestSensitiveColumnBlocksDefaultPIIColumns(t *testing.T) {
	piiCols := []string{
		"phone_number", "customer_phone_number", "mobile", "mobile_number", "sdt",
		"cccd", "cmnd", "id_card", "citizen_id", "passport", "bank_account", "iban", "tax_code",
	}
	for _, col := range piiCols {
		if !IsSensitiveColumn(col) {
			t.Errorf("expected IsSensitiveColumn(%q) = true", col)
		}
		if _, err := Prepare("SELECT id, "+col+" FROM customers", Options{}); !errors.Is(err, ErrSensitiveColumn) {
			t.Errorf("Prepare with %q: got err=%v, want ErrSensitiveColumn", col, err)
		}
		row := StripSensitiveRow(map[string]any{"id": 1, col: "0912345678"})
		if _, leaked := row[col]; leaked {
			t.Errorf("StripSensitiveRow leaked %q", col)
		}
	}
}

func TestStripMapDepthBoundary(t *testing.T) {
	if got := stripMap(map[string]any{"ok": 1}, maxStripDepth, nil); got != nil {
		t.Fatalf("stripMap at exact maxStripDepth must return nil, got %v", got)
	}
	if got := stripMap(map[string]any{"ok": 1}, maxStripDepth-1, nil); got == nil {
		t.Fatal("stripMap at maxStripDepth-1 must return non-nil map")
	}
	if got := stripMap(map[string]any{"ok": 1}, maxStripDepth-2, nil); got == nil || got["ok"] != 1 {
		t.Fatalf("stripMap at maxStripDepth-2 must preserve safe key, got %v", got)
	}
}
