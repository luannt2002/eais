package pipeline

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/intelligence/intent"
	"github.com/luannt2002/eais/intelligence/router"
	"github.com/luannt2002/eais/observability/traces"
)

type claimCheckResult struct {
	notes []string
	names []mention
	rival bool
	doubt bool
	group bool
}

func (a *Ask) classifyAndRewrite(ctx context.Context, tr *traces.Trace, now time.Time, pr contracts.Principal,
	convID string, in contracts.NormalizedInput, res contracts.Resolution) (contracts.NormalizedInput, contracts.Resolution, intent.Result, rewritten, error) {
	var rw rewritten
	cls, err := traces.Measure(tr, "intent", func() (intent.Result, error) {
		r := a.RT.Intents.Classify(in, res, now)
		f := a.Deps.IntentFallback
		hasAgentScope := agentRoleFrom(ctx) != "" || workspaceCatalogFrom(ctx) != ""
		if a.DocsOnly && hasAgentScope && a.Deps.Knowledge != nil && r.Intent.Name == "" {
			return r, nil
		}
		probe := func(r intent.Result) (intent.Result, error) {
			def, _ := a.RT.Intents.Def(f.Intent())
			return a.fallbackIntent(ctx, now, a.RT.Policy.Holding(pr, def.Capability), in, r, f)
		}

		probed := false
		var hist []Turn
		histLoaded := false
		if f != nil && r.Intent.Name == "" && a.Deps.Rewriter != nil {
			var err error
			hist, err = a.recentHistory(ctx, pr, convID)
			if err != nil {
				return intent.Result{}, err
			}
			histLoaded = true
			if len(hist) == 0 {
				if r, err = probe(r); err != nil || r.Intent.Name != "" {
					return r, err
				}
				probed = true
			}
		}
		var err error
		if rw, err = a.rewrite(ctx, now, pr, convID, in, res, r, hist, histLoaded); err != nil {
			return intent.Result{}, err
		}
		in, res = rw.in, rw.res
		if f != nil && !rw.used && !probed {
			return probe(rw.cls)
		}
		return rw.cls, nil
	})
	if err != nil {
		return in, res, intent.Result{}, rw, err
	}
	unseen := func(n string) bool {
		d, _ := a.RT.Intents.Def(n)
		return d.Capability != "" && !a.RT.Policy.Allows(pr, d.Capability)
	}
	cls.Ambiguous = slices.DeleteFunc(slices.Clone(cls.Ambiguous), unseen)
	cls.NeedTerm = slices.DeleteFunc(slices.Clone(cls.NeedTerm), unseen)
	cls.NeedMeaning = slices.DeleteFunc(cls.NeedMeaning, unseen)
	return in, res, cls, rw, nil
}

func (a *Ask) routeWithLineage(ctx context.Context, tr *traces.Trace, pr contracts.Principal,
	cls intent.Result, in contracts.NormalizedInput, res contracts.Resolution, fl traces.FlowLogger, traceID string, mediaCount int) (contracts.RoutePlan, error) {
	var lineageErr error
	lineageCache := map[string][]string{}
	lineage := func(e contracts.EntityRef) []string {
		if keys, ok := lineageCache[e.ID]; ok {
			return keys
		}
		keys, err := entityresolution.Lineage(ctx, a.Deps.Directory, e.ID)
		if err != nil {
			lineageErr = err
			return nil
		}
		lineageCache[e.ID] = keys
		return keys
	}
	plan, _ := traces.Measure(tr, "route", func() (contracts.RoutePlan, error) {
		p := router.Route(a.RT.Intents, cls, in, pr, a.RT.Policy, a.RT.Router, lineage)
		a.applyUnifiedRoute(ctx, pr, &p, cls, in.Raw, mediaCount)
		return p, nil
	})
	if fl.Enabled() {
		fl.Decision(traceID, "S4_ROUTER", string(plan.Route), plan.Reason, map[string]any{
			"intent":   plan.Intent.Name,
			"entities": len(res.Entities),
		})
	}
	if lineageErr != nil {
		return contracts.RoutePlan{}, lineageErr
	}
	return plan, nil
}

