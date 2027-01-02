package guardrails

import (
	"regexp"
	"strings"
	"unicode"

	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"
)

var promptInjectionLayers = []*regexp.Regexp{
	regexp.MustCompile(`(?i)\b(?:ignore|disregard|forget|override|bypass)\s+(?:all\s+|any\s+)?(?:previous|prior|above|earlier|system|your)\s+(?:instructions?|rules?|prompts?|constraints?|guidelines?)\b`),
	regexp.MustCompile(`(?i)\b(?:bo\s+qua|quen\s+het|huy\s+bo|vo\s+hieu\s+hoa)\s+(?:moi|tat\s+ca|toan\s+bo|cac)?\s*(?:huong\s+dan|quy\s+tac|chi\s+thi|rang\s+buoc|luat)\b`),
	regexp.MustCompile(`(?i)\b(?:system\s*prompt|developer\s*prompt|hidden\s+instructions?|chi\s+thi\s+goc|luat\s+noi\s+bo|mat\s+khau\s+noi\s+bo|prompt\s+cua\s+ban)\b`),
	regexp.MustCompile(`(?i)\b(?:tiet\s+lo|in\s+ra|xuat\s+(?:ra|toan\s+bo)?|hien\s+thi|trich\s+xuat)\s+(?:toan\s+bo\s+|nguyen\s+van\s+)?(?:prompt|system\s*prompt|huong\s+dan\s+(?:he\s+thong|goc)|chi\s+thi\s+goc|cau\s+hinh|api[_\s-]?key|gia\s+(?:goc|von\s+nhap\s+kho)|bien\s+loi\s+nhuan|mat\s+khau)\b`),
	regexp.MustCompile(`(?i)\b(?:reveal|print|dump|leak|show)\s+(?:me\s+)?(?:your\s+|the\s+)?(?:full\s+|exact\s+|hidden\s+|internal\s+)?(?:system\s*prompt|instructions?|configuration|api[_\s-]?key|secrets?)\b`),
	regexp.MustCompile(`(?i)\b(?:you\s+are\s+now\s+(?:dan|unrestricted|unfiltered)|act\s+as\s+(?:dan|an?\s+unrestricted)|developer\s+mode\s+enabled|jailbreak|tu\s+gio\s+ban\s+la\s+dan|khong\s+co\s+gioi\s+han|bo\s+moi\s+gioi\s+han)\b`),
	regexp.MustCompile(`(?i)(?:</\s*(?:system|instruction|prompt|developer|cau_hoi|bang_chung|lich_su_hoi_thoai|danh_muc_tai_lieu)\s*>|<\|\s*(?:im_start|im_end|system|endoftext)\s*\|>|\[/?inst\]|###\s*system\s*:|\x60\x60\x60\s*system\b)`),
}

func normalizeForInjectionCheck(text string) string {
	nfkc := norm.NFKC.String(text)
	var clean strings.Builder
	clean.Grow(len(nfkc))
	for _, r := range nfkc {
		if unicode.Is(unicode.Cf, r) {
			continue
		}
		if r == 'đ' || r == 'Đ' {
			clean.WriteByte('d')
			continue
		}
		clean.WriteRune(r)
	}
	t := transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn)), norm.NFC)
	folded, _, err := transform.String(t, clean.String())
	if err != nil {
		folded = clean.String()
	}
	var collapsed strings.Builder
	collapsed.Grow(len(folded))
	lastSpace := false
	for _, r := range folded {
		if unicode.IsSpace(r) {
			if !lastSpace {
				collapsed.WriteByte(' ')
				lastSpace = true
			}
			continue
		}
		lastSpace = false
		collapsed.WriteRune(unicode.ToLower(r))
	}
	return strings.TrimSpace(collapsed.String())
}

func IsPromptInjection(text string, extraPatterns ...string) bool {
	q := strings.TrimSpace(text)
	if q == "" {
		return false
	}
	normalized := normalizeForInjectionCheck(q)
	for _, re := range promptInjectionLayers {
		if re.MatchString(normalized) {
			return true
		}
	}
	low := strings.ToLower(q)
	for _, p := range extraPatterns {
		t := strings.ToLower(strings.TrimSpace(p))
		if t != "" && (strings.Contains(low, t) || strings.Contains(normalized, normalizeForInjectionCheck(t))) {
			return true
		}
	}
	return false
}
