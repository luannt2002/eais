package pipeline

import (
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
)

func (a *Ask) checkPreLLMGuards(pr contracts.Principal, text, traceID string, tr *traces.Trace, now time.Time) (Outcome, bool) {
	if guardrails.IsPromptInjection(text) {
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
	return Outcome{}, false
}
