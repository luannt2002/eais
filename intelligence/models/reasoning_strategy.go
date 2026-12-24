package models

import "strings"

type ReasoningPayload struct {
	Reasoning       *chatReasoning
	ReasoningEffort string
}

type ReasoningStrategy interface {
	Build(effort string) ReasoningPayload
}

type OpenRouterReasoningStrategy struct{}

func (OpenRouterReasoningStrategy) Build(effort string) ReasoningPayload {
	eff := strings.TrimSpace(effort)
	if eff == "" {
		return ReasoningPayload{}
	}
	return ReasoningPayload{Reasoning: &chatReasoning{Effort: eff}}
}

type StandardReasoningStrategy struct{}

func (StandardReasoningStrategy) Build(effort string) ReasoningPayload {
	eff := strings.TrimSpace(effort)
	if eff == "" {
		return ReasoningPayload{}
	}
	return ReasoningPayload{ReasoningEffort: eff}
}

func ReasoningStrategyFor(profile ProviderProfile) ReasoningStrategy {
	if profile.ReasoningFormat == ReasoningFormatNested {
		return OpenRouterReasoningStrategy{}
	}
	return StandardReasoningStrategy{}
}

func ResolveReasoningStrategy(baseURL string) ReasoningStrategy {
	return ReasoningStrategyFor(ResolveProviderProfile(baseURL, ProfileOverrides{}))
}
