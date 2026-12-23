package pipeline

import (
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

var (
	phoneContextRe = regexp.MustCompile(`(?i)\b(?:s[đd]t|số\s*điện\s*thoại|so\s*dien\s*thoai|điện\s*thoại|dien\s*thoai|zalo|phone|hotline)\s*[:=\-]?\s*(\+?[\d][\d\s.\-]{5,22}\d)\b`)
	validVNMobile  = regexp.MustCompile(`^(?:0(?:3[2-9]|5[25689]|7[06-9]|8[1-9]|9[0-9])\d{7}|84(?:3[2-9]|5[25689]|7[06-9]|8[1-9]|9[0-9])\d{7})$`)
)

func ValidateVNPhoneInText(text string) (string, bool) {
	matches := phoneContextRe.FindAllStringSubmatch(text, -1)
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		digits := digitsOnly(m[1])
		if len(digits) < 7 {
			continue
		}
		if !validVNMobile.MatchString(digits) {
			prefix := digits
			if len(prefix) > 3 {
				prefix = prefix[:3]
			}
			reason := fmt.Sprintf(
				"Số điện thoại anh/chị vừa nhập (%d chữ số, đầu số %s) chưa đúng định dạng di động Việt Nam. "+
					"Số hợp lệ gồm 10 chữ số bắt đầu bằng 03, 05, 07, 08 hoặc 09 (hoặc +84 kèm 9 chữ số). "+
					"Anh/chị vui lòng kiểm tra và gửi lại giúp em nhé!",
				len(digits), prefix,
			)
			return reason, false
		}
	}
	return "", true
}

func digitsOnly(s string) string {
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		if unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func (a *Ask) checkInvalidPhoneInput(pr contracts.Principal, rawText, effectiveText, traceID string, tr *traces.Trace, now time.Time) (Outcome, bool) {
	msg, ok := ValidateVNPhoneInText(effectiveText)
	if ok {
		return Outcome{}, false
	}
	resp := contracts.AskResponse{
		Answer:      msg,
		Outcome:     contracts.OutcomeClarificationRequired,
		Route:       contracts.RouteClarification,
		Verdict:     contracts.Verdict{Pass: true, Action: contracts.ActionAccept},
		PackVersion: a.RT.PackVersion,
		TraceID:     traceID,
	}
	d := a.decision(pr, now, a.scrubText(rawText), contracts.NormalizedInput{Raw: a.scrubText(effectiveText)}, contracts.Resolution{}, contracts.Intent{}, resp)
	return Outcome{Response: resp, Decision: d, Spans: tr.Spans(), TotalMs: tr.TotalMs()}, true
}
