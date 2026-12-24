package models

import "testing"

func TestMultiProviderProfileRegistryAndOverrides(t *testing.T) {
	RegisterProviderAdapter("custom-gateway.internal", ProviderProfile{
		CacheMode:       CacheModeExplicit,
		CacheTTL:        "1h",
		ReasoningFormat: ReasoningFormatNested,
		RoutingFormat:   RoutingFormatOrderList,
	})

	p := ResolveProviderProfile("https://custom-gateway.internal/v1", ProfileOverrides{})
	if p.CacheMode != CacheModeExplicit || p.CacheTTL != "1h" || p.ReasoningFormat != ReasoningFormatNested || p.RoutingFormat != RoutingFormatOrderList {
		t.Fatalf("unexpected registered adapter profile: %+v", p)
	}

	ov := ResolveProviderProfile("https://custom-gateway.internal/v1", ProfileOverrides{
		CacheMode:       CacheModePrefix,
		ReasoningFormat: ReasoningFormatStandard,
	})
	if ov.CacheMode != CacheModePrefix || ov.ReasoningFormat != ReasoningFormatStandard {
		t.Fatalf("explicit overrides must win over adapter defaults: %+v", ov)
	}

	std := ResolveProviderProfile("https://generic-llm.example/v1", ProfileOverrides{})
	if std.CacheMode != CacheModePrefix || std.ReasoningFormat != ReasoningFormatStandard {
		t.Fatalf("unexpected default standard profile: %+v", std)
	}
}
