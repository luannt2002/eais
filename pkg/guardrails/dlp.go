package guardrails

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

const (
	DLPProfileNone       = "none"
	DLPProfileVNStandard = "vn_standard"
)

type DLPRule struct {
	Name        string
	Regex       string
	Replacement string
}

type compiledDLPRule struct {
	re          *regexp.Regexp
	replacement string
	validator   func(string) bool
}

var vnStandardDLPRules = []compiledDLPRule{
	{re: regexp.MustCompile(`(?:\+84|0)[35789]\d{8}\b`), replacement: "[SĐT ĐÃ CHE]"},
	{re: regexp.MustCompile(`(?i)(?:cccd|cmnd|căn\s*cước|chứng\s*minh(?:\s*nhân\s*dân)?)[:\s#-]*(?:\d{9}|\d{12})\b`), replacement: "CCCD [CCCD/ID ĐÃ CHE]"},
	{re: regexp.MustCompile(`\b[A-Za-z0-9._%+-]+@[A-Za-z0-9.-]+\.[A-Za-z]{2,}\b`), replacement: "[EMAIL ĐÃ CHE]"},
	{re: regexp.MustCompile(`(?i)(?:stk|số tài khoản|tài khoản|acc|account|iban)[:\s]*([0-9]{8,16})`), replacement: "STK: [SỐ TK ĐÃ BẢO VỆ]"},
	{re: regexp.MustCompile(`\b\d{4}[-\s]?\d{4}[-\s]?\d{4}[-\s]?\d{4}\b`), replacement: "[THẺ ĐÃ CHE]", validator: isValidLuhn},
	{re: regexp.MustCompile(`\b(?:sk-(?:or-v1-|proj-|live-|test-)?[A-Za-z0-9_-]{20,}|ghp_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16})\b`), replacement: "[SECRET ĐÃ CHE]", validator: hasSecretEntropy},
}

func isValidLuhn(s string) bool {
	var sum int
	var digits int
	alt := false
	for i := len(s) - 1; i >= 0; i-- {
		c := s[i]
		if c < '0' || c > '9' {
			continue
		}
		d := int(c - '0')
		if alt {
			d *= 2
			if d > 9 {
				d -= 9
			}
		}
		sum += d
		alt = !alt
		digits++
	}
	return digits >= 13 && digits <= 19 && sum%10 == 0
}

func hasSecretEntropy(s string) bool {
	if len(s) < 16 {
		return false
	}
	freq := make(map[byte]int, 32)
	for i := 0; i < len(s); i++ {
		freq[s[i]]++
	}
	n := float64(len(s))
	var h float64
	for _, c := range freq {
		p := float64(c) / n
		h -= p * math.Log2(p)
	}
	return h >= 2.8
}

type DLPGuard struct {
	rules []compiledDLPRule
}

func NewDLPGuard(profile string, custom []DLPRule) (*DLPGuard, error) {
	var rules []compiledDLPRule
	switch strings.TrimSpace(profile) {
	case "", DLPProfileNone:
	case DLPProfileVNStandard:
		rules = append(rules, vnStandardDLPRules...)
	default:
		return nil, fmt.Errorf("unknown dlp_profile %q", profile)
	}
	for i, r := range custom {
		if strings.TrimSpace(r.Regex) == "" {
			return nil, fmt.Errorf("dlp rule %d (%q): regex is required", i, r.Name)
		}
		re, err := regexp.Compile(r.Regex)
		if err != nil {
			return nil, fmt.Errorf("dlp rule %d (%q): invalid regex: %w", i, r.Name, err)
		}
		rep := r.Replacement
		if rep == "" {
			rep = "[REDACTED]"
		}
		rules = append(rules, compiledDLPRule{re: re, replacement: rep})
	}
	return &DLPGuard{rules: rules}, nil
}

func (g *DLPGuard) HasPII(text string) bool {
	if g == nil || len(g.rules) == 0 || text == "" {
		return false
	}
	for _, r := range g.rules {
		if r.validator == nil {
			if r.re.MatchString(text) {
				return true
			}
			continue
		}
		for _, m := range r.re.FindAllString(text, -1) {
			if r.validator(m) {
				return true
			}
		}
	}
	return false
}

func (g *DLPGuard) Scrub(text string) (string, bool) {
	if g == nil || len(g.rules) == 0 || text == "" {
		return text, false
	}
	out := text
	for _, r := range g.rules {
		if r.validator == nil {
			out = r.re.ReplaceAllLiteralString(out, r.replacement)
			continue
		}
		rep := r.replacement
		val := r.validator
		out = r.re.ReplaceAllStringFunc(out, func(m string) string {
			if val(m) {
				return rep
			}
			return m
		})
	}
	return out, out != text
}
