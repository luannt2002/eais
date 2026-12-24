package nl2sql

import "testing"

func TestQuoteMixedCaseIdentifiers(t *testing.T) {
	snap := SchemaSnapshot{
		Tables: []TableSchema{
			{
				Name: "opportunities",
				Columns: []ColumnSchema{
					{Name: "id"},
					{Name: "ownerId"},
					{Name: "deletedAt"},
					{Name: "closeDate"},
					{Name: "salesStage"},
				},
			},
			{
				Name: "users",
				Columns: []ColumnSchema{
					{Name: "id"},
					{Name: "fullName"},
				},
			},
		},
	}

	cases := []struct {
		name string
		in   string
		want string
	}{
		{
			name: "quotes unquoted camelCase columns while keeping lowercase and literals intact",
			in:   `SELECT u.fullName AS owner_name, COUNT(DISTINCT o.id) FROM opportunities o JOIN users u ON o.ownerId = u.id WHERE o.deletedAt IS NULL AND o.salesStage <> 'Closed Won' AND o.closeDate >= '2026-12-01'`,
			want: `SELECT u."fullName" AS owner_name, COUNT(DISTINCT o.id) FROM opportunities o JOIN users u ON o."ownerId" = u.id WHERE o."deletedAt" IS NULL AND o."salesStage" <> 'Closed Won' AND o."closeDate" >= '2026-12-01'`,
		},
		{
			name: "does not double-quote already quoted identifiers or string literals",
			in:   `SELECT o."deletedAt", 'ownerId' AS tag FROM opportunities o WHERE o."ownerId" = 'u-1'`,
			want: `SELECT o."deletedAt", 'ownerId' AS tag FROM opportunities o WHERE o."ownerId" = 'u-1'`,
		},
		{
			name: "no-op on snake_case schemas",
			in:   `SELECT id, status FROM zalo_workgpt_bot WHERE deleted = false`,
			want: `SELECT id, status FROM zalo_workgpt_bot WHERE deleted = false`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := quoteMixedCaseIdentifiers(tc.in, snap); got != tc.want {
				t.Fatalf("got:\n  %s\nwant:\n  %s", got, tc.want)
			}
		})
	}
}
