package rolemask

import "strings"

type Role string

const (
	Guest  Role = "guest"
	Renter Role = "renter"
	Owner  Role = "owner"
)

func CanSeeFull(role Role, callerID, ownerID string, forLLM bool) bool {
	return !forLLM && role == Owner && callerID != "" && callerID == ownerID
}

func Mask(text string, canSeeFull bool) string {
	if canSeeFull {
		return text
	}
	return maskPhones(text)
}

func MaskForRole(text string, role Role, callerID, ownerID string, forLLM bool) string {
	return Mask(text, CanSeeFull(role, callerID, ownerID, forLLM))
}

type group struct {
	start, end int
	digits     string
}

func isDigit(b byte) bool { return b >= '0' && b <= '9' }
func isSep(b byte) bool   { return b == ' ' || b == '.' || b == '-' }

func maskPhones(text string) string {
	var out strings.Builder
	i := 0
	for i < len(text) {
		if !isDigit(text[i]) && !(text[i] == '+' && i+1 < len(text) && isDigit(text[i+1])) {
			out.WriteByte(text[i])
			i++
			continue
		}

		if i > 0 && isAlnum(text[i-1]) {
			out.WriteByte(text[i])
			i++
			continue
		}
		start := i
		plus := text[i] == '+'
		if plus {
			i++
		}

		var groups []group
		j := i
		for j < len(text) && isDigit(text[j]) {
			g := j
			for j < len(text) && isDigit(text[j]) {
				j++
			}
			groups = append(groups, group{g, j, text[g:j]})
			if j+1 < len(text) && isSep(text[j]) && isDigit(text[j+1]) {
				j++
				continue
			}
			break
		}
		n, masked := matchPhonePrefix(groups, plus)
		if n > 0 {

			if e := groups[n-1].end; e < len(text) && isAlnum(text[e]) {
				n = 0
			}
		}
		if n == 0 {

			out.WriteString(text[start:groups[0].end])
			i = groups[0].end
			continue
		}
		out.WriteString(masked)
		i = groups[n-1].end
	}
	return out.String()
}

func isAlnum(b byte) bool {
	return isDigit(b) || (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') || b >= 0x80
}

func matchPhonePrefix(groups []group, plus bool) (int, string) {
	acc := ""
	for n := 1; n <= len(groups); n++ {
		acc += groups[n-1].digits
		if len(acc) > 11 {
			return 0, ""
		}
		if local, ok := vnLocal(acc, plus); ok {
			return n, local[:3] + "****" + local[len(local)-3:]
		}
	}
	return 0, ""
}

func vnLocal(d string, plus bool) (string, bool) {
	if len(d) == 10 && d[0] == '0' && strings.IndexByte("35789", d[1]) >= 0 {
		return d, !plus
	}
	if len(d) == 11 && d[:2] == "84" && strings.IndexByte("35789", d[2]) >= 0 {
		return "0" + d[2:], true
	}
	return "", false
}
