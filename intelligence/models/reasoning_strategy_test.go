package models

import "testing"

func TestResolveReasoningStrategy(t *testing.T) {
	or := ResolveReasoningStrategy("https://openrouter.ai/api/v1").Build("low")
	if or.Reasoning == nil || or.Reasoning.Effort != "low" || or.ReasoningEffort != "" {
		t.Fatalf("expected OpenRouter nested reasoning object, got %+v", or)
	}

	gg := ResolveReasoningStrategy("https://llm-gateway.example/v1beta/compat").Build("none")
	if gg.Reasoning != nil || gg.ReasoningEffort != "none" {
		t.Fatalf("expected standard top-level reasoning_effort, got %+v", gg)
	}

	empty := ResolveReasoningStrategy("https://compat-gateway.example/v1").Build("   ")
	if empty.Reasoning != nil || empty.ReasoningEffort != "" {
		t.Fatalf("expected empty reasoning payload, got %+v", empty)
	}
}
