package catalog

import (
	"errors"
	"testing"
)

func TestMergeAndValidateConfig(t *testing.T) {
	base := map[string]any{
		"url":        "https://api.example.com/orders",
		"method":     "POST",
		"timeout_ms": 5000,
		"headers":    map[string]any{"X-Base": "1", "X-Shared": "old"},
	}
	override := map[string]any{
		"timeout_ms": 10000,
		"headers":    map[string]any{"X-Shared": "new", "X-Tenant": "t1"},
	}
	merged := MergeConfig(base, override)
	if err := ValidateConfig(KindWebhook, merged); err != nil {
		t.Fatalf("expected valid merged config, got %v", err)
	}
	hdrs := merged["headers"].(map[string]any)
	if hdrs["X-Base"] != "1" || hdrs["X-Shared"] != "new" || hdrs["X-Tenant"] != "t1" {
		t.Fatalf("unexpected merged headers: %v", hdrs)
	}
	if merged["timeout_ms"] != 10000 {
		t.Fatalf("expected override timeout_ms, got %v", merged["timeout_ms"])
	}
	if err := ValidateConfig(KindWebhook, map[string]any{"url": "ftp://bad", "method": "GET"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("expected ErrInvalidConfig for non-http url, got %v", err)
	}
	if err := ValidateConfig(ToolKind("code"), map[string]any{}); !errors.Is(err, ErrInvalidKind) {
		t.Fatalf("expected ErrInvalidKind for unknown kind, got %v", err)
	}
}
