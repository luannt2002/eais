package ingestion

import (
	"regexp"
	"strings"
	"unicode/utf8"
)

var (
	structHeadingL1Re = regexp.MustCompile(`(?i)^(?:phần|part)\s+(?:[ivxlcdm]+|\d+)\b`)
	structHeadingL2Re = regexp.MustCompile(`(?i)^(?:chương|chapter|phụ\s+lục|appendix)\s+(?:[ivxlcdm]+|\d+)\b`)
	structHeadingL3Re = regexp.MustCompile(`(?i)^(?:mục|section|điều|article)\s+(?:[ivxlcdm]+|\d+)\b`)
	romanHeadingL2Re  = regexp.MustCompile(`^[IVXLCDM]{1,6}\.\s+\S`)
)

func inferStructuralHeadingLevel(text string) int {
	t := strings.TrimSpace(text)
	if t == "" || strings.Contains(t, "\n") || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "|") {
		return 0
	}
	if utf8.RuneCountInString(t) > 140 {
		return 0
	}
	switch {
	case structHeadingL1Re.MatchString(t):
		return 1
	case structHeadingL2Re.MatchString(t), romanHeadingL2Re.MatchString(t):
		return 2
	case structHeadingL3Re.MatchString(t):
		return 3
	default:
		return 0
	}
}