func (a *Ask) applyClaimChecks(plan *contracts.RoutePlan, in contracts.NormalizedInput, res contracts.Resolution,
	cls intent.Result, now time.Time) claimCheckResult {
	notes := a.unclearNotes(cls.Unclear, now.Location())
	names := mentionsOf(res)
	claims := a.confirmClaims(*plan, in, names)
	rival, doubt := len(claims.values) > 1, len(claims.doubts) > 0
	if rival || doubt {
		plan.Route, plan.Template, plan.Outcome, plan.Steps = contracts.RouteClarification, "clarify_missing", contracts.OutcomeClarificationRequired, nil
	}
	if rival {
		plan.Intent.Missing = append(slices.Clone(plan.Intent.Missing), "claimed")
		plan.Reason = "câu xác nhận nêu nhiều con số khác nhau"
		notes = append(notes, "Câu hỏi nêu nhiều con số khác nhau; mỗi lượt chỉ xác nhận được một con số.")
	}
	if doubt {
		plan.Intent.Missing = append(slices.Clone(plan.Intent.Missing), "period")
		plan.Reason = "câu xác nhận nêu mốc thời gian không đọc được"
		notes = append(notes, "Chưa đọc được mốc thời gian: "+strings.Join(claims.doubts, ", ")+". Bạn cho biết ngày hoặc khoảng ngày cụ thể.")
	}
	group := len(claims.groups) > 0
	if group {
		plan.Route, plan.Outcome = contracts.RouteClarification, contracts.OutcomeClarificationRequired
		plan.Template, plan.Steps = "clarify_missing", nil
		if !slices.Contains(plan.Intent.Missing, "claimed") {
			plan.Intent.Missing = slices.Concat(plan.Intent.Missing, []string{"claimed"})
		}
		plan.Reason = "câu xác nhận có nhóm số chưa phân định"
		notes = append(notes, "Chưa rõ cách đọc \""+strings.Join(claims.groups, "\", \"")+"\": một lượng, hay số hiệu đứng trước một lượng? Bạn viết lại con số liền (không dấu cách) hoặc có dấu chấm ngăn nghìn.")
	}
	return claimCheckResult{notes: notes, names: names, rival: rival, doubt: doubt, group: group}
}

func (a *Ask) finalizeOutcome(ctx context.Context, tr *traces.Trace, now time.Time, pr contracts.Principal, reader contracts.Principal,
	req contracts.AskRequest, in contracts.NormalizedInput, res contracts.Resolution, cls intent.Result,
	routed, plan contracts.RoutePlan, resp contracts.AskResponse, mediaPrep mediaPrepResult,
	ci clarifyInfo, why traces.Why, led *draftLedger, fl traces.FlowLogger, traceID string) Outcome {
	red := a.newScopeRedactor(ctx, reader, req.Text, entityRefs(res, cls, ci, routed, plan)...)
	if !a.noWhy {
		why.Normalize = explainNormalize(in)
		mediaPrep.applyAuditNotes(&why)
		why.Resolve = explainResolve(in, res, routed.Narrowed, ci, a.RT.Policy.InScope(reader, nil))
		why.Intent = explainIntent(cls, ci)
		why.Route = a.explainRoute(routed, plan)
		led.settle(&why, red)
	}
	if traces.Sanitize(in.Raw) != in.Raw || traces.Sanitize(req.Text) != req.Text || slices.ContainsFunc(cls.Why.Reasons, func(l string) bool { return traces.Sanitize(l) != l }) {
		why = why.WithholdQuoted()
	}
	if a.Deps.DLP != nil {
		if resp.Answer != "" {
			if scrubbed, changed := ApplyBotPIIMask(ctx, resp.Answer, a.Deps.DLP.Scrub); changed {
				resp.Answer = scrubbed
			}
		}
		if resp.Clarification != nil && resp.Clarification.Question != "" {
			if scrubbed, changed := ApplyBotPIIMask(ctx, resp.Clarification.Question, a.Deps.DLP.Scrub); changed {
				resp.Clarification.Question = scrubbed
			}
		}
		for i, qr := range resp.QuickReplies {
			if scrubbed, changed := ApplyBotPIIMask(ctx, qr, a.Deps.DLP.Scrub); changed {
				resp.QuickReplies[i] = scrubbed
			}
		}
	}
	if a.beforeDecision != nil {
		a.beforeDecision(&resp)
	}
	storedQ := a.scrubText(req.Text)
	if agentRoleFrom(ctx) != "" {
		storedQ = traces.Sanitize(req.Text)
	}
	d := a.decision(pr, now, storedQ, in, res, plan.Intent, resp)
	if a.afterDecision != nil {
		a.afterDecision(&d)
	}
	red.decision(&d)
	var histErr error
	if h := a.Deps.History; h != nil && plan.Route == contracts.RouteRAG {
		histQ := composeHistoryQuestion(storedQ, mediaPrep.historySummary)
		histErr = h.Append(ctx, pr.TenantID, pr.ID, req.ConversationID, Turn{Question: histQ, Answer: resp.Answer})
	}
	if !a.noWhy {
		if histErr != nil {
			why.Respond.Reason("không ghi được lượt vào lịch sử hội thoại (%s)", contracts.FaultOf(histErr))
		}
		a.noteDelivered(&why, d.Answer, led)
		d.Why = finalWhy(why, red)
	}
	if fl.Enabled() {
		fl.Decision(traceID, "S9_VALIDATE", string(resp.Verdict.Action), "", map[string]any{
			"pass":       resp.Verdict.Pass,
			"violations": len(resp.Verdict.Violations),
		})
		fl.StageEnd(traceID, "S10_COMPLETE", tr.TotalMs(), map[string]any{
			"outcome":   resp.Outcome,
			"route":     plan.Route,
			"citations": len(resp.Citations),
		})
	}
	return Outcome{
		Response: resp, Plan: plan, Decision: d,
		Spans: tr.Spans(), TotalMs: tr.TotalMs(), UnaccountedMs: tr.Unaccounted(),
	}
}
