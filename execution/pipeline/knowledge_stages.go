package pipeline

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/pipeline/evidence"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/validation"
)

func (a *Ask) resolveExpertMode(ctx context.Context, pr contracts.Principal, in contracts.NormalizedInput, now time.Time,
	hybrid bool, part string, why *traces.Why) bool {
	expert := a.RT.Meta.ExpertMode() && !hybrid
	if expert && (validation.AsksNumber(a.RT.Normalizer, askedText(ctx), now) || validation.AsksNumber(a.RT.Normalizer, in.Raw, now)) {
		expert = false
		if !a.noWhy {
			why.Generate.Reason("%scâu hỏi mang số: chế độ %s không áp — chỉ bằng chứng xác nhận được số, lượt này trả lời chỉ bằng chứng", part,
				a.RT.Meta.AnswerMode)
		}
	}
	if expert && a.Deps.History != nil {
		hist, err := a.Deps.History.Recent(ctx, pr.TenantID, pr.ID, conversationOf(ctx), rewriteHistoryTurns)
		if err != nil || slices.ContainsFunc(hist, func(t Turn) bool {
			return validation.AsksNumber(a.RT.Normalizer, t.Question, now) || validation.AsksNumber(a.RT.Normalizer, t.Answer, now)
		}) {
			expert = false
			if !a.noWhy {
				why.Generate.Reason("%slịch sử hội thoại mang số: chế độ %s không áp — lượt nối tiếp có thể trỏ tới số của lượt trước, lượt này trả lời chỉ bằng chứng",
					part, a.RT.Meta.AnswerMode)
			}
		}
	}
	return expert
}

func (a *Ask) retrieveKnowledgeEvidence(ctx context.Context, tr *traces.Trace, pr contracts.Principal, query contracts.NormalizedInput,
	now, asOf time.Time, mark string, hybrid bool, prefix string, resp *contracts.AskResponse, why *traces.Why) ([]contracts.Evidence, bool, error) {
	var rep contracts.RetrievalReport
	qin := evidence.ExpandAbbr(a.RT.Normalizer, query, now)
	retrieveQuery := qin.Raw
	var fullScrub func(string) (string, bool)
	if a.Deps.DLP != nil {
		fullScrub = a.Deps.DLP.Scrub
	}
	if scrubbed, changed := ApplyBotPIIMask(ctx, retrieveQuery, fullScrub); changed {
		retrieveQuery = scrubbed
	}
	retrieveQuery = traces.Sanitize(retrieveQuery)
	ev, err := traces.Measure(tr, "retrieve", func() ([]contracts.Evidence, error) {
		kctx := contracts.WithKnowledgeQuery(ctx, contracts.KnowledgeQuery{
			AsOf: asOf, InScope: a.RT.Policy.InScope, Topic: evidence.KnowledgeTopic(qin),
			Report: &rep, WholeTables: a.RT.Meta.WholeTables, TableSlots: a.RT.Meta.TableSlots,
			AdjacentChunks: a.RT.Meta.AdjacentChunks, Answer: true, EpochSignature: a.knowledgeEpoch(),
		})
		ev, err := a.Deps.Knowledge.Retrieve(kctx, pr, retrieveQuery, a.contextK())
		return evidence.LabelReferences(a.RT.Meta.ReferencePrefixes, ev), err
	})
	if qin.Raw != query.Raw {
		why.Execute.Reason("%struy xuất bằng câu đã mở viết tắt của pack: %s", prefix, contracts.Quote(qin.Raw))
	}
	if mark != "" {
		why.Execute.Reason("%sngày hỏi tài liệu: %s — cuối mốc %s của câu hỏi, không phải hôm nay", prefix, asOf.Format("02/01/2006"), contracts.Quote(mark))
	}
	if err != nil {
		var n *contracts.KnowledgeNotice
		switch {
		case errors.As(err, &n):
			noteExecute(why, prefix, rep, nil, a.contextK())
			why.Execute.Reason("%sdừng ở thông báo phiên bản của tài liệu %s: không trả đoạn nào (các bản ở S7)", prefix, n.DocumentID)
			noteNotice(why, hybrid, n)
			name, text, outcome := a.versionNotice(n, resp, hybrid)
			why.Generate.Reason("%sdừng ở thông báo phiên bản, model không được gọi: kết cục %s (mẫu câu %s)", prefix, outcome, name)
			a.noteTemplateDraft(ctx, why, prefix, name, text)
			return nil, true, nil
		case hybrid:
			why.Execute.Reason("tri thức: truy xuất lỗi (%s): không trả đoạn nào", contracts.FaultOf(err))
			why.Context.Reason("tri thức: truy xuất lỗi (%s) — bỏ phần quy trình, giữ phần số liệu đã kiểm", contracts.FaultOf(err))
			a.hybridKnowledgeError(ctx, why, resp)
			return nil, true, nil
		}
		return nil, false, err
	}
	noteExecute(why, prefix, rep, ev, a.contextK())
	if attEv := attachmentEvidence(resp.Observations, now); len(attEv) > 0 {
		ev = append(attEv, ev...)
	}
	noteRetrieved(why, prefix, ev, a.contextK())
	return ev, false, nil
}

