package pipeline

import (
	"context"
	"strings"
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
	ext, err := (&models.Extractive{}).Generate(ctx, models.Request{
		Question: question,
		Evidence: ev,
	})
	if err != nil || strings.TrimSpace(ext.Text) == "" {
		return contracts.Draft{}, false
	}
	if len(validation.Bound(ext, ev)) > 0 || len(a.checkOutputPromptLeak(ext.Text, false)) > 0 {
		return contracts.Draft{}, false
	}
	why.Validate.Reason("%sS9 phát hiện lệch số liệu ở bản nháp LLM → rơi an toàn về bản trích xuất nguyên văn đã qua kiểm định S9", prefix)
	why.Generate.Reason("%sbản trích xuất nguyên văn thay thế (%d ký tự) từ bằng chứng gốc", prefix, utf8.RuneCountInString(ext.Text))
	return ext, true
}

func (a *Ask) applyDocsOnlyFallback(plan *contracts.RoutePlan) {
	if !a.DocsOnly || plan == nil || a.Deps.Knowledge == nil {
		return
	}
	if plan.Route == contracts.RouteClarification && plan.Template == "clarify_missing" {
		plan.Route = contracts.RouteRAG
		plan.Outcome = contracts.OutcomeResolved
		plan.Template = "knowledge_answer"
		plan.Steps = []contracts.Step{
			{Kind: contracts.StepRetrieve, Name: "knowledge"},
			{Kind: contracts.StepGenerate, Name: "answer"},
		}
		plan.Reason = "bot chỉ tài liệu (docs-only): bỏ qua làm rõ thực thể SQL, chuyển sang truy hồi tri thức RAG"
	}
}
