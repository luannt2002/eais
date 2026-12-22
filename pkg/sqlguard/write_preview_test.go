package sqlguard

import (
	"context"
	"errors"
	"strings"
	"testing"
)

func TestValidateApprovedWriteSQLInvariants(t *testing.T) {
	if err := ValidateApprovedWriteSQL("UPDATE orders SET note = 'a;b' WHERE id = $1", "orders"); err != nil {
		t.Fatalf("expected semicolon inside string literal to pass, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE orders SET status = 'inactive'", "orders"); !errors.Is(err, ErrUpdateMissingWhere) {
		t.Fatalf("expected UPDATE without WHERE to fail, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE orders SET status = 'inactive' WHERE id = 1 OR 1=1", "orders"); !errors.Is(err, ErrUpdateMissingWhere) {
		t.Fatalf("expected UPDATE with OR 1=1 to fail, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE orders SET status = 'inactive' WHERE (id = 1 OR 1=1)", "orders"); !errors.Is(err, ErrUpdateMissingWhere) {
		t.Fatalf("expected UPDATE with parenthesized OR 1=1 to fail, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE orders SET status = 'inactive' WHERE id = $1 AND (deleted = false OR deleted IS NULL)", "orders"); err != nil {
		t.Fatalf("expected UPDATE with ANDed soft-delete OR to pass, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE secret_users SET role = 'admin' WHERE id = 1", "orders"); !errors.Is(err, ErrTableNotAllowed) {
		t.Fatalf("expected write outside allowed_tables to fail, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE orders SET status = 'active' WHERE id = 1; DROP TABLE orders", "orders"); !errors.Is(err, ErrMultipleStmt) {
		t.Fatalf("expected multi-statement to fail, got %v", err)
	}
	if err := ValidateApprovedWriteSQL("UPDATE orders SET status = 'active' WHERE id = $1"); !errors.Is(err, ErrEmptyAllowedTable) {
		t.Fatalf("expected empty allowed_tables to fail, got %v", err)
	}
}

func TestBuildScopedWritePreviewRejectsUnknownPlaceholderAndNoRecursiveReplace(t *testing.T) {
	spec := WriteTemplateSpec{
		ID:            "upd_note",
		Name:          "Update note",
		WriteSQL:      "UPDATE orders SET note = {{note}}, status = {{status}} WHERE id = {{id}}",
		AllowedTables: []string{"orders"},
		Parameters: []SQLTemplateParam{
			{Name: "id", Type: "int", Required: true},
			{Name: "note", Type: "string", Required: true},
			{Name: "status", Type: "string", Required: true},
		},
	}
	prev, err := BuildScopedWritePreview(
		context.Background(),
		WritePolicyTemplatedWithApproval,
		spec,
		map[string]string{"id": "7", "note": "literal-{{status}}", "status": "done"},
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("BuildScopedWritePreview: %v", err)
	}
	if len(prev.WriteArgs) != 3 || prev.WriteArgs[1] != "literal-{{status}}" {
		t.Fatalf("expected value containing placeholder syntax preserved literally, got %#v", prev.WriteArgs)
	}
	badSpec := WriteTemplateSpec{
		ID:            "bad_ph",
		Name:          "Unknown placeholder",
		WriteSQL:      "UPDATE orders SET status = {{ghost}} WHERE id = {{id}}",
		AllowedTables: []string{"orders"},
		Parameters:    []SQLTemplateParam{{Name: "id", Type: "int", Required: true}},
	}
	if _, err := BuildScopedWritePreview(context.Background(), WritePolicyTemplatedWithApproval, badSpec, map[string]string{"id": "1"}, nil, nil); err == nil {
		t.Fatalf("expected unknown placeholder to fail")
	}
}

func TestBuildScopedWritePreviewParameterizedAndRowScoped(t *testing.T) {
	spec := WriteTemplateSpec{
		ID:            "upd_order",
		Name:          "Update order",
		PreviewSQL:    "SELECT id, status FROM orders WHERE id = {{id}} AND branch_id = 'HN'",
		WriteSQL:      "UPDATE orders SET status = {{status}} WHERE id = {{id}} AND branch_id = 'HN'",
		AllowedTables: []string{"orders"},
		Parameters: []SQLTemplateParam{
			{Name: "id", Type: "int", Required: true},
			{Name: "status", Type: "string", Required: true},
		},
	}
	prev, err := BuildScopedWritePreview(
		context.Background(),
		WritePolicyTemplatedWithApproval,
		spec,
		map[string]string{"id": "42", "status": "paused"},
		map[string]string{"orders.branch_id": "HN"},
		nil,
	)
	if err != nil {
		t.Fatalf("BuildScopedWritePreview: %v", err)
	}
	if !strings.Contains(prev.RenderedWrite, "$1") || !strings.Contains(prev.RenderedWrite, "$2") {
		t.Fatalf("expected parameterized placeholders $1/$2, got %q", prev.RenderedWrite)
	}
	if len(prev.WriteArgs) != 2 || prev.WriteArgs[0] != int64(42) || prev.WriteArgs[1] != "paused" {
		t.Fatalf("unexpected WriteArgs: %#v", prev.WriteArgs)
	}
	if _, err := BuildScopedWritePreview(
		context.Background(),
		WritePolicyTemplatedWithApproval,
		spec,
		map[string]string{"id": "42", "status": "paused"},
		map[string]string{"orders.branch_id": "HCM"},
		nil,
	); !errors.Is(err, ErrRowScopeViolation) {
		t.Fatalf("expected ErrRowScopeViolation for mismatched branch, got %v", err)
	}
}
