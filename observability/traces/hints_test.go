package traces

import "testing"

func TestComputeHintsOrderingAndCap(t *testing.T) {
	hints := ComputeHints(TurnSummary{
		HasKBTool:         true,
		RetrievedCount:    0,
		GroundedAnswer:    true,
		ToolFailed:        true,
		ToolQuotaExceeded: true,
		ToolInvalidArgs:   true,
		IterationCapped:   true,
		ReplyLen:          3000,
		TotalMs:           25000,
	})
	if len(hints) == 0 || len(hints) > maxDiagnosticHints {
		t.Fatalf("unexpected hint count: %d", len(hints))
	}
	if hints[0].Severity != HintError {
		t.Fatalf("expected error severity first, got %+v", hints[0])
	}
	if hints[len(hints)-1].Severity == HintError {
		t.Fatalf("expected lower severities after errors, got %+v", hints)
	}
}
