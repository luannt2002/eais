package sqlguard

import (
	"errors"
	"testing"
)

func TestValidateSQLWithPolicy(t *testing.T) {
	allowed := []string{"customers", "orders"}

	t.Run("read_only_allows_whitelisted_select", func(t *testing.T) {
		prep, err := ValidateSQLWithPolicy("SELECT COUNT(*) FROM customers", WritePolicyReadOnly, allowed, 50)
		if err != nil {
			t.Fatalf("unexpected error: %v", err)
		}
		if len(prep.Tables) != 1 || prep.Tables[0] != "customers" {
			t.Fatalf("unexpected tables: %v", prep.Tables)
		}
	})

	t.Run("read_only_blocks_table_outside_allowlist", func(t *testing.T) {
		_, err := ValidateSQLWithPolicy("SELECT * FROM audit_logs", WritePolicyReadOnly, allowed, 50)
		if !errors.Is(err, ErrTableNotAllowed) {
			t.Fatalf("expected ErrTableNotAllowed, got %v", err)
		}
	})

	t.Run("read_only_allows_cte_referencing_whitelisted_tables_only", func(t *testing.T) {
		cteOK := "WITH recent_orders AS (SELECT id FROM orders) SELECT COUNT(*) FROM recent_orders"
		if _, err := ValidateSQLWithPolicy(cteOK, WritePolicyReadOnly, allowed, 50); err != nil {
			t.Fatalf("expected valid CTE to pass, got %v", err)
		}
		cteBad := "WITH leaked AS (SELECT id FROM audit_logs) SELECT COUNT(*) FROM leaked"
		if _, err := ValidateSQLWithPolicy(cteBad, WritePolicyReadOnly, allowed, 50); !errors.Is(err, ErrTableNotAllowed) {
			t.Fatalf("expected CTE referencing non-whitelisted table to fail, got %v", err)
		}
	})

	t.Run("read_only_blocks_insert_update_delete", func(t *testing.T) {
		cases := []string{
			"INSERT INTO customers (name) VALUES ('a')",
			"UPDATE customers SET name = 'b' WHERE id = 1",
			"DELETE FROM customers WHERE id = 1",
			"DROP TABLE customers",
		}
		for _, sql := range cases {
			if _, err := ValidateSQLWithPolicy(sql, WritePolicyReadOnly, allowed, 50); !errors.Is(err, ErrNonReadOnly) {
				t.Fatalf("sql=%q expected ErrNonReadOnly, got %v", sql, err)
			}
		}
	})

	t.Run("templated_with_approval_blocks_raw_write_and_delete", func(t *testing.T) {
		if _, err := ValidateSQLWithPolicy("INSERT INTO customers (name) VALUES ('a')", WritePolicyTemplatedWithApproval, allowed, 50); !errors.Is(err, ErrWritePolicyDenied) {
			t.Fatalf("expected ErrWritePolicyDenied, got %v", err)
		}
		if _, err := ValidateSQLWithPolicy("DELETE FROM customers WHERE id = 1", WritePolicyTemplatedWithApproval, allowed, 50); !errors.Is(err, ErrWritePolicyDenied) {
			t.Fatalf("expected ErrWritePolicyDenied on delete, got %v", err)
		}
	})

	t.Run("invalid_write_policy_fails_closed", func(t *testing.T) {
		if _, err := ValidateSQLWithPolicy("SELECT 1", WritePolicy("allow_all"), allowed, 50); !errors.Is(err, ErrInvalidWritePolicy) {
			t.Fatalf("expected ErrInvalidWritePolicy, got %v", err)
		}
	})

	t.Run("blocks_custom_pack_sensitive_column_even_with_alias", func(t *testing.T) {
		if _, err := ValidateSQLWithPolicy("SELECT zalo_sdt AS contact FROM customers", WritePolicyReadOnly, allowed, 50, "zalo_sdt"); !errors.Is(err, ErrSensitiveColumn) {
			t.Fatalf("expected ErrSensitiveColumn for custom pack column with alias, got %v", err)
		}
	})

	t.Run("scope_key_isolates_workspaces", func(t *testing.T) {
		if ScopeKey("innocom", "workgpt") == ScopeKey("innocom", "crm") {
			t.Fatal("expected distinct scope keys for different workspaces")
		}
		if ScopeKey("innocom", "") != "innocom:default" {
			t.Fatalf("unexpected default scope key: %s", ScopeKey("innocom", ""))
		}
	})
}
