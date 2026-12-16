package sqlguard

import (
	"regexp"
	"strings"
	"testing"
)

var forbiddenAcceptedSQL = regexp.MustCompile(`(?i)\b(drop|delete|update|insert|truncate|alter|grant|revoke|pg_catalog|table_to_xml|lo_open|lo_import|lo_export)\b`)

func FuzzSQLGuardReadOnlyInvariants(f *testing.F) {
	seeds := []string{
		"SELECT id, total FROM orders WHERE status = 'paid'",
		"DROP TABLE eais_documents;",
		"SELECT 1; DELETE FROM users",
		"SELECT * FROM pg_catalog.pg_roles",
		"SELECT table_to_xml('users', true, true, '')",
		"SELECT lo_open(1234, 0)",
		"WITH x AS (DELETE FROM orders RETURNING *) SELECT * FROM x",
		"SELECT u::/**/text FROM orders",
		"UPDATE accounts SET balance = 999999",
		"",
		"   /* comment */ SELECT 1",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, rawSQL string) {
		q, err := Prepare(rawSQL, Options{MaxLimit: 100})
		if err != nil {
			return
		}
		if strings.TrimSpace(q.SQL) == "" {
			t.Fatalf("accepted empty SQL for input %q", rawSQL)
		}
		if strings.Contains(q.SQL, ";") {
			t.Fatalf("accepted semicolon in sanitized SQL %q (input %q)", q.SQL, rawSQL)
		}
		if forbiddenAcceptedSQL.MatchString(q.SQL) {
			t.Fatalf("accepted forbidden SQL token in %q (input %q)", q.SQL, rawSQL)
		}
	})
}
