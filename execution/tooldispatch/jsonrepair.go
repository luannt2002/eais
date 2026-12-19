package tooldispatch

import (
	"encoding/json"
	"errors"
	"strings"
)

var (
	ErrNoJSONFound = errors.New("tooldispatch: no valid json block found")
	smartQuoteRepl = strings.NewReplacer("“", `"`, "”", `"`, "‘", "'", "’", "'")
)

func ExtractBalancedJSON(text string, maxBlocks int) []string {
	if maxBlocks <= 0 {
		maxBlocks = 5
	}
	var blocks []string
	for i := 0; i < len(text) && len(blocks) < maxBlocks; i++ {
		if text[i] != '{' && text[i] != '[' {
			continue
		}
		if end := findBalancedEnd(text, i); end >= i {
			blocks = append(blocks, text[i:end+1])
			i = end
		}
	}
	return blocks
}

func findBalancedEnd(text string, start int) int {
	open := text[start]
	closeCh := byte('}')
	if open == '[' {
		closeCh = ']'
	}
	depth, inStr, escaped := 0, false, false
	for j := start; j < len(text); j++ {
		ch := text[j]
		if inStr {
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			continue
		}
		if ch == open {
			depth++
		} else if ch == closeCh {
			depth--
			if depth == 0 {
				return j
			}
		}
	}
	return -1
}

func RepairJSON(raw string) string {
	s := smartQuoteRepl.Replace(strings.TrimSpace(raw))
	return strings.TrimSpace(sanitizeJSON(s))
}

func sanitizeJSON(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	n := len(s)
	inStr, escaped := false, false
	for i := 0; i < n; i++ {
		ch := s[i]
		if inStr {
			b.WriteByte(ch)
			if escaped {
				escaped = false
			} else if ch == '\\' {
				escaped = true
			} else if ch == '"' {
				inStr = false
			}
			continue
		}
		if ch == '"' {
			inStr = true
			b.WriteByte(ch)
			continue
		}
		if end, ok := skipComment(s, i); ok {
			if end < n && s[end] == '\n' && s[i+1] == '/' {
				b.WriteByte('\n')
			}
			i = end
			continue
		}
		if ch == ',' {
			if next := nextSignificantByte(s, i+1); next == '}' || next == ']' {
				continue
			}
		}
		b.WriteByte(ch)
	}
	return b.String()
}

func skipComment(s string, i int) (int, bool) {
	n := len(s)
	if s[i] != '/' || i+1 >= n {
		return i, false
	}
	if s[i+1] == '/' {
		for i += 2; i < n && s[i] != '\n'; i++ {
		}
		return i, true
	}
	if s[i+1] == '*' {
		i += 2
		for i+1 < n && !(s[i] == '*' && s[i+1] == '/') {
			i++
		}
		return min(i+1, n-1), true
	}
	return i, false
}

func nextSignificantByte(s string, i int) byte {
	n := len(s)
	for i < n {
		if s[i] == ' ' || s[i] == '\t' || s[i] == '\n' || s[i] == '\r' {
			i++
			continue
		}
		if end, ok := skipComment(s, i); ok {
			i = end + 1
			continue
		}
		return s[i]
	}
	return 0
}

func RepairAndUnmarshal(text string, dst any) error {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return ErrNoJSONFound
	}
	if json.Unmarshal([]byte(trimmed), dst) == nil {
		return nil
	}
	if repaired := RepairJSON(trimmed); json.Unmarshal([]byte(repaired), dst) == nil {
		return nil
	}
	for _, block := range ExtractBalancedJSON(trimmed, 5) {
		if json.Unmarshal([]byte(block), dst) == nil {
			return nil
		}
		if repaired := RepairJSON(block); json.Unmarshal([]byte(repaired), dst) == nil {
			return nil
		}
	}
	return ErrNoJSONFound
}
