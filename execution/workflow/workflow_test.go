package workflow

import (
	"context"
	"errors"
	"testing"

	"github.com/luannt2002/eais/core/tenant/overlay"
)

func TestValidateGraphCatchesCycleChainedAIAndOrphanSideEffect(t *testing.T) {
	cyc := Graph{
		Purpose: PurposeChat,
		Nodes:   []Node{{ID: "a", Kind: NodeTransform}, {ID: "b", Kind: NodeTransform}},
		Edges:   []Edge{{From: "a", To: "b"}, {From: "b", To: "a"}},
	}
	if !HasErrors(ValidateGraph(cyc)) {
		t.Fatal("expected cycle validation error")
	}

	chainedAI := Graph{
		Purpose: PurposeChat,
		Nodes:   []Node{{ID: "ai1", Kind: NodeAICall}, {ID: "ai2", Kind: NodeAICall}},
		Edges:   []Edge{{From: "ai1", To: "ai2"}},
	}
	if !HasErrors(ValidateGraph(chainedAI)) {
		t.Fatal("expected chained ai_call validation error")
	}

	orphanWebhook := Graph{
		Purpose: PurposeChat,
		Nodes:   []Node{{ID: "n1", Kind: NodeTransform}, {ID: "hook", Kind: NodeWebhook}},
	}
	if !HasErrors(ValidateGraph(orphanWebhook)) {
		t.Fatal("expected orphan side-effect node validation error")
	}
}

func TestRunnerDiamondJoinOverlaySkipAndCancel(t *testing.T) {
	g := Graph{
		Purpose: PurposeChat,
		Nodes: []Node{
			{ID: "gate", Kind: NodeBranch},
			{ID: "hook", Kind: NodeWebhook},
			{ID: "merge", Kind: NodeTransform, Join: JoinAll},
		},
		Edges: []Edge{
			{From: "gate", To: "hook", FromHandle: "true"},
			{From: "gate", To: "merge", FromHandle: "true"},
			{From: "gate", To: "merge", FromHandle: "false"},
			{From: "hook", To: "merge", FromHandle: MainHandle},
		},
	}

	r := NewRunner()
	r.Register(NodeBranch, func(_ context.Context, _ Node, _ map[string]any) (StepResult, error) {
		return StepResult{Output: "routed", Handles: []string{"true"}}, nil
	})
	hookCalled := false
	r.Register(NodeWebhook, func(_ context.Context, _ Node, _ map[string]any) (StepResult, error) {
		hookCalled = true
		return StepResult{Output: "sent"}, nil
	})
	r.Register(NodeTransform, func(_ context.Context, _ Node, _ map[string]any) (StepResult, error) {
		return StepResult{Output: "merged"}, nil
	})

	ctx := overlay.WithOverlay(context.Background(), overlay.ContextOverlay{SkipSideEffects: true})
	res, err := r.Execute(ctx, g, nil)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if hookCalled {
		t.Fatal("expected webhook skipped under sandbox overlay")
	}
	if res.Data["merge"] != "merged" {
		t.Fatalf("expected diamond JoinAll merge node to execute, got %+v", res.Steps)
	}

	cancelCtx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := r.Execute(cancelCtx, Graph{Nodes: []Node{{ID: "n1", Kind: NodeTransform}}}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled, got %v", err)
	}
}

func TestInterruptibleCheckpointPauseResumeAndReject(t *testing.T) {
	g := Graph{
		Purpose: PurposeSystem,
		Nodes: []Node{
			{ID: "prep", Kind: NodeTransform},
			{ID: "charge", Kind: NodeWebhook},
			{ID: "done", Kind: NodeTransform},
		},
		Edges: []Edge{
			{From: "prep", To: "charge"},
			{From: "charge", To: "done"},
		},
	}
	r := NewRunner()
	prepCalls := 0
	r.Register(NodeTransform, func(_ context.Context, n Node, _ map[string]any) (StepResult, error) {
		if n.ID == "prep" {
			prepCalls++
		}
		return StepResult{Output: n.ID + "-ok"}, nil
	})
	r.Register(NodeWebhook, func(_ context.Context, _ Node, _ map[string]any) (StepResult, error) {
		return StepResult{Output: "charged"}, nil
	})

	paused, err := r.ExecuteInterruptible(context.Background(), "run-1", g, nil, map[string]bool{"charge": true})
	if err != nil || !paused.Paused || paused.Checkpoint == nil || paused.Checkpoint.PendingNodeID != "charge" {
		t.Fatalf("expected pause at charge, got %+v, %v", paused, err)
	}

	rejected, err := r.ResumeFromCheckpoint(context.Background(), g, *paused.Checkpoint, false)
	if err != nil || rejected.Paused || rejected.Steps[len(rejected.Steps)-1].Status != StatusSkipped {
		t.Fatalf("expected clean rejection skip, got %+v, %v", rejected, err)
	}

	resumed, err := r.ResumeFromCheckpoint(context.Background(), g, *paused.Checkpoint, true)
	if err != nil || resumed.Paused || resumed.Data["charge"] != "charged" || resumed.Data["done"] != "done-ok" {
		t.Fatalf("expected clean resume to completion, got %+v, %v", resumed, err)
	}
	if prepCalls != 1 {
		t.Fatalf("prep node must not re-run on resume (calls=%d)", prepCalls)
	}
}
