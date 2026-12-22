package nl2sql

import (
	"slices"
	"strings"
	"testing"
)

func TestBuildSchemaOverview_CompactInventory(t *testing.T) {
	snap := SchemaSnapshot{
		CatalogName: "erp",
		Tables: []TableSchema{
			{Name: "orders", Description: "Customer orders", Columns: []ColumnSchema{{Name: "id"}, {Name: "customer_id"}}},
			{Name: "customers", Description: "Customer directory", Columns: []ColumnSchema{{Name: "id"}}},
		},
		Relationships: []JoinRelation{
			{FromTable: "orders", FromColumn: "customer_id", ToTable: "customers", ToColumn: "id"},
		},
	}
	out := BuildSchemaOverview(snap)
	if !strings.Contains(out, "DB_OVERVIEW (erp, 2 tables)") {
		t.Fatalf("missing overview header:\n%s", out)
	}
	if !strings.Contains(out, "- orders: Customer orders (cols:2; fk->customers)") {
		t.Fatalf("missing compact FK hint:\n%s", out)
	}
}

func TestExpandFKBridges_Finds2HopBridgeAndSkipsNoiseHub(t *testing.T) {
	snap := SchemaSnapshot{
		Tables: []TableSchema{
			{Name: "customers"}, {Name: "orders"}, {Name: "order_items"},
			{Name: "products"}, {Name: "audit_logs"}, {Name: "warehouses"},
		},
		Relationships: []JoinRelation{
			{FromTable: "orders", FromColumn: "customer_id", ToTable: "customers", ToColumn: "id"},
			{FromTable: "order_items", FromColumn: "order_id", ToTable: "orders", ToColumn: "id"},
			{FromTable: "order_items", FromColumn: "product_id", ToTable: "products", ToColumn: "id"},
			{FromTable: "audit_logs", FromColumn: "customer_id", ToTable: "customers", ToColumn: "id"},
			{FromTable: "audit_logs", FromColumn: "product_id", ToTable: "products", ToColumn: "id"},
			{FromTable: "warehouses", FromColumn: "product_id", ToTable: "products", ToColumn: "id"},
		},
	}

	got := ExpandFKBridges(snap, []string{"customers", "order_items"}, 2, 8)
	if !slices.Contains(got, "orders") {
		t.Fatalf("expected bridge table 'orders', got %v", got)
	}
	if slices.Contains(got, "audit_logs") {
		t.Fatalf("noise hub table 'audit_logs' must not be pulled as bridge/neighbor, got %v", got)
	}

	bounded := ExpandFKBridges(snap, []string{"customers", "warehouses"}, 2, 3)
	if len(bounded) > 3 {
		t.Fatalf("expected hard cap <= 3 tables, got %v", bounded)
	}
	if slices.Contains(bounded, "audit_logs") {
		t.Fatalf("noise hub must be skipped even on short path, got %v", bounded)
	}
}

func TestFormatSchemaPromptWithBudget_CapsEnumsAndChars(t *testing.T) {
	snap := SchemaSnapshot{
		CatalogName: "sales",
		Tables: []TableSchema{
			{
				Name: "orders",
				Columns: []ColumnSchema{
					{
						Name:     "status",
						DataType: "text",
						EnumValues: map[string]string{
							"a": "A", "b": "B", "c": "C", "d": "D", "e": "E", "f": "F", "g": "G",
						},
					},
				},
			},
		},
		VerifiedExamples: []VerifiedSQLExample{
			{Question: strings.Repeat("q", 200), SQL: "SELECT id FROM orders LIMIT 10"},
		},
	}
	full := FormatSchemaPrompt(snap)
	if strings.Contains(full, "f=F") || !strings.Contains(full, "...") {
		t.Fatalf("expected enum samples capped at %d, got:\n%s", DefaultMaxEnumSamples, full)
	}
	capped := FormatSchemaPromptWithBudget(snap, 180)
	if len(capped) > 180 {
		t.Fatalf("expected len <= 180, got %d", len(capped))
	}
}
