package models

import "strings"

const CacheBreakMarker = "\n\n<<<EAIS_CACHE_BREAK>>>\n\n"

type CacheControl struct {
	Type string `json:"type"`
}

type ContentPart struct {
	Type         string        `json:"type"`
	Text         string        `json:"text"`
	CacheControl *CacheControl `json:"cache_control,omitempty"`
}

type PromptCacheStrategy interface {
	FormatSystemContent(staticText string) any
}

type PrefixOnlyCacheStrategy struct{}

func (PrefixOnlyCacheStrategy) FormatSystemContent(staticText string) any {
	return staticText
}

type ExplicitBreakpointCacheStrategy struct {
	MinBytes int
}

func (s ExplicitBreakpointCacheStrategy) FormatSystemContent(staticText string) any {
	minBytes := s.MinBytes
	if minBytes <= 0 {
		minBytes = 1024
	}
	if len(staticText) < minBytes {
		return staticText
	}
	return []ContentPart{{
		Type:         "text",
		Text:         staticText,
		CacheControl: &CacheControl{Type: "ephemeral"},
	}}
}

func ResolvePromptCacheStrategy(baseURL, model string) PromptCacheStrategy {
	bu := strings.ToLower(strings.TrimSpace(baseURL))
	ml := strings.ToLower(strings.TrimSpace(model))
	if strings.Contains(bu, "openrouter.ai") &&
		(strings.Contains(ml, "gemini") || strings.Contains(ml, "claude") || strings.Contains(ml, "anthropic") || strings.Contains(ml, "google/")) {
		return ExplicitBreakpointCacheStrategy{MinBytes: 1024}
	}
	return PrefixOnlyCacheStrategy{}
}

func ComposeSystemPrompt(staticPart, dynamicPart string) string {
	s := strings.TrimSpace(staticPart)
	d := strings.TrimSpace(dynamicPart)
	if d == "" {
		return s
	}
	if s == "" {
		return d
	}
	return s + CacheBreakMarker + d
}

func SplitSystemPrompt(system string) (string, string) {
	staticPart, dynamicPart, ok := strings.Cut(system, CacheBreakMarker)
	if !ok {
		return system, ""
	}
	return strings.TrimSpace(staticPart), strings.TrimSpace(dynamicPart)
}

func StripCacheMarker(system string) string {
	if !strings.Contains(system, CacheBreakMarker) {
		return system
	}
	return strings.ReplaceAll(system, CacheBreakMarker, "\n\n")
}
