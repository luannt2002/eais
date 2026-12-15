package sqlguard

import "testing"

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