func (a *Ask) filterKnowledgeEvidence(in contracts.NormalizedInput, ev []contracts.Evidence, now time.Time,
	hybrid, expert bool, prefix string, why *traces.Why) ([]contracts.Evidence, bool) {
	if need := normalization.AsksOf(in.Raw); !hybrid && !need.Empty() {
		kept := make([]contracts.Evidence, 0, len(ev))
		for _, e := range ev {
			if miss := need.Missing(e.Text); len(miss) > 0 {
				why.Context.Reject("%s%s: câu hỏi đòi %s mà đoạn không mang — không đưa vào ngữ cảnh", prefix, e.ID, strings.Join(miss, ", "))
				continue
			}
			kept = append(kept, e)
		}
		if len(kept) == 0 && !expert {
			if !a.noWhy {
				why.Generate.Reason("%sthoát sớm SAU truy xuất, model chưa được gọi: không đoạn nào đã truy xuất mang đủ điều câu hỏi đòi (đoạn bị loại ở S7)", prefix)
			}
			return nil, false
		}
		if len(kept) > 0 && need.HowLong && !normalization.Timed(kept[0].Text) {
			if i := slices.IndexFunc(kept, func(e contracts.Evidence) bool { return normalization.Timed(e.Text) }); i > 0 && kept[0].Confidence > 0 && kept[i].Confidence >= howLongTie*kept[0].Confidence {
				why.Context.Reason("%scâu hỏi bao lâu: %s nêu khoảng thời gian, điểm %.3f gần ngang %s (%.3f) nên xếp lên trước", prefix, kept[i].ID, kept[i].Confidence, kept[0].ID, kept[0].Confidence)
				kept = slices.Insert(slices.Delete(slices.Clone(kept), i, i+1), 0, kept[i])
			}
		}
		ev = kept
	}
	if !hybrid && !expert && len(ev) > 0 {
		if missing := ungroundedQueryAnchors(in.Raw, ev); len(missing) > 0 {
			why.Context.Reject("%skhông tìm thấy thực thể/tỷ lệ câu hỏi yêu cầu (%s) trong bằng chứng đã truy xuất", prefix, strings.Join(missing, ", "))
			return nil, false
		}
	}
	if budget := a.RT.Meta.MaxContextTokens; budget > 0 && len(ev) > 1 {
		ev = trimContextBudget(ev, budget, prefix, why)
	}
	for i := range ev {
		ev[i].Values = a.knowledgeValues(ev[i], now)
	}
	return ev, true
}

func (a *Ask) validateKnowledgeDraft(ctx context.Context, tr *traces.Trace, now time.Time, draft contracts.Draft,
	ev []contracts.Evidence, typedDraft bool, prefix string, why *traces.Why) []contracts.Violation {
	opts := normalization.Options{Now: now}
	byKind := a.RT.Meta.NumberKinds
	question := a.RT.Normalizer.Normalize(askedText(ctx), opts)
	qrefs := evidence.SectionRefs(question, byKind)
	asked := map[string]bool{}
	for _, r := range qrefs {
		asked[r.Key] = true
	}
	numbers := draft
	var masked []string
	if len(asked) > 0 {
		got := a.RT.Normalizer.Normalize(draft.Text, opts)
		b := []byte(got.Raw)
		for _, r := range evidence.SectionRefs(got, byKind) {
			if asked[r.Key] {
				copy(b[r.Num[0]:r.Num[1]], strings.Repeat(" ", r.Num[1]-r.Num[0]))
				numbers.Text = string(b)
				masked = append(masked, r.Key)
			}
		}
	}
	var lenient, calc []string
	var kinds []validation.NumberKind
	violations, _ := traces.Measure(tr, "validate", func() ([]contracts.Violation, error) {
		v := validation.Bound(draft, ev)
		if typedDraft {
			v = append(v, validation.TypedClaims(a.RT.Normalizer, draft.Claims, contracts.ContextPackage{Evidence: ev}, now)...)
		} else if byKind {
			skip := make([][2]int, len(qrefs))
			for i, r := range qrefs {
				skip[i] = r.Num
			}
			askedNums := validation.AskedNumbers(question, skip)
			fv, k := validation.TypedFidelity(a.RT.Normalizer, numbers, contracts.ContextPackage{Evidence: ev}, askedNums, now)
			if len(fv) > 0 {
				if lenient, calc = lenientNumbers(a.RT.Normalizer.Normalize(numbers.Text, opts), question, ev); len(lenient) > 0 {
					fv, k = validation.TypedFidelity(a.RT.Normalizer, numbers, contracts.ContextPackage{Evidence: ev}, askedNums, now, lenient...)
				}
			}
			kinds = k
			v = append(v, fv...)
		} else {
			v = append(v, validation.Fidelity(a.RT.Normalizer, numbers, contracts.ContextPackage{Evidence: ev}, nil, now)...)
		}
		v = append(v, validation.ForbidDimensions(a.RT.Normalizer, draft, a.factDimensions(), now)...)
		v = append(v, validation.ForbidUnitWords(draft.Text, a.factUnitWords())...)
		v = append(v, validation.TableRowBinding(draft, ev)...)
		return append(v, a.checkOutputPromptLeak(draft.Text, false)...), nil
	})
	if byKind {
		a.noteNumberKinds(why, prefix, masked, kinds)
	}
	if len(lenient) > 0 {
		why.Validate.Reason("%sS9 số: không đòi đoạn chứa %s — số tính ra = phần trăm của tài liệu × lượng người hỏi gõ, hoặc lượng người hỏi gõ làm toán hạng: %s",
			prefix, contracts.Quote(strings.Join(lenient, ", ")), strings.Join(calc, "; "))
	}
	return violations
}

