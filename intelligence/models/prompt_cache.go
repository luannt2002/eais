package models

import "strings"

const CacheBreakMarker = "\n\n<<<EAIS_CACHE_BREAK>>>\n\n"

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
