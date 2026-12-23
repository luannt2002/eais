package pipeline

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/pipeline/evidence"
	"github.com/luannt2002/eais/observability/traces"
	"slices"
	"strings"
	"time"
)

func (a *Ask) answerParts(ctx context.Context, tr *traces.Trace, now time.Time, pr contracts.Principal, parts []string, from, tmpl string,
	resp *contracts.AskResponse, why *traces.Why) error {

	qs := make([]string, len(parts))
	for i, p := range parts {
		qs[i] = fmt.Sprintf("ý %d %s", i+1, contracts.Quote(p))
	}
	why.Execute.Reason("câu hỏi nhiều ý (%s): %s; truy xuất từng ý với cùng quyền và ngày hỏi", from, strings.Join(qs, ", "))
	var texts []string
	var lead *contracts.AskResponse
	resolved, seen := false, map[string]bool{}
	for i, p := range parts {
		queryPart := p
		if i > 0 && len(strings.Fields(p)) <= 7 && len(parts[0]) > 0 {
			anchor := strings.TrimRight(parts[0], " ?.,;:")
			if words := strings.Fields(anchor); len(words) > 6 {
				anchor = strings.Join(words[:6], " ")
			}
			queryPart = p + " (chỉ trả lời riêng ý này, không lặp lại ý trước; ngữ cảnh: " + anchor + ")"
		}
		r := contracts.AskResponse{Route: resp.Route, Intent: resp.Intent}
		in := a.RT.Normalizer.Normalize(queryPart, normalization.Options{Now: now})
		if err := a.answerKnowledge(ctx, tr, now, pr, in, in, tmpl, &r, false, fmt.Sprintf("ý %d: ", i+1), why); err != nil {
			return err
		}
		for _, c := range r.Citations {
			if !seen[c.EvidenceID] {
				seen[c.EvidenceID] = true
				resp.Citations = append(resp.Citations, c)
			}
		}
		resp.Verdict.Violations = append(resp.Verdict.Violations, r.Verdict.Violations...)
		if r.Outcome == contracts.OutcomeClarificationRequired && !resolved {
			resp.Answer = r.Answer
			resp.Outcome = contracts.OutcomeClarificationRequired
			resp.QuickReplies = r.QuickReplies
			resp.Verdict = r.Verdict
			return nil
		}
		if r.Outcome == contracts.OutcomeResolved {
			resolved = true
			if !slices.Contains(texts, r.Answer) {
				texts = append(texts, r.Answer)
			}
			continue
		}
		texts = append(texts, "Về ý “"+strings.TrimRight(p, " ?")+"”: "+r.Answer)
		if lead == nil && r.Outcome != contracts.OutcomeInsufficientEvidence {
			lead = &r
		}
	}
	switch {
	case resolved:
		resp.Answer, resp.Outcome = strings.Join(texts, "\n"), contracts.OutcomeResolved
		resp.Verdict.Pass, resp.Verdict.Action = true, contracts.ActionAccept
	case lead != nil:
		v := lead.Verdict
		v.Violations = resp.Verdict.Violations
		resp.Answer, resp.Outcome, resp.Verdict = strings.Join(texts, "\n"), lead.Outcome, v
	default:
		resp.Answer, resp.Outcome = a.render("no_knowledge", nil), contracts.OutcomeInsufficientEvidence

		v := contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
		if len(resp.Verdict.Violations) > 0 {
			v = contracts.Verdict{Pass: false, Violations: resp.Verdict.Violations, Action: contracts.ActionFallback}
		}
		resp.Verdict = v
	}
	return nil
}

func (a *Ask) sameLead(ctx context.Context, tr *traces.Trace, now time.Time, pr contracts.Principal, parts []string, why *traces.Why) bool {
	if a.Deps.Knowledge == nil {
		return false
	}
	lead := ""
	for _, p := range parts {
		in := a.RT.Normalizer.Normalize(p, normalization.Options{Now: now})
		if a.asksFactQuantity(in, now) {
			return false
		}
		asOf, _ := knowledgeAsOf(in, now, askedText(ctx))
		qin := evidence.ExpandAbbr(a.RT.Normalizer, in, now)
		kctx := contracts.WithKnowledgeQuery(ctx, contracts.KnowledgeQuery{AsOf: asOf, InScope: a.RT.Policy.InScope, Topic: evidence.KnowledgeTopic(qin), EpochSignature: a.knowledgeEpoch()})
		qText := a.scrubText(traces.Sanitize(qin.Raw))
		ev, err := traces.Measure(tr, "retrieve", func() ([]contracts.Evidence, error) {
			return a.Deps.Knowledge.Retrieve(kctx, pr, qText, knowledgeK)
		})
		need := normalization.AsksOf(in.Raw)
		i := slices.IndexFunc(ev, func(e contracts.Evidence) bool { return len(need.Missing(e.Text)) == 0 })
		if err != nil || i < 0 || (need.HowLong && !normalization.Timed(ev[i].Text)) || (lead != "" && ev[i].ID != lead) {
			return false
		}
		lead = ev[i].ID
	}
	why.Execute.Reason("câu tách được %d ý nhưng mọi ý cùng đoạn dẫn đầu %s: không cần bằng chứng khác nhau, trả lời một lượt cho cả câu", len(parts), lead)
	return true
}