func (a *Ask) deliverKnowledgeAnswer(ctx context.Context, draft contracts.Draft, ev []contracts.Evidence, tmpl string,
	hybrid, typedDraft, doc bool, mark string, asOf time.Time, prefix string, resp *contracts.AskResponse, why *traces.Why) {
	src := draft
	if typedDraft {
		src.Claims = slices.DeleteFunc(slices.Clone(draft.Claims), func(c contracts.Claim) bool { return c.Kind != contracts.ClaimEvidence })
	}
	cited := citations(src, ev)
	noteCited(why, prefix, ev, cited)
	resp.Citations = append(resp.Citations, cited...)
	if !doc || len(cited) == 0 {
		resp.Answer, resp.Outcome = draft.Text, contracts.OutcomeResolved
		resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
		return
	}
	vars := map[string]string{"title": cited[0].Source.Name, "procedure": draft.Text}
	if !draft.Verbatim || verificationModeFrom(ctx) == VerificationModeCommercialGrounded {
		trimmedDraft := strings.TrimSpace(draft.Text)
		if verificationModeFrom(ctx) == VerificationModeCommercialGrounded || agentRoleFrom(ctx) != "" || cited[0].EvidenceID == "catalog:index" || hasLeadingCitation(trimmedDraft, cited[0].Source.Name) {
			if hybrid {
				resp.Answer += " " + trimmedDraft
				return
			}
			resp.Answer, resp.Outcome = trimmedDraft, contracts.OutcomeResolved
			resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
			return
		}
		if _, ok := a.RT.Templates[tmpl+"_model"]; ok {
			tmpl += "_model"
			why.Respond.Reason("%smẫu câu %s: bản nháp do model %s viết lại, không phải trích nguyên văn", prefix, tmpl, draft.Model)
		}
	}
	if hybrid {
		text := a.fragment(tmpl, vars)
		if mark != "" {
			text = fmt.Sprintf(" Theo mốc %s trong câu hỏi (văn bản áp dụng tại %s, có thể không phải bản đang hiệu lực hôm nay): %s",
				contracts.Quote(mark), asOf.Format("02/01/2006"), strings.TrimLeft(text, " "))
		}
		resp.Answer += text
		return
	}
	resp.Answer, resp.Outcome = a.render(tmpl, vars), contracts.OutcomeResolved
	if mark != "" {
		resp.Answer = fmt.Sprintf("Theo mốc %s trong câu hỏi (văn bản áp dụng tại %s, có thể không phải bản đang hiệu lực hôm nay): %s",
			contracts.Quote(mark), asOf.Format("02/01/2006"), resp.Answer)
	}
	resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
}

func hasLeadingCitation(draftText, sourceName string) bool {
	head := draftText
	if runes := []rune(head); len(runes) > 100 {
		head = string(runes[:100])
	}
	lowHead := strings.ToLower(head)
	if strings.HasPrefix(lowHead, "theo ") || strings.Contains(lowHead, ", theo ") || strings.Contains(lowHead, ": theo ") {
		return true
	}
	if sourceName != "" && strings.Contains(lowHead, strings.ToLower(sourceName)) {
		return true
	}
	return false
}
