package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/intelligence/intent"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
)

type stubStructuredQuery struct {
	handled bool
	answer  string
	err     error
}

func (s stubStructuredQuery) TryStructuredQuery(_ context.Context, _ contracts.Principal, _, _ string) (bool, string, error) {
	return s.handled, s.answer, s.err
}

func TestStructuredQueryFlowsThroughFinalizeOutcome(t *testing.T) {
	norm, err := normalization.Compile(normalization.Lexicon{})
	if err != nil {
		t.Fatal(err)
	}
	cat, err := sourceoftruth.Compile(nil, nil, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	intents, err := intent.Compile(nil, func(string) bool { return false }, func(string) bool { return false })
	if err != nil {
		t.Fatal(err)
	}
	dlp, err := guardrails.NewDLPGuard(guardrails.DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	rt := &packloader.Runtime{
		Meta:       meta.Meta{Tenant: "t1"},
		Normalizer: norm,
		Metrics:    cat,
		Intents:    intents,
		Policy:     policy.Policy{},
		Templates:  map[string]string{"out_of_scope": "out of scope"},
	}

	beforeCalled := false
	afterCalled := false
	ask := &Ask{
		RT: rt,
		Deps: Deps{
			DLP: dlp,
			StructuredQuery: stubStructuredQuery{
				handled: true,
				answer:  "total=42 contact=0912345678",
			},
		},
		beforeDecision: func(_ *contracts.AskResponse) {
			beforeCalled = true
		},
		afterDecision: func(_ *traces.Decision) {
			afterCalled = true
		},
	}

	pr := contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"emp"}}
	out, err := ask.Handle(context.Background(), pr, contracts.AskRequest{
		ConversationID: "conv-1",
		MessageID:      "msg-1",
		Text:           "query something out of domain",
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if out.Response.Route != contracts.RouteTool || out.Response.Outcome != contracts.OutcomeResolved {
		t.Fatalf("expected RouteTool/OutcomeResolved, got %s/%s", out.Response.Route, out.Response.Outcome)
	}
	if out.Plan.Route != contracts.RouteTool || out.Plan.Outcome != contracts.OutcomeResolved {
		t.Fatalf("expected plan updated to RouteTool/OutcomeResolved, got %s/%s", out.Plan.Route, out.Plan.Outcome)
	}
	if !beforeCalled || !afterCalled {
		t.Fatalf("expected finalizeOutcome hooks to run: before=%v after=%v", beforeCalled, afterCalled)
	}
	if strings.Contains(out.Response.Answer, "0912345678") {
		t.Fatalf("expected DLP scrubbing via finalizeOutcome, got %q", out.Response.Answer)
	}
}
