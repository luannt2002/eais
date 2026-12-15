package httpapi

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/evals"
)

func TestAllSevenRoutesAndMcNemarStatisticalGate(t *testing.T) {
	expected := []contracts.RouteKind{
		contracts.RouteSQLQuery,
		contracts.RouteCalculation,
		contracts.RouteHybrid,
		contracts.RouteClarification,
		contracts.RouteHumanEscalation,
		contracts.RouteReject,
		contracts.RouteRAG,
	}
	for _, rk := range expected {
		if !rk.Valid() {
			t.Fatalf("route %q is not valid in contracts.RouteKind", rk)
		}
	}
	if contracts.RouteSQLQuery.NeedsModel() || contracts.RouteCalculation.NeedsModel() || contracts.RouteReject.NeedsModel() {
		t.Fatalf("deterministic routes (SQLQuery, Calculation, Reject) must never require LLM")
	}
	if !contracts.RouteRAG.NeedsModel() || !contracts.RouteHybrid.NeedsModel() {
		t.Fatalf("knowledge routes (RAG, Hybrid) must support model generation")
	}

	pSig := evals.McNemarExact(18, 2)
	if !(pSig < 0.05) {
		t.Fatalf("expected p < 0.05 for 18 vs 2 wins, got %v", pSig)
	}
	pTie := evals.McNemarExact(5, 5)
	if pTie < 0.5 {
		t.Fatalf("expected non-significant p for 5 vs 5 tie, got %v", pTie)
	}
}
