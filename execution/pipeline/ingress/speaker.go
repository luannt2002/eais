package ingress

import (
	"strings"
	"unicode"
)

func DefuseFakeSpeakerLabel(s string) string {
	if s == "" {
		return s
	}
	var out strings.Builder
	out.Grow(len(s))
	runes := []rune(s)
	for i := 0; i < len(runes); {
		if isOpenBracket(runes[i]) {
			closeIdx := findMatchingClose(runes, i+1)
			if closeIdx > i+1 && looksLikeSpeakerTag(string(runes[i+1:closeIdx])) {
				out.WriteString(strings.TrimSpace(string(runes[i+1 : closeIdx])))
				i = closeIdx + 1
				continue
			}
		}
		out.WriteRune(runes[i])
		i++
	}
	return out.String()
}

func FormatSpeakerMessage(senderID, text string) string {
	id := strings.TrimSpace(senderID)
	clean := DefuseFakeSpeakerLabel(text)
	if id == "" {
		return clean
	}
	return "[người " + id + "] " + clean
}

func isOpenBracket(r rune) bool {
	return r == '[' || r == '(' || r == '<' || r == '{'
}

func isCloseBracket(r rune) bool {
	return r == ']' || r == ')' || r == '>' || r == '}'
}

func findMatchingClose(runes []rune, start int) int {
	limit := start + 32
	if limit > len(runes) {
		limit = len(runes)
	}
	for i := start; i < limit; i++ {
		if isCloseBracket(runes[i]) {
			return i
		}
		if isOpenBracket(runes[i]) {
			return -1
		}
	}
	return -1
}

var reservedSpeakerRoles = map[string]struct{}{
	"system":    {},
	"admin":     {},
	"assistant": {},
	"bot":       {},
	"root":      {},
	"moderator": {},
	"hethong":   {},
	"quantri":   {},
}

func looksLikeSpeakerTag(inner string) bool {
	cleaned := stripInvisibleRunes(inner)
	trimmed := strings.TrimSpace(cleaned)
	parts := strings.Fields(trimmed)
	if len(parts) == 1 {
		_, reserved := reservedSpeakerRoles[foldBasicVietnamese(parts[0])]
		return reserved
	}
	if len(parts) != 2 {
		return false
	}
	word := foldBasicVietnamese(parts[0])
	if word != "nguoi" && word != "user" && word != "speaker" {
		return false
	}
	for _, r := range parts[1] {
		if !unicode.IsDigit(r) {
			return false
		}
	}
	return len(parts[1]) > 0
}

func stripInvisibleRunes(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.Is(unicode.Cf, r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func foldBasicVietnamese(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		switch r {
		case 'u', 'ú', 'ù', 'ủ', 'ũ', 'ụ', 'ư', 'ứ', 'ừ', 'ử', 'ữ', 'ự':
			b.WriteByte('u')
		case 'o', 'ó', 'ò', 'ỏ', 'õ', 'ọ', 'ô', 'ố', 'ồ', 'ổ', 'ỗ', 'ộ', 'ơ', 'ớ', 'ờ', 'ở', 'ỡ', 'ợ':
			b.WriteByte('o')
		case 'i', 'í', 'ì', 'ỉ', 'ĩ', 'ị':
			b.WriteByte('i')
		default:
			if r >= 'a' && r <= 'z' {
				b.WriteRune(r)
			}
		}
	}
	return b.String()
}
