package pipeline

import (
	"context"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/intent"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/reliability/validation"
)

const structuredQueryStepName = "structured_query"

func (a *Ask) applyUnifiedRoute(ctx context.Context, pr contracts.Principal, plan *contracts.RoutePlan, cls intent.Result, question string, mediaCount int) {
	if plan == nil {
		return
	}
	if a.DocsOnly && a.Deps.Knowledge != nil && plan.Route == contracts.RouteClarification && plan.Template == "clarify_missing" {
		plan.Route = contracts.RouteRAG
		plan.Outcome = contracts.OutcomeResolved
		plan.Template = "knowledge_answer"
		plan.Steps = []contracts.Step{
			{Kind: contracts.StepRetrieve, Name: "knowledge"},
			{Kind: contracts.StepGenerate, Name: "answer"},
		}
		plan.Reason = "định tuyến S4 hợp nhất: không gian tài liệu thuần, chuyển sang truy hồi tri thức RAG"
		return
	}
	hasAgentScope := agentRoleFrom(ctx) != "" || workspaceCatalogFrom(ctx) != ""
	if a.DocsOnly && hasAgentScope && a.Deps.Knowledge != nil && plan.Route == contracts.RouteReject && plan.Outcome == contracts.OutcomeOutOfScope &&
		len(cls.NeedMeaning) == 0 && (a.RT == nil || a.RT.Intents == nil || !a.RT.Intents.UnsupportedCue(question)) {
		plan.Route = contracts.RouteRAG
		plan.Outcome = contracts.OutcomeResolved
		plan.Template = "knowledge_answer"
		plan.Steps = []contracts.Step{
			{Kind: contracts.StepRetrieve, Name: "knowledge"},
			{Kind: contracts.StepGenerate, Name: "answer"},
		}
		plan.Reason = "định tuyến S4 hợp nhất: không gian tài liệu thuần, chuyển sang truy hồi ngữ nghĩa RAG & danh mục tài liệu"
		return
	}
	if !a.DocsOnly && mediaCount == 0 && a.Deps.StructuredQuery != nil && plan.Route == contracts.RouteRAG && cls.Intent.Rule == "intent:fallback" {
		if matcher, ok := a.Deps.StructuredQuery.(StructuredQueryMatcher); ok && matcher.ShouldPreferStructuredQuery(ctx, pr, question) {
			plan.Route = contracts.RouteSQLQuery
			plan.Outcome = ""
			plan.Template = ""
			plan.Steps = []contracts.Step{
				{Kind: contracts.StepTool, Name: structuredQueryStepName},
			}
			plan.Reason = "định tuyến S4 hợp nhất: ưu tiên mẫu truy vấn dữ liệu cấu trúc (Template-First) trước fallback RAG"
			return
		}
	}
	if mediaCount > 0 && a.Deps.Knowledge != nil && plan.Route == contracts.RouteReject && plan.Outcome == contracts.OutcomeOutOfScope {
		plan.Route = contracts.RouteRAG
		plan.Outcome = contracts.OutcomeResolved
		plan.Template = "knowledge_answer"
		plan.Steps = []contracts.Step{
			{Kind: contracts.StepRetrieve, Name: "knowledge"},
			{Kind: contracts.StepGenerate, Name: "answer"},
		}
		plan.Reason = "định tuyến S4 hợp nhất: câu hỏi kèm tệp đính kèm, chuyển sang truy hồi tri thức RAG"
		return
	}
	if a.Deps.StructuredQuery != nil && plan.Route == contracts.RouteReject && plan.Outcome == contracts.OutcomeOutOfScope {
		plan.Route = contracts.RouteSQLQuery
		plan.Outcome = ""
		plan.Template = ""
		plan.Steps = []contracts.Step{
			{Kind: contracts.StepTool, Name: structuredQueryStepName},
		}
		plan.Reason = "định tuyến S4 hợp nhất: truy vấn dữ liệu cấu trúc (DB)"
	}
}

func isStructuredQueryPlan(plan *contracts.RoutePlan) bool {
	if plan == nil {
		return false
	}
	for _, st := range plan.Steps {
		if st.Name == structuredQueryStepName {
			return true
		}
	}
	return false
}

