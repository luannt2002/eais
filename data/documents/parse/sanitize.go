package parse

import (
	"regexp"
	"strings"

	"golang.org/x/text/unicode/norm"
)

var (
	HTMLTagStripRe = regexp.MustCompile(`(?is)<[^>]+>`)
	IngestInjectRe = regexp.MustCompile(`(?i)(?:ignore\s+(?:all\s+)?(?:previous|above|prior)\s+instructions?|system\s*:\s*you\s+are\s+now|disregard\s+all\s+rules)`)
)

func isZeroWidthRune(r rune) bool {
	return (r >= 0x200B && r <= 0x200F) ||
		(r >= 0x202A && r <= 0x202E) ||
		r == 0x2060 ||
		(r >= 0x2066 && r <= 0x2069) ||
		r == 0xFEFF
}

func StripZeroWidth(s string) (string, bool) {
	found := false
	for _, r := range s {
		if isZeroWidthRune(r) {
			found = true
			break
		}
	}
	if !found {
		return s, false
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if !isZeroWidthRune(r) {
			b.WriteRune(r)
		}
	}
	return b.String(), true
}

type SanitizeReport struct {
	StrippedHTML      bool
	StrippedZeroWidth bool
	DefangedInjection bool
}

func SanitizeIngestText(raw string) (string, SanitizeReport) {
	var rep SanitizeReport
	s := raw
	if next := HTMLTagStripRe.ReplaceAllString(s, " "); next != s {
		rep.StrippedHTML = true
		s = next
	}
	if !norm.NFC.IsNormalString(s) {
		s = norm.NFC.String(s)
	}
	if next, stripped := StripZeroWidth(s); stripped {
		rep.StrippedZeroWidth = true
		s = next
	}
	if next := IngestInjectRe.ReplaceAllString(s, "[REDACTED_DIRECTIVE]"); next != s {
		rep.DefangedInjection = true
		s = next
	}
	return strings.TrimSpace(s), rep
}
