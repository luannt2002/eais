package pipeline

import (
	"context"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline/evidence"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
	"github.com/luannt2002/eais/reliability/validation"
)

func (a *Ask) answerKnowledge(ctx context.Context, tr *traces.Trace, now time.Time, pr contracts.Principal,
	in, query contracts.NormalizedInput, tmpl string, resp *contracts.AskResponse, hybrid bool, part string, why *traces.Why) error {

	fail := func(name string, outcome contracts.Outcome, violations []contracts.Violation) {
		defer a.noteExit(ctx, why, hybrid, part, name, outcome, resp, len(violations) > 0)
		if hybrid {
			resp.Answer += a.fragment("hybrid_no_knowledge", nil)
			if len(violations) > 0 {
				resp.Verdict.Pass = false
				resp.Verdict.Action = contracts.ActionFallback
				resp.Verdict.Violations = append(resp.Verdict.Violations, violations...)
			}
			return
		}
		resp.Answer, resp.Outcome = a.render(name, nil), outcome
		resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
		if len(violations) > 0 {
			resp.Verdict = contracts.Verdict{Pass: false, Violations: violations, Action: contracts.ActionFallback}
		}
	}

	if !hybrid && a.asksFactQuantity(in, now) {
		a.noteQuantityExit(why, in, now)
		fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
		return nil
	}
	if a.Deps.Knowledge == nil || a.Deps.Model == nil {
		return contracts.Errorf(contracts.FaultCode, "route tri thức cần chỉ mục tài liệu và gateway model")
	}

	expert := a.resolveExpertMode(ctx, pr, in, now, hybrid, part, why)
	asOf, mark := askedMark(in, now, askedText(ctx), hybrid)
	prefix := part
	if hybrid {
		prefix = "tri thức: "
	}

	var recentTurns []Turn
	if conv, _ := ctx.Value(conversationKey{}).(string); conv != "" {
		recentTurns = roomHistoryFrom(ctx)
		if len(recentTurns) == 0 {
			recentTurns, _ = a.recentHistory(ctx, pr, conv)
		}
	}
	var (
		ev           []contracts.Evidence
		directCorpus bool
	)
	agentRole := agentRoleFrom(ctx)
	catalogText := workspaceCatalogFrom(ctx)
	if directEv := directCorpusFrom(ctx); len(directEv) > 0 {
		directCorpus = true
		ev = make([]contracts.Evidence, len(directEv))
		copy(ev, directEv)
		for i := range ev {
			ev[i].Values = a.knowledgeValues(ev[i], now)
		}
		catalogText = ""
	} else if fullTextOnlyFrom(ctx) {
		directCorpus = true
		ev = nil
		catalogText = ""
		if !expert && agentRole == "" {
			a.noteNoEvidence(why, prefix)
			fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
			return nil
		}
	} else {
		var handled bool
		var err error
		ev, handled, err = a.retrieveKnowledgeEvidence(ctx, tr, pr, query, now, asOf, mark, hybrid, prefix, resp, why)
		if err != nil || handled {
			return err
		}
		if roomSum := roomSummaryFrom(ctx); len(ev) == 0 && (len(recentTurns) > 0 || roomSum != "") {
			if enriched := enrichRetrievalQueryWithContext(query.Raw, recentTurns, roomSum, a.scrubText); enriched != query.Raw {
				sq := query
				sq.Raw = enriched
				ev, handled, err = a.retrieveKnowledgeEvidence(ctx, tr, pr, sq, now, asOf, mark, hybrid, prefix, resp, why)
				if err != nil || handled {
					return err
				}
			}
		}
		hasCatalog := catalogText != ""
		if len(ev) == 0 && !expert && agentRole == "" && !hasCatalog {
			a.noteNoEvidence(why, prefix)
			fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
			return nil
		}

		var ok bool
		ev, ok = a.filterKnowledgeEvidence(in, ev, now, hybrid, expert, prefix, why)
		if !ok && agentRole == "" && !hasCatalog {
			fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
			return nil
		}
		if !ok {
			ev = nil
		}
		if agentRole != "" && len(ev) > 1 {
			ev = capLeanEvidenceChars(ev, LeanEvidenceMaxChars)
		}
		if hasCatalog {
			ev = pinCatalogEvidence(ev, catalogText)
		}
	}
	a.recordBriefResultRefs(ctx, pr, ev)

	typed := askedText(ctx)
	if expert && len(ev) == 0 && !a.noWhy {
		why.Generate.Reason("%skhông có bằng chứng đạt (S6 / S7): chế độ %s — gọi model không kèm bằng chứng, chỉ nhận ý kiến thức nghề có nhãn", prefix, a.RT.Meta.AnswerMode)
	}
	role := ""
	if p := a.RT.Meta.Prompt; p != nil {
		role = p.Role
		if !a.noWhy {
			why.Generate.Reason("%slời dặn S8 của pack: tệp %s, phiên bản %s, hiệu lực từ %s (tệp nằm trong băm pack_version)", prefix, a.RT.Meta.AnswerPrompt,
				p.Version, p.EffectiveFrom)
		}
	}
	if agentRole != "" {
		if role == "" {
			role = agentRole
		} else {
			role = role + "\n\n" + agentRole
		}
	}
	histText := formatRecentHistory(recentTurns, roomSummaryFrom(ctx), a.scrubText)
	genQuestion := in.Raw
	var fullScrub func(string) (string, bool)
	if a.Deps.DLP != nil {
		fullScrub = a.Deps.DLP.Scrub
	}
	if scrubbed, changed := ApplyBotPIIMask(ctx, genQuestion, fullScrub); changed {
		genQuestion = scrubbed
		if !a.noWhy {
			why.Generate.Reason("%sche PII đầu vào trước khi gọi model sinh câu (mode=%s)", prefix, NormalizePIIMaskMode(piiMaskModeFrom(ctx)))
		}
	}
	if piiMaskModeFrom(ctx) != PIIMaskOff {
		genQuestion = rolemask.Mask(genQuestion, false)
	}
	maskedTyped := typed
	if scrubbed, changed := ApplyBotPIIMask(ctx, maskedTyped, fullScrub); changed {
		maskedTyped = scrubbed
	}
	checkQ := genQuestion
	checkT := maskedTyped
	if piiMaskModeFrom(ctx) == PIIMaskOff {
		checkQ = MaskPIIPartial(checkQ)
		checkT = MaskPIIPartial(checkT)
	}
	secret := traces.Sanitize(checkQ) != checkQ || traces.Sanitize(checkT) != checkT
	llmEv := maskEvidenceForLLM(ev)
	if !a.noWhy {
		notePreLLMPayload(why, prefix, genQuestion, llmEv, role, a.RT.Meta.Temperature, a.RT.Meta.MaxTokens)
	}
	genReq := models.Request{
		Question: genQuestion, Evidence: llmEv, Hybrid: hybrid, Secret: secret, Expert: expert,
		Role: role, History: histText, Catalog: catalogText, DirectCorpus: directCorpus,
		Temperature: a.RT.Meta.Temperature, MaxTokens: a.RT.Meta.MaxTokens,
	}
	draft, err := traces.Measure(tr, "generate", func() (contracts.Draft, error) {
		return a.Deps.Model.Generate(ctx, genReq)
	})
	if err != nil {
		if hybrid {
			why.Generate.Reason("tri thức: %s (%s) — bỏ phần quy trình, giữ phần số liệu đã kiểm", traces.ModelFailed, contracts.FaultOf(err))
			a.hybridKnowledgeError(ctx, why, resp)
			return nil
		}
		return err
	}
	evidence.ApplyDraftGuards(&draft)
	if noCJKLeakFrom(ctx) && draft.Text != "" {
		draft.Text = StripCJKRunes(draft.Text)
		for i := range draft.Claims {
			draft.Claims[i].Text = StripCJKRunes(draft.Claims[i].Text)
		}
	}

	if draft.Refused {
		why.Generate.Reason("%s%s (model %s) — không có bản nháp", prefix, traces.ModelRefused, draft.Model)
		why.Context.Reason("%smodel: bằng chứng đã truy hồi không trả lời được câu hỏi — không trích đoạn nào", prefix)
		if !hybrid && directCorpus && strings.TrimSpace(draft.Text) != "" {
			if leaks := a.checkOutputPromptLeak(draft.Text, false); len(leaks) == 0 {
				resp.Answer = strings.TrimSpace(draft.Text)
				resp.Outcome = contracts.OutcomeInsufficientEvidence
				resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
				if len(draft.QuickReplies) > 0 {
					qrs := make([]string, 0, len(draft.QuickReplies))
					for _, qr := range draft.QuickReplies {
						if qr = strings.TrimSpace(qr); qr != "" {
							qrs = append(qrs, qr)
						}
					}
					resp.QuickReplies = qrs
				}
				a.noteExit(ctx, why, hybrid, part, "no_knowledge", contracts.OutcomeInsufficientEvidence, resp, false)
				return nil
			}
		}
		fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
		return nil
	}

	typedDraft, doc := expert && !draft.Verbatim, true
	if expert && len(ev) == 0 && !typedDraft {
		if !a.noWhy {
			why.Generate.Reason("%sbản nháp của %s không có ý có kiểu mà không có bằng chứng: không có gì để giao", prefix, draft.Model)
		}
		fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
		return nil
	}
	if typedDraft {
		draft.Text, doc = a.typedBody(draft)
		a.noteTyped(ctx, why, prefix, draft)
	} else {
		a.noteModelDraft(ctx, why, prefix, draft.Model, draft.Text)
	}

	if draft.Action == contracts.DraftActionClarify || draft.Action == contracts.DraftActionHandoff {
		if leaks := a.checkOutputPromptLeak(draft.Text, false); len(leaks) > 0 {
			why.Context.Reject("%sbản nháp %s bị chặn do lộ thông tin bảo mật", prefix, draft.Action)
			fail("fallback_unverified", contracts.OutcomeSystemFailure, leaks)
			return nil
		}
		why.Validate.Reason("%sS8 chọn hành động %s theo vai trò bot (đã qua kiểm rò rỉ)", prefix, draft.Action)
		resp.Answer = draft.Text
		if len(draft.QuickReplies) > 0 {
			qrs := make([]string, 0, len(draft.QuickReplies))
			for _, qr := range draft.QuickReplies {
				if qr = strings.TrimSpace(qr); qr != "" {
					qrs = append(qrs, qr)
				}
			}
			resp.QuickReplies = qrs
		}
		if draft.Action == contracts.DraftActionClarify {
			resp.Outcome = contracts.OutcomeClarificationRequired
		} else {
			resp.Outcome = contracts.OutcomeResolved
		}
		resp.Verdict = contracts.Verdict{Pass: true, Action: contracts.ActionAccept}
		return nil
	}
	if len(ev) == 0 && !expert {
		fail("no_knowledge", contracts.OutcomeInsufficientEvidence, nil)
		return nil
	}
	if catalogText != "" {
		ev = append(append([]contracts.Evidence(nil), ev...), contracts.Evidence{
			ID:     "catalog:index",
			Kind:   contracts.EvidencePassage,
			Text:   catalogText,
			Source: contracts.SourceRef{Name: "Danh mục tài liệu"},
		})
	}

	violations := a.validateKnowledgeDraft(ctx, tr, now, draft, ev, typedDraft, prefix, why)
	if len(violations) > 0 && draft.FastTier {
		if !a.noWhy {
			why.Generate.Reason("%snhánh nhanh (%s) bị S9 bác bỏ (%d vi phạm): tự động leo thang sang model mạnh", prefix, draft.Model, len(violations))
		}
		strongReq := genReq
		strongReq.ForceStrong = true
		if strongDraft, sErr := traces.Measure(tr, "generate_escalate", func() (contracts.Draft, error) {
			return a.Deps.Model.Generate(ctx, strongReq)
		}); sErr == nil && !strongDraft.Refused {
			evidence.ApplyDraftGuards(&strongDraft)
			strongTyped := expert && !strongDraft.Verbatim
			if strongTyped {
				strongDraft.Text, doc = a.typedBody(strongDraft)
				a.noteTyped(ctx, why, prefix, strongDraft)
			} else {
				a.noteModelDraft(ctx, why, prefix, strongDraft.Model, strongDraft.Text)
			}
			draft = strongDraft
			typedDraft = strongTyped
			violations = a.validateKnowledgeDraft(ctx, tr, now, draft, ev, typedDraft, prefix, why)
		}
	}
	if len(violations) > 0 {
		if rep, ok := a.tryGroundedSelfRepair(ctx, tr, now, why, prefix, genReq, draft, ev, typedDraft, violations); ok {
			draft = rep
			typedDraft = false
		} else if !directCorpus {
			if ext, ok := a.tryExtractiveFallback(ctx, why, prefix, genQuestion, draft, ev, violations); ok {
				draft = ext
				typedDraft = false
			} else {
				why.Context.Reject("%sbản nháp bị loại ở S9 nên không đoạn nào được trích dẫn", prefix)
				a.noteRejected(ctx, why, prefix, draft.Text)
				fail("fallback_unverified", contracts.OutcomeSystemFailure, violations)
				return nil
			}
		} else {
			why.Context.Reject("%sbản nháp bị loại ở S9 nên không đoạn nào được trích dẫn", prefix)
			a.noteRejected(ctx, why, prefix, draft.Text)
			fail("fallback_unverified", contracts.OutcomeSystemFailure, violations)
			return nil
		}
	}

	if subj := validation.Subjects(query.Raw, draft, ev, a.RT.ExclusiveSubjects); len(subj) > 0 {
		why.Context.Reject("%sbản nháp bị loại ở S9 nên không đoạn nào được trích dẫn", prefix)
		a.noteRejected(ctx, why, prefix, draft.Text)
		fail("no_knowledge", contracts.OutcomeInsufficientEvidence, subj)
		return nil
	}

	a.deliverKnowledgeAnswer(ctx, draft, ev, tmpl, hybrid, typedDraft, doc, mark, asOf, prefix, resp, why)
	if len(draft.QuickReplies) > 0 && len(resp.QuickReplies) == 0 {
		resp.QuickReplies = draft.QuickReplies
	}
	return nil
}

func draftUsesCatalogEvidence(d contracts.Draft) bool {
	for _, c := range d.Claims {
		for _, id := range c.EvidenceIDs {
			if id == "catalog:index" {
				return true
			}
		}
	}
	return false
}
