package tooldispatch

import "testing"

func TestRepairAndUnmarshalExtractsMessyJSON(t *testing.T) {
	var parsed struct {
		Name string `json:"name"`
		Qty  int    `json:"qty"`
	}
	messy := "Here is the payload:\n{\n  /* note */\n  “name”: “Widget”,\n  \"qty\": 3, /* trailing before close */\n}\nThanks!"
	if err := RepairAndUnmarshal(messy, &parsed); err != nil {
		t.Fatalf("RepairAndUnmarshal: %v", err)
	}
	if parsed.Name != "Widget" || parsed.Qty != 3 {
		t.Fatalf("unexpected parsed struct: %+v", parsed)
	}
}

func TestRepairJSONStringAwarePreservesLiterals(t *testing.T) {
	raw := `{
		// outer line comment
		"url": "https://example.com/a/*not-a-comment*/?x=1",
		"note": "keep trailing comma, ] and // inline", /* block comment */
		"items": [1, 2,],
	}`
	var got map[string]any
	if err := RepairAndUnmarshal(raw, &got); err != nil {
		t.Fatalf("RepairAndUnmarshal failed: %v (repaired=%s)", err, RepairJSON(raw))
	}
	if got["url"] != "https://example.com/a/*not-a-comment*/?x=1" {
		t.Fatalf("URL string was corrupted: %q", got["url"])
	}
	if got["note"] != "keep trailing comma, ] and // inline" {
		t.Fatalf("note string was corrupted: %q", got["note"])
	}
}
