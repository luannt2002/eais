package evidence

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/reliability/validation"
)

func ApplyDraftGuards(draft *contracts.Draft) {
	if draft == nil || draft.Text == "" {
		return
	}
	draft.Text = guardrails.StripReasoning(draft.Text)
	if cr := validation.ParseCritiqueTokens(draft.Text); cr.SupportedCount > 0 || cr.UnsupportedCount > 0 {
		draft.Text = cr.Cleaned
		if validation.ShouldRefuseCritique(cr, 0.5) {
			draft.Refused = true
		}
	}
	if !draft.Refused && validation.DetectDegeneration(draft.Text, 24, 0.28, 0.45).Degenerated {
		draft.Refused = true
	}
}