func (a *Ask) execStructuredQuery(ctx context.Context, rc *routeExecContext) error {
	if a.Deps.StructuredQuery == nil {
		return a.rejectStructuredOutOfScope(ctx, rc, "chưa cấu hình bộ thực thi truy vấn dữ liệu cấu trúc")
	}
	type sqResult struct {
		handled bool
		answer  string
	}
	res, err := traces.Measure(rc.tr, "execute", func() (sqResult, error) {
		handled, ans, serr := a.Deps.StructuredQuery.TryStructuredQuery(ctx, rc.pr, conversationOf(ctx), rc.in.Raw)
		return sqResult{handled: handled, answer: ans}, serr
	})
	if err != nil {
		return err
	}
	if !res.handled {
		return a.rejectStructuredOutOfScope(ctx, rc, "truy vấn dữ liệu cấu trúc không khớp gói SQL của tenant")
	}
	checked := guardrails.InspectToolOutput(strings.TrimSpace(res.answer), a.Deps.DLP)
	if checked.Blocked {
		rc.plan.Route = contracts.RouteReject
		rc.plan.Outcome = contracts.OutcomeOutOfScope
		rc.plan.Template = "out_of_scope"
		rc.resp.Route = contracts.RouteReject
		rc.resp.Outcome = contracts.OutcomeOutOfScope
		rc.resp.Answer = a.render("out_of_scope", nil)
		rc.resp.Verdict = contracts.Verdict{
			Pass:   false,
			Action: contracts.ActionFallback,
			Violations: []contracts.Violation{{
				Validator: "tool_output_guard",
				Code:      checked.Reason,
				Severity:  contracts.SeverityS1,
				Detail:    "phản hồi truy vấn dữ liệu cấu trúc bị chặn bởi bộ lọc bảo mật",
			}},
		}
		rc.why.Validate.Reject("S9 chặn phản hồi truy vấn dữ liệu cấu trúc do phát hiện dấu hiệu không an toàn (%s)", checked.Reason)
		return nil
	}
	violations, _ := traces.Measure(rc.tr, "validate", func() ([]contracts.Violation, error) {
		var vs []contracts.Violation
		vs = append(vs, a.checkOutputPromptLeak(checked.Clean, false)...)
		if deg := validation.DetectDegeneration(checked.Clean, 24, 0.28, 0.45); deg.Degenerated {
			vs = append(vs, contracts.Violation{
				Validator: "degeneration_guard",
				Code:      "OUTPUT_DEGENERATION",
				Severity:  contracts.SeverityS1,
				Detail:    "phản hồi truy vấn dữ liệu cấu trúc có dấu hiệu lặp bất thường",
			})
		}
		return vs, nil
	})
	if len(violations) > 0 {
		rc.plan.Outcome = contracts.OutcomeSystemFailure
		rc.resp.Route = rc.plan.Route
		rc.resp.Outcome = contracts.OutcomeSystemFailure
		rc.resp.Answer = a.render("out_of_scope", nil)
		rc.resp.Verdict = contracts.Verdict{
			Pass:       false,
			Action:     contracts.ActionFallback,
			Violations: violations,
		}
		rc.why.Validate.Reject("S9 từ chối kết quả truy vấn dữ liệu cấu trúc (%d vi phạm)", len(violations))
		return nil
	}
	rc.plan.Outcome = contracts.OutcomeResolved
	rc.resp.Route = rc.plan.Route
	rc.resp.Outcome = contracts.OutcomeResolved
	rc.resp.Answer = checked.Clean
	rc.resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
	rc.why.Execute.Reason("thực thi truy vấn dữ liệu cấu trúc thành công")
	rc.why.Validate.Reason("S9 kiểm định kết quả truy vấn dữ liệu cấu trúc đạt")
	refID := "sql:" + rc.resp.TraceID
	if rc.resp.TraceID == "" {
		refID = "sql:" + conversationOf(ctx)
	}
	a.recordBriefResultRefs(ctx, rc.pr, []contracts.Evidence{{ID: refID}})
	return nil
}

func (a *Ask) rejectStructuredOutOfScope(ctx context.Context, rc *routeExecContext, reason string) error {
	rc.plan.Route = contracts.RouteReject
	rc.plan.Outcome = contracts.OutcomeOutOfScope
	rc.plan.Template = "out_of_scope"
	rc.resp.Route = contracts.RouteReject
	rc.resp.Outcome = contracts.OutcomeOutOfScope
	rc.resp.Answer = a.render("out_of_scope", rc.vars)
	a.noteTemplateDraft(ctx, rc.why, "", "out_of_scope", rc.resp.Answer)
	rc.resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
	rc.why.Execute.Reason("%s → trả về out_of_scope", reason)
	return nil
}
