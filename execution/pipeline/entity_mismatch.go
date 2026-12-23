package pipeline

import (
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

var (
	asciiProperNounRe = regexp.MustCompile(`\b[A-Z][a-z]{3,}\b`)
	percentClaimRe    = regexp.MustCompile(`\b\d+(?:[.,]\d+)?%`)
)

func ungroundedQueryAnchors(question string, ev []contracts.Evidence) []string {
	if len(ev) == 0 {
		return nil
	}
	trimmed := strings.TrimSpace(question)
	if trimmed == "" {
		return nil
	}
	anchors := extractSpecificAnchors(trimmed)
	if len(anchors) == 0 {
		return nil
	}
	var corpus strings.Builder
	for _, e := range ev {
		corpus.WriteString(normalization.Fold(e.Text))
		corpus.WriteByte(' ')
		corpus.WriteString(normalization.Fold(e.Source.Name))
		corpus.WriteByte(' ')
	}
	haystack := corpus.String()
	var missing []string
	for _, tok := range anchors {
		folded := normalization.Fold(tok)
		if folded != "" && !strings.Contains(haystack, folded) {
			missing = append(missing, tok)
		}
	}
	return missing
}

func extractSpecificAnchors(q string) []string {
	var out []string
	seen := make(map[string]struct{})
	add := func(s string) {
		key := strings.ToLower(s)
		if _, ok := seen[key]; !ok {
			seen[key] = struct{}{}
			out = append(out, s)
		}
	}
	for _, loc := range asciiProperNounRe.FindAllStringIndex(q, -1) {
		if loc[0] == 0 || isAfterSentenceBoundary(q, loc[0]) || isAfterSelfIntro(q, loc[0]) {
			continue
		}
		tok := q[loc[0]:loc[1]]
		if isASCIIOnly(tok) {
			add(tok)
		}
	}
	folded := normalization.Fold(q)
	if strings.Contains(folded, " khong") || strings.HasSuffix(folded, " khong?") {
		for _, pct := range percentClaimRe.FindAllString(q, -1) {
			numStr := strings.ReplaceAll(strings.TrimSuffix(pct, "%"), ",", ".")
			if v, err := strconv.ParseFloat(numStr, 64); err == nil && v > 100 {
				add(pct)
			}
		}
	}
	return out
}

func isAfterSentenceBoundary(s string, idx int) bool {
	i := idx - 1
	for i >= 0 && (s[i] == ' ' || s[i] == '\t' || s[i] == '"' || s[i] == '\'') {
		i--
	}
	if i < 0 {
		return true
	}
	return s[i] == '.' || s[i] == '?' || s[i] == '!' || s[i] == '\n'
}

func isAfterSelfIntro(s string, idx int) bool {
	before := strings.TrimSpace(normalization.Fold(s[:idx]))
	before = strings.TrimRight(before, ":,;-")
	before = strings.TrimSpace(before)
	for _, marker := range []string{
		"toi la", "minh la", "em la", "anh la", "chi la",
		"ten la", "ten", "my name is", "i am", "i'm",
	} {
		if before == marker || strings.HasSuffix(before, " "+marker) {
			return true
		}
	}
	return false
}

func isASCIIOnly(s string) bool {
	for _, r := range s {
		if r > unicode.MaxASCII {
			return false
		}
	}
	return true
}
