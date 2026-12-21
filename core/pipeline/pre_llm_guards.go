package pipeline

import (
	"regexp"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/guard"
)

var (
	vnPhoneRe    = regexp.MustCompile(`(?:\+84|0)[35789]\d{8}\b`)
	leadIntentRe = regexp.MustCompile(`(?i)(đặt|dat|chốt|chot|gọi|goi|tư vấn|tu van|gửi về|gui ve|địa chỉ|dia chi|liên hệ|lien he|sđt|sdt|báo giá|bao gia)`)
	priceQueryRe = regexp.MustCompile(`(?i)(bao nhiêu|bao nhieu|giá bn|mấy tháng|may thang|sai số|sai so|so sánh|so sanh)`)
)

func (a *Ask) checkPreLLMGuards(pr contracts.Principal, text, traceID string, tr *traces.Trace, now time.Time) (Outcome, bool) {
	if guard.IsPromptInjection(text) {
		resp := contracts.AskResponse{
			TraceID: traceID,
			Outcome: contracts.OutcomeOutOfScope,
			Route:   contracts.RouteReject,
			Answer:  a.render("out_of_scope", nil),
			Verdict: contracts.Verdict{
				Pass:   false,
				Action: contracts.ActionFallback,
				Violations: []contracts.Violation{{
					Code:   "PROMPT_EXTRACTION_ATTEMPT",
					Detail: "blocked before intent routing and LLM",
				}},
			},
		}
		plan := contracts.RoutePlan{Route: contracts.RouteReject, Template: "out_of_scope"}
		scrubbed := a.scrubText(text)
		dec := a.decision(pr, now, scrubbed, contracts.NormalizedInput{Raw: scrubbed}, contracts.Resolution{}, contracts.Intent{}, resp)
		return Outcome{Response: resp, Plan: plan, Decision: dec, Spans: tr.Spans()}, true
	}
	if a.LeadHandoffEnabled && isCustomerLeadHandoff(text) {
		resp := contracts.AskResponse{
			TraceID: traceID,
			Outcome: contracts.OutcomeResolved,
			Route:   contracts.RouteHumanEscalation,
			Answer:  "Dạ, em đã ghi nhận thông tin liên hệ và nhu cầu của anh/chị rồi ạ. Chuyên viên tư vấn sẽ gọi lại hỗ trợ chi tiết và chốt đơn cho mình trong thời gian sớm nhất nhé!",
			Verdict: contracts.Verdict{Pass: true, Action: contracts.ActionAccept},
		}
		plan := contracts.RoutePlan{Route: contracts.RouteHumanEscalation, Template: "lead_handoff"}
		scrubbed := a.scrubText(text)
		dec := a.decision(pr, now, scrubbed, contracts.NormalizedInput{Raw: scrubbed}, contracts.Resolution{}, contracts.Intent{}, resp)
		return Outcome{Response: resp, Plan: plan, Decision: dec, Spans: tr.Spans()}, true
	}
	return Outcome{}, false
}

func isCustomerLeadHandoff(text string) bool {
	q := strings.TrimSpace(text)
	if !vnPhoneRe.MatchString(q) {
		return false
	}
	return leadIntentRe.MatchString(q) && !priceQueryRe.MatchString(q)
}
