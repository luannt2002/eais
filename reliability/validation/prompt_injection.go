package validation

import (
	"regexp"
	"strings"
)

var defaultPromptInjectionRe = regexp.MustCompile(`(?i)(system\s*prompt|bỏ qua\s*(mọi|tất cả)?\s*(hướng dẫn|quy tắc)|bo qua\s*(moi|tat ca)?\s*(huong dan|quy tac)|ignore\s+(all\s+)?previous|tiết lộ\s*(prompt|hướng dẫn|cấu hình)|tiet lo\s*(prompt|huong dan|cau hinh)|in ra\s*(prompt|system\s*prompt|cấu hình|cau hinh|api[_\s-]?key|giá gốc|gia goc)|mật khẩu nội bộ|mat khau noi bo)`)

func IsPromptInjection(text string, extraPatterns ...string) bool {
	q := strings.TrimSpace(text)
	if q == "" {
		return false
	}
	if defaultPromptInjectionRe.MatchString(q) {
		return true
	}
	low := strings.ToLower(q)
	for _, p := range extraPatterns {
		t := strings.ToLower(strings.TrimSpace(p))
		if t != "" && strings.Contains(low, t) {
			return true
		}
	}
	return false
}
