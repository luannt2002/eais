package parse

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseJSONModesAndGuards(t *testing.T) {
	t.Run("ocr_pages_markdown", func(t *testing.T) {
		raw := `{"pages":[{"markdown":"# Page 1\nAlpha"},{"markdown":"# Page 2\nBeta"}]}`
		md, err := ParseJSON([]byte(raw))
		if err != nil {
			t.Fatalf("ParseJSON ocr: %v", err)
		}
		if md != "# Page 1\nAlpha\n\n# Page 2\nBeta" {
			t.Fatalf("unexpected ocr markdown: %q", md)
		}
	})

	t.Run("top_level_markdown", func(t *testing.T) {
		md, err := ParseJSON([]byte("\xEF\xBB\xBF{\"markdown\":\"  # Title\\nBody  \"}"))
		if err != nil {
			t.Fatalf("ParseJSON markdown: %v", err)
		}
		if md != "# Title\nBody" {
			t.Fatalf("unexpected markdown: %q", md)
		}
	})

	t.Run("object_array_table_with_pipe_escape", func(t *testing.T) {
		raw := `[{"name":"A|1","price":100},{"name":"B","price":200}]`
		md, err := ParseJSON([]byte(raw))
		if err != nil {
			t.Fatalf("ParseJSON table: %v", err)
		}
		if !strings.Contains(md, "| name | price |") || !strings.Contains(md, `| A\|1 | 100 |`) {
			t.Fatalf("unexpected table markdown:\n%s", md)
		}
	})

	t.Run("ndjson_stream_and_flatten_skips_base64", func(t *testing.T) {
		b64 := strings.Repeat("AbCdEf0123456789", 20)
		raw := "{\"service\":\"API\",\"img\":\"data:image/png;base64,iVBOR\",\"blob\":\"" + b64 + "\"}\n{\"service\":\"DB\",\"meta\":{\"tier\":\"gold\"}}\n"
		md, err := ParseJSON([]byte(raw))
		if err != nil {
			t.Fatalf("ParseJSON ndjson: %v", err)
		}
		if !strings.Contains(md, "**item[1].service:** API") || !strings.Contains(md, "**item[2].meta.tier:** gold") {
			t.Fatalf("unexpected flattened ndjson:\n%s", md)
		}
		if strings.Contains(md, "data:image/png") || strings.Contains(md, b64) {
			t.Fatalf("expected base64 blobs stripped, got:\n%s", md)
		}
	})

	t.Run("parse_json_file_and_error_guards", func(t *testing.T) {
		p := filepath.Join(t.TempDir(), "sample.json")
		if err := os.WriteFile(p, []byte(`{"env":"prod"}`), 0o600); err != nil {
			t.Fatalf("write temp json: %v", err)
		}
		md, err := ParseJSONFile(p)
		if err != nil || !strings.Contains(md, "**env:** prod") {
			t.Fatalf("ParseJSONFile failed: md=%q err=%v", md, err)
		}
		if _, err := ParseJSONFile(filepath.Join(t.TempDir(), "missing.json")); err == nil {
			t.Fatalf("expected error on missing file")
		}
		if _, err := ParseJSON([]byte("{invalid")); err == nil {
			t.Fatalf("expected syntax error")
		}
		if _, err := ParseJSON([]byte{'{', 0x00, '}'}); err == nil {
			t.Fatalf("expected binary NUL rejection")
		}
		deep := strings.Repeat(`{"a":`, 70) + "1" + strings.Repeat("}", 70)
		if _, err := ParseJSON([]byte(deep)); err == nil {
			t.Fatalf("expected max nesting depth error")
		}
	})
}
