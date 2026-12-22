package mcp

import "testing"

func TestValidateToolArgsAllTypesAndBoundaries(t *testing.T) {
	if err := validateToolArgs(nil, map[string]any{"a": 1}); err != nil {
		t.Fatalf("empty schema must allow args: %v", err)
	}

	schema := map[string]any{
		"required": []any{"query", "limit"},
		"properties": map[string]any{
			"query":   map[string]any{"type": "string"},
			"limit":   map[string]any{"type": "integer"},
			"ratio":   map[string]any{"type": "number"},
			"verbose": map[string]any{"type": "boolean"},
			"tags":    map[string]any{"type": "array"},
			"meta":    map[string]any{"type": "object"},
		},
	}

	valid := map[string]any{
		"query":   "revenue",
		"limit":   int64(10),
		"ratio":   float32(0.5),
		"verbose": true,
		"tags":    []string{"a", "b"},
		"meta":    map[string]any{"k": "v"},
		"unknown": "ignored",
		"nullval": nil,
	}
	if err := validateToolArgs(schema, valid); err != nil {
		t.Fatalf("valid args failed: %v", err)
	}
	valid["tags"] = []map[string]any{{"x": 1}}
	valid["limit"] = 5
	if err := validateToolArgs(schema, valid); err != nil {
		t.Fatalf("valid map-slice and int failed: %v", err)
	}

	badCases := []struct {
		name string
		args map[string]any
	}{
		{"missing required", map[string]any{"query": "ok"}},
		{"blank required string", map[string]any{"query": "   ", "limit": 5}},
		{"wrong string type", map[string]any{"query": 123, "limit": 5}},
		{"wrong boolean type", map[string]any{"query": "ok", "limit": 5, "verbose": "yes"}},
		{"non-integer float for integer", map[string]any{"query": "ok", "limit": 1.5}},
		{"string for number", map[string]any{"query": "ok", "limit": 5, "ratio": "0.5"}},
		{"non-array for array", map[string]any{"query": "ok", "limit": 5, "tags": "not-arr"}},
		{"non-object for object", map[string]any{"query": "ok", "limit": 5, "meta": "not-obj"}},
	}
	for _, tc := range badCases {
		t.Run(tc.name, func(t *testing.T) {
			if err := validateToolArgs(schema, tc.args); err == nil {
				t.Fatalf("expected validation error for %s", tc.name)
			}
		})
	}

	if got := toStringSlice([]string{"a"}); len(got) != 1 || got[0] != "a" {
		t.Fatalf("toStringSlice([]string) = %v", got)
	}
	if got := toStringSlice(123); got != nil {
		t.Fatalf("toStringSlice(int) = %v", got)
	}
}
