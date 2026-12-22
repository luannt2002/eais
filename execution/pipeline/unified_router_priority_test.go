package pipeline

import (
	"context"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/intent"
)

type stubMatchingStructuredQuery struct {
	prefer  bool
	handled bool
	answer  string
}

func (s stubMatchingStructuredQuery) TryStructuredQuery(_ context.Context, _ contracts.Principal, _, _ string) (bool, string, error) {
	return s.handled, s.answer, nil
}

func (s stubMatchingStructuredQuery) ShouldPreferStructuredQuery(_ context.Context, _ contracts.Principal, _ string) bool {
	return s.prefer
}

func TestUnifiedRoutePrefersTemplateFirstSQLOverFallbackRAG(t *testing.T) {
	ask := &Ask{
		Deps: Deps{
			StructuredQuery: stubMatchingStructuredQuery{prefer: true, handled: true, answer: "42"},
		},
	}
	pr := contracts.Principal{TenantID: "t1", ID: "u1"}
	plan := contracts.RoutePlan{
		Route:    contracts.RouteRAG,
		Outcome:  contracts.OutcomeResolved,
		Template: "knowledge_answer",
	}
	cls := intent.Result{
		Intent: contracts.Intent{Name: "hoi_tai_lieu", Rule: "intent:fallback"},
	}

	ask.applyUnifiedRoute(context.Background(), pr, &plan, cls, "tổng doanh thu tháng này", 0)
	if plan.Route != contracts.RouteSQLQuery {
		t.Fatalf("expected RouteSQLQuery when Template-First matches over intent:fallback RAG, got %s", plan.Route)
	}
	if !isStructuredQueryPlan(&plan) {
		t.Fatalf("expected structured_query step in plan, got %+v", plan.Steps)
	}
}

func TestUnifiedRouteKeepsExplicitNonFallbackRAGIntent(t *testing.T) {
	ask := &Ask{
		Deps: Deps{
			StructuredQuery: stubMatchingStructuredQuery{prefer: true, handled: true, answer: "42"},
		},
	}
	pr := contracts.Principal{TenantID: "t1", ID: "u1"}
	plan := contracts.RoutePlan{
		Route:    contracts.RouteRAG,
		Outcome:  contracts.OutcomeResolved,
		Template: "knowledge_answer",
	}
	cls := intent.Result{
		Intent: contracts.Intent{Name: "policy_lookup", Rule: "rule:explicit_policy"},
	}

	ask.applyUnifiedRoute(context.Background(), pr, &plan, cls, "chính sách hoàn tiền", 0)
	if plan.Route != contracts.RouteRAG {
		t.Fatalf("expected explicit non-fallback RAG intent to stay RouteRAG, got %s", plan.Route)
	}
}

func TestUnifiedRouteDocsOnlyDoesNotPreemptToSQL(t *testing.T) {
	ask := &Ask{
		DocsOnly: true,
		Deps: Deps{
			StructuredQuery: stubMatchingStructuredQuery{prefer: true, handled: true, answer: "42"},
		},
	}
	pr := contracts.Principal{TenantID: "t1", ID: "u1"}
	plan := contracts.RoutePlan{
		Route:    contracts.RouteRAG,
		Outcome:  contracts.OutcomeResolved,
		Template: "knowledge_answer",
	}
	cls := intent.Result{
		Intent: contracts.Intent{Name: "hoi_tai_lieu", Rule: "intent:fallback"},
	}

	ask.applyUnifiedRoute(context.Background(), pr, &plan, cls, "tổng doanh thu", 0)
	if plan.Route != contracts.RouteRAG {
		t.Fatalf("expected DocsOnly tenant to stay RouteRAG, got %s", plan.Route)
	}
}
