package pipeline

import (
	"context"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/reliability/validation"
)

func estimateTokens(text string) int {
	n := utf8.RuneCountInString(text)
	if n == 0 {
		return 1
	}
	return (n + 2) / 3
}

func trimContextBudget(ev []contracts.Evidence, maxTokens int, prefix string, why *traces.Why) []contracts.Evidence {
	kept := make([]contracts.Evidence, 0, len(ev))
	used := 0
	for _, e := range ev {
		toks := estimateTokens(e.Text)
		if len(kept) > 0 && used+toks > maxTokens {
			why.Context.Reject("%s%s: vượt ngân sách ngữ cảnh %d token (%d + %d) — bỏ khỏi S7", prefix, e.ID, maxTokens, used, toks)
			continue
		}
		kept = append(kept, e)
		used += toks
	}
	return kept
}

var nonFidelityViolationCodes = map[string]struct{}{
	"PROMPT_EXTRACTION_ATTEMPT": {},
	"PROMPT_LEAK":               {},
	"PROMPT_LEAK_CANARY":        {},
	"PROMPT_LEAK_canary":        {},
	"PROMPT_LEAK_verbatim":      {},
	"PROMPT_LEAK_secret_value":  {},
	"DLP_SECRET":                {},
	"DLP_VIOLATION":             {},
	"FORBIDDEN":                 {},
	"FORBIDDEN_TOPIC":           {},
	"SECRET_LEAK":               {},
	"SECRET_EXPOSED":            {},
}

func isFidelityOnlyViolations(violations []contracts.Violation) bool {
	if len(violations) == 0 {
		return false
	}
	for _, v := range violations {
		if _, blocked := nonFidelityViolationCodes[v.Code]; blocked {
			return false
		}
	}
	return true
}

func (a *Ask) tryGroundedSelfRepair(
	ctx context.Context,
	tr *traces.Trace,
	now time.Time,
	why *traces.Why,
	prefix string,
	genReq models.Request,
	draft contracts.Draft,
	ev []contracts.Evidence,
	typedDraft bool,
	violations []contracts.Violation,
) (contracts.Draft, bool) {
	if !a.GroundedFallback || draft.Verbatim || typedDraft || len(ev) == 0 || !isFidelityOnlyViolations(violations) {
		return contracts.Draft{}, false
	}
	if draft.Action == contracts.DraftActionClarify || draft.Action == contracts.DraftActionHandoff {
		return contracts.Draft{}, false
	}
	repairReq := genReq
	repairReq.Question = genReq.Question + "\n\n[Yêu cầu sửa lỗi S9]: Bản nháp trước vi phạm (" + summarizeViolationCodes(violations) + "). Hãy viết lại câu trả lời tự nhiên bằng tiếng Việt: (1) CHỈ nêu các con số xuất hiện trực tiếp trong bằng chứng và không tự cộng trừ tạo số mới; (2) Nếu liệt kê nhiều sản phẩm/dịch vụ kèm giá, BẮT BUỘC viết mỗi mục trên một dòng gạch đầu dòng riêng kèm tên đầy đủ như trong bảng, không gộp nhiều mức giá vào chung một câu; (3) gắn đúng evidence_ids nằm trong danh sách bằng chứng."
	repaired, err := traces.Measure(tr, "generate_repair", func() (contracts.Draft, error) {
		return a.Deps.Model.Generate(ctx, repairReq)
	})
	if err != nil || repaired.Refused || repaired.Verbatim || strings.TrimSpace(repaired.Text) == "" {
		return contracts.Draft{}, false
	}
	if repaired.Action == contracts.DraftActionClarify || repaired.Action == contracts.DraftActionHandoff {
		return contracts.Draft{}, false
	}
	if len(a.validateKnowledgeDraft(ctx, tr, now, repaired, ev, false, prefix, why)) > 0 {
		return contracts.Draft{}, false
	}
	why.Validate.Reason("%sS9 tự sửa thành công sau 1 vòng (giữ câu trả lời tự nhiên, 0 lệch số liệu)", prefix)
	return repaired, true
}

func (a *Ask) tryExtractiveFallback(
	ctx context.Context,
	why *traces.Why,
	prefix string,
	question string,
	draft contracts.Draft,
	ev []contracts.Evidence,
	violations []contracts.Violation,
) (contracts.Draft, bool) {
	if !a.GroundedFallback || draft.Verbatim || len(ev) == 0 || !isFidelityOnlyViolations(violations) {
		return contracts.Draft{}, false
	}
	orderedEv := prioritizeFallbackEvidence(draft, ev)
	ext, err := (&models.Extractive{}).Generate(ctx, models.Request{
		Question: question,
		Evidence: orderedEv,
	})
	if err != nil || strings.TrimSpace(ext.Text) == "" {
		return contracts.Draft{}, false
	}
	if len(validation.Bound(ext, ev)) > 0 || len(a.checkOutputPromptLeak(ext.Text, false)) > 0 {
		return contracts.Draft{}, false
	}
	why.Validate.Reason("%sS9 phát hiện vi phạm (%s) ở bản nháp LLM → rơi an toàn về bản trích xuất nguyên văn đã qua kiểm định S9", prefix, summarizeViolationCodes(violations))
	why.Generate.Reason("%sbản trích xuất nguyên văn thay thế (%d ký tự) từ bằng chứng gốc", prefix, utf8.RuneCountInString(ext.Text))
	return ext, true
}

func summarizeViolationCodes(violations []contracts.Violation) string {
	seen := make(map[string]struct{}, len(violations))
	codes := make([]string, 0, len(violations))
	for _, v := range violations {
		code := strings.TrimSpace(v.Code)
		if code == "" {
			code = v.Validator
		}
		if _, ok := seen[code]; ok {
			continue
		}
		seen[code] = struct{}{}
		codes = append(codes, code)
		if len(codes) >= 3 {
			break
		}
	}
	if len(codes) == 0 {
		return "FIDELITY"
	}
	return strings.Join(codes, ", ")
}

func prioritizeFallbackEvidence(draft contracts.Draft, ev []contracts.Evidence) []contracts.Evidence {
	citedIDs := make(map[string]struct{})
	for _, c := range draft.Claims {
		for _, id := range c.EvidenceIDs {
			citedIDs[id] = struct{}{}
		}
	}
	const minUsefulRunes = 40
	var citedSubstantive, otherSubstantive, tiny []contracts.Evidence
	for _, e := range ev {
		_, isCited := citedIDs[e.ID]
		isSubstantive := utf8.RuneCountInString(strings.TrimSpace(e.Text)) >= minUsefulRunes
		switch {
		case isCited && isSubstantive:
			citedSubstantive = append(citedSubstantive, e)
		case isSubstantive:
			otherSubstantive = append(otherSubstantive, e)
		default:
			tiny = append(tiny, e)
		}
	}
	out := make([]contracts.Evidence, 0, len(ev))
	out = append(out, citedSubstantive...)
	out = append(out, otherSubstantive...)
	out = append(out, tiny...)
	return out
}
