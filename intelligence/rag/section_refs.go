package rag

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

type sectionToken struct {
	start, end int
	text       string
}

type numberedMatch struct {
	start, end  int
	word, label string
}

type rangeMatch struct {
	word, lo, hi string
}

type subRefMatch struct {
	start, end        int
	w1, n1, w2, label string
	labelStart        int
}

func scanSectionTokens(s string) []sectionToken {
	var out []sectionToken
	start := -1
	for i, r := range s {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			if start < 0 {
				start = i
			}
		} else if start >= 0 {
			out = append(out, sectionToken{start: start, end: i, text: s[start:i]})
			start = -1
		}
	}
	if start >= 0 {
		out = append(out, sectionToken{start: start, end: len(s), text: s[start:]})
	}
	return out
}

func isAllLetters(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsLetter(r) {
			return false
		}
	}
	return true
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

func isSectionLabel(s string) bool {
	if isASCIIDigits(s) {
		return true
	}
	if len(s) == 1 && s[0] >= 'A' && s[0] <= 'Z' {
		return true
	}
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if _, ok := romanValues[s[i]]; !ok {
			return false
		}
	}
	return true
}

func isOnlySpace(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if !unicode.IsSpace(r) {
			return false
		}
	}
	return true
}

func isRangeDashGap(s string) bool {
	trimmed := strings.TrimSpace(s)
	r, size := utf8.DecodeRuneInString(trimmed)
	return size == len(trimmed) && (r == '-' || r == '–' || r == '—')
}

func parseItemNo(line string) (string, bool) {
	n := 0
	for n < len(line) && n < 3 && line[n] >= '0' && line[n] <= '9' {
		n++
	}
	if n == 0 || n+1 >= len(line) {
		return "", false
	}
	if line[n] != '.' && line[n] != ')' {
		return "", false
	}
	r, _ := utf8.DecodeRuneInString(line[n+1:])
	if !unicode.IsSpace(r) {
		return "", false
	}
	return line[:n], true
}

func findNumberedRefs(s string) []numberedMatch {
	toks := scanSectionTokens(s)
	var out []numberedMatch
	for i := 0; i+1 < len(toks); i++ {
		if isAllLetters(toks[i].text) && isSectionLabel(toks[i+1].text) && isOnlySpace(s[toks[i].end:toks[i+1].start]) {
			out = append(out, numberedMatch{
				start: toks[i].start,
				end:   toks[i+1].end,
				word:  toks[i].text,
				label: toks[i+1].text,
			})
			i++
		}
	}
	return out
}

func findNumberedRanges(s string) []rangeMatch {
	toks := scanSectionTokens(s)
	var out []rangeMatch
	for i := 0; i+2 < len(toks); i++ {
		if isAllLetters(toks[i].text) &&
			isASCIIDigits(toks[i+1].text) &&
			isASCIIDigits(toks[i+2].text) &&
			isOnlySpace(s[toks[i].end:toks[i+1].start]) &&
			isRangeDashGap(s[toks[i+1].end:toks[i+2].start]) {
			out = append(out, rangeMatch{word: toks[i].text, lo: toks[i+1].text, hi: toks[i+2].text})
			i += 2
		}
	}
	return out
}

func findSubRefs(s string) []subRefMatch {
	toks := scanSectionTokens(s)
	var out []subRefMatch
	for i := 0; i+3 < len(toks); i++ {
		if isAllLetters(toks[i].text) &&
			isASCIIDigits(toks[i+1].text) &&
			isAllLetters(toks[i+2].text) &&
			isSectionLabel(toks[i+3].text) &&
			isOnlySpace(s[toks[i].end:toks[i+1].start]) &&
			isOnlySpace(s[toks[i+1].end:toks[i+2].start]) &&
			isOnlySpace(s[toks[i+2].end:toks[i+3].start]) {
			out = append(out, subRefMatch{
				start:      toks[i].start,
				end:        toks[i+3].end,
				w1:         toks[i].text,
				n1:         toks[i+1].text,
				w2:         toks[i+2].text,
				label:      toks[i+3].text,
				labelStart: toks[i+3].start,
			})
			i += 3
		}
	}
	return out
}
