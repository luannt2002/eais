package pipeline

import (
	"context"
	"regexp"
	"strings"
)

const (
	PIIMaskPartial = "partial"
	PIIMaskFull    = "full"
	PIIMaskOff     = "off"
)

type piiMaskModeKey struct{}

func NormalizePIIMaskMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case PIIMaskFull, "strict":
		return PIIMaskFull
	case PIIMaskOff, "disabled", "none", "show":
		return PIIMaskOff
	default:
		return PIIMaskPartial
	}
}

func WithPIIMaskMode(ctx context.Context, mode string) context.Context {
	if strings.TrimSpace(mode) == "" {
		return ctx
	}
	return context.WithValue(ctx, piiMaskModeKey{}, NormalizePIIMaskMode(mode))
}

func piiMaskModeFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(piiMaskModeKey{}).(string)
	return v
}

var (
	vnPhoneRe = regexp.MustCompile(`(?:\+84|0)[\s.\-]*\d(?:[\s.\-]*\d){8,9}\b`)
	vnCCCDRe  = regexp.MustCompile(`\b\d{12}\b`)
)

func maskDigitsKeepEnds(raw string) string {
	hasPlus84 := strings.HasPrefix(strings.TrimSpace(raw), "+84")
	var digits strings.Builder
	for _, r := range raw {
		if r >= '0' && r <= '9' {
			digits.WriteRune(r)
		}
	}
	d := digits.String()
	if len(d) < 7 {
		return raw
	}
	prefix := d[:3]
	if hasPlus84 && len(d) >= 10 {
		prefix = "+84" + d[2:4]
	}
	suffix := d[len(d)-3:]
	midLen := len(d) - 6
	if midLen < 3 {
		midLen = 3
	}
	return prefix + strings.Repeat("*", midLen) + suffix
}

func MaskPIIPartial(text string) string {
	out := vnCCCDRe.ReplaceAllStringFunc(text, maskDigitsKeepEnds)
	out = vnPhoneRe.ReplaceAllStringFunc(out, maskDigitsKeepEnds)
	return out
}

func ApplyBotPIIMask(ctx context.Context, text string, fullScrub func(string) (string, bool)) (string, bool) {
	mode := piiMaskModeFrom(ctx)
	switch mode {
	case PIIMaskOff:
		return text, false
	case PIIMaskPartial:
		masked := MaskPIIPartial(text)
		return masked, masked != text
	default:
		if fullScrub != nil {
			return fullScrub(text)
		}
		return text, false
	}
}

var secretTokenRe = regexp.MustCompile(`(?i)(sk-[a-z0-9_\-]{12,}|bearer\s+[a-z0-9._\-]{12,}|ghp_[a-z0-9]{20,}|akia[0-9a-z]{16})`)

func MaskRoomText(text, piiMode string, fullSanitize func(string) string) string {
	mode := NormalizePIIMaskMode(piiMode)
	switch mode {
	case PIIMaskFull:
		if fullSanitize != nil {
			return fullSanitize(text)
		}
		return MaskPIIPartial(text)
	case PIIMaskOff:
		return secretTokenRe.ReplaceAllString(text, "[SECRET_REDACTED]")
	default:
		masked := secretTokenRe.ReplaceAllString(text, "[SECRET_REDACTED]")
		return MaskPIIPartial(masked)
	}
}
