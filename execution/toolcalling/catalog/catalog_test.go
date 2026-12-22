package catalog

import (
	"errors"
	"strings"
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

func TestValidNameKindAndAllConfigValidators(t *testing.T) {
	for _, ok := range []string{"a", "order_lookup_1", "  my_tool_99 ", strings.Repeat("a", 100)} {
		if !ValidName(ok) {
			t.Errorf("expected ValidName(%q) = true", ok)
		}
	}
	for _, bad := range []string{"", "1tool", "MyTool", "tool-name", "tool name", strings.Repeat("a", 101)} {
		if ValidName(bad) {
			t.Errorf("expected ValidName(%q) = false", bad)
		}
	}
	for _, k := range []ToolKind{KindWebhook, KindHTTPQuery, KindEmail, KindMCPTool} {
		if !ValidKind(k) {
			t.Errorf("expected ValidKind(%q) = true", k)
		}
	}
	if ValidKind(ToolKind("shell")) {
		t.Fatal("expected shell to be invalid kind")
	}

	if err := ValidateConfig(KindWebhook, nil); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("nil config must fail: %v", err)
	}
	for _, badWebhook := range []map[string]any{
		{"url": "https://api.example.com", "method": "TRACE"},
		{"url": "https://api.example.com", "method": "GET", "timeout_ms": 500},
		{"url": "https://api.example.com", "method": "GET", "timeout_ms": int64(70000)},
		{"url": "https://api.example.com", "method": "GET", "timeout_ms": "fast"},
		{"url": "https://api.example.com", "method": "POST", "retry_max": float64(6)},
		{"url": "https://api.example.com", "method": "POST", "retry_max": -1},
	} {
		if err := ValidateConfig(KindHTTPQuery, badWebhook); !errors.Is(err, ErrInvalidConfig) {
			t.Fatalf("expected ErrInvalidConfig for %+v, got %v", badWebhook, err)
		}
	}
	if err := ValidateConfig(KindWebhook, map[string]any{
		"url": "http://api.example.com", "method": "patch", "timeout_ms": float64(2500), "retry_max": int64(3),
	}); err != nil {
		t.Fatalf("valid webhook failed: %v", err)
	}

	if err := ValidateConfig(KindEmail, map[string]any{"subject": "Hi", "body": "Body"}); err != nil {
		t.Fatalf("valid email failed: %v", err)
	}
	if err := ValidateConfig(KindEmail, map[string]any{"subject": " ", "body": "Body"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("blank email subject must fail: %v", err)
	}

	if err := ValidateConfig(KindMCPTool, map[string]any{"server_url": "https://mcp.local", "remote_tool": "search"}); err != nil {
		t.Fatalf("valid mcp_tool failed: %v", err)
	}
	if err := ValidateConfig(KindMCPTool, map[string]any{"server_url": "ftp://mcp.local", "remote_tool": "search"}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("invalid mcp_tool server_url must fail: %v", err)
	}
	if err := ValidateConfig(KindMCPTool, map[string]any{"server_url": "https://mcp.local", "remote_tool": ""}); !errors.Is(err, ErrInvalidConfig) {
		t.Fatalf("empty mcp_tool remote_tool must fail: %v", err)
	}
}
