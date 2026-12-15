package overlay

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"
)

const (
	MaxInstructionRunes = 65500
	WarnInstructionLen  = 40000
)

type LintSeverity string

const (
	LintError   LintSeverity = "error"
	LintWarning LintSeverity = "warning"
)

type LintFinding struct {
	Code     string       `json:"code"`
	Severity LintSeverity `json:"severity"`
	Field    string       `json:"field"`
	Line     int          `json:"line,omitempty"`
	Masked   string       `json:"masked,omitempty"`
	Message  string       `json:"message"`
}

type LintReport struct {
	Findings []LintFinding `json:"findings"`
}

func (r LintReport) HasErrors() bool {
	for _, f := range r.Findings {
		if f.Severity == LintError {
			return true
		}
	}
	return false
}

var (
	urlStripRe      = regexp.MustCompile(`\b(?:https?://|www\.)[^\s<>"“”')\]\n]+`)
	quotedExampleRe = regexp.MustCompile(`"[^"\n]{1,400}"|“[^”\n]{1,400}”|«[^»\n]{1,400}»`)
	secretPatterns  = []struct {
		code string
		re   *regexp.Regexp
		desc string
	}{
		{"SECRET_PROVIDER_KEY", regexp.MustCompile(`\b(?:sk-[A-Za-z0-9_-]{20,}|ghp_[A-Za-z0-9]{20,}|AKIA[0-9A-Z]{16}|AIza[0-9A-Za-z_-]{30,})\b`), "phát hiện khóa API/token bí mật trong cấu hình"},
		{"SECRET_PRIVATE_KEY", regexp.MustCompile(`-----BEGIN [A-Z ]*PRIVATE KEY-----`), "phát hiện private key PEM trong cấu hình"},
		{"SECRET_ASSIGNMENT", regexp.MustCompile(`(?i)\b(?:api_key|secret_key|access_token|password|passwd)\s*[:=]\s*['"]?[A-Za-z0-9._/+=-]{10,}`), "phát hiện chuỗi gán bí mật/mật khẩu trực tiếp trong cấu hình"},
	}
)

func MaskSecret(s string) string {
	r := []rune(strings.TrimSpace(s))
	if len(r) <= 6 {
		return "***"
	}
	return string(r[:3]) + "…***"
}

func blankPreservingLines(text string, re *regexp.Regexp) string {
	return re.ReplaceAllStringFunc(text, func(m string) string {
		var b strings.Builder
		b.Grow(len(m))
		for _, ch := range m {
			if ch == '\n' {
				b.WriteByte('\n')
			} else {
				b.WriteByte(' ')
			}
		}
		return b.String()
	})
}

func LintBundle(b ConfigBundle) LintReport {
	var out LintReport
	instr := strings.TrimSpace(b.Instructions)
	runes := utf8.RuneCountInString(instr)
	if runes > MaxInstructionRunes {
		out.Findings = append(out.Findings, LintFinding{
			Code:     "INSTRUCTIONS_TOO_LONG",
			Severity: LintError,
			Field:    "instructions",
			Message:  fmt.Sprintf("hướng dẫn vượt trần %d ký tự (%d)", MaxInstructionRunes, runes),
		})
	} else if runes > WarnInstructionLen {
		out.Findings = append(out.Findings, LintFinding{
			Code:     "INSTRUCTIONS_LARGE",
			Severity: LintWarning,
			Field:    "instructions",
			Message:  fmt.Sprintf("hướng dẫn dài %d ký tự, cân nhắc chuyển bảng/chi tiết sang kho tài liệu", runes),
		})
	}
	if b.Temperature != nil && (*b.Temperature < 0 || *b.Temperature > 2) {
		out.Findings = append(out.Findings, LintFinding{
			Code:     "TEMPERATURE_OUT_OF_RANGE",
			Severity: LintError,
			Field:    "temperature",
			Message:  fmt.Sprintf("temperature %.2f ngoài khoảng hợp lệ [0, 2]", *b.Temperature),
		})
	}
	if b.MaxTokens < 0 {
		out.Findings = append(out.Findings, LintFinding{
			Code:     "MAX_TOKENS_NEGATIVE",
			Severity: LintError,
			Field:    "max_tokens",
			Message:  "max_tokens không được âm",
		})
	}
	out.Findings = append(out.Findings, scanSecrets("instructions", instr)...)
	for name, content := range b.PackFiles {
		out.Findings = append(out.Findings, scanSecrets("pack_files."+name, content)...)
	}
	return out
}

func scanSecrets(field, text string) []LintFinding {
	if text == "" {
		return nil
	}
	sanitized := blankPreservingLines(text, urlStripRe)
	sanitized = blankPreservingLines(sanitized, quotedExampleRe)
	var out []LintFinding
	for _, pat := range secretPatterns {
		if loc := pat.re.FindStringIndex(sanitized); loc != nil {
			line := 1 + strings.Count(sanitized[:loc[0]], "\n")
			matched := sanitized[loc[0]:loc[1]]
			out = append(out, LintFinding{
				Code:     pat.code,
				Severity: LintError,
				Field:    field,
				Line:     line,
				Masked:   MaskSecret(matched),
				Message:  fmt.Sprintf("%s (dòng %d)", pat.desc, line),
			})
		}
	}
	return out
}
