package auth

import "testing"

func TestTablePrefixValidation(t *testing.T) {
	var st AuthRepo
	if got := st.TablePrefix(); got != DefaultTablePrefix {
		t.Fatalf("default TablePrefix = %q; want %q", got, DefaultTablePrefix)
	}
	if got := st.tenantsTable(); got != "eais_tenants" {
		t.Fatalf("tenantsTable = %q; want eais_tenants", got)
	}
	if got := st.membersTable(); got != "eais_tenant_members" {
		t.Fatalf("membersTable = %q; want eais_tenant_members", got)
	}
	if got := st.delegationsTable(); got != "eais_delegations" {
		t.Fatalf("delegationsTable = %q; want eais_delegations", got)
	}
	if got := st.auditLogsTable(); got != "eais_audit_logs" {
		t.Fatalf("auditLogsTable = %q; want eais_audit_logs", got)
	}
	if err := st.SetTablePrefix("custom_"); err != nil || st.membersTable() != "custom_tenant_members" {
		t.Fatalf("valid SetTablePrefix failed: err=%v table=%q", err, st.membersTable())
	}
	for _, bad := range []string{"", "EAIS_", "eais;DROP TABLE x;--", "eais-1"} {
		if err := st.SetTablePrefix(bad); err == nil {
			t.Errorf("SetTablePrefix(%q) should fail but returned nil", bad)
		}
	}
}

func TestValidateAgentKeyScopesRejectsWildcardAndEmpty(t *testing.T) {
	got, err := validateAgentKeyScopes([]string{"documents.read", "sql.read", "documents.read"})
	if err != nil {
		t.Fatalf("valid scopes rejected: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 deduplicated scopes, got %v", got)
	}
	for _, tc := range []struct {
		name   string
		scopes []string
	}{
		{"empty", nil},
		{"blank only", []string{" ", ""}},
		{"wildcard star", []string{"*"}},
		{"prefix wildcard", []string{"sql.*"}},
		{"mixed wildcard", []string{"documents.read", "*"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := validateAgentKeyScopes(tc.scopes); err == nil {
				t.Fatalf("expected error for scopes %v", tc.scopes)
			}
		})
	}
}
