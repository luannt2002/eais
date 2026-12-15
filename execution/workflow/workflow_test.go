package workflow

import (
	"context"
	"errors"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"testing"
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

func TestRunnerDiamondJoinOverlaySkipAndJSONRepair(t *testing.T) {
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

	var parsed struct {
		Name string `json:"name"`
		Qty  int    `json:"qty"`
	}
	messy := "Here is the payload:\n{\n  /* note */\n  “name”: “Widget”,\n  \"qty\": 3,\n}\nThanks!"
	if err := RepairAndUnmarshal(messy, &parsed); err != nil {
		t.Fatalf("RepairAndUnmarshal: %v", err)
	}
	if parsed.Name != "Widget" || parsed.Qty != 3 {
		t.Fatalf("unexpected parsed struct: %+v", parsed)
	}
}

func TestInterruptibleCheckpointPauseAndResume(t *testing.T) {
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

	resumed, err := r.ResumeFromCheckpoint(context.Background(), g, *paused.Checkpoint, true)
	if err != nil || resumed.Paused || resumed.Data["charge"] != "charged" || resumed.Data["done"] != "done-ok" {
		t.Fatalf("expected clean resume to completion, got %+v, %v", resumed, err)
	}
	if prepCalls != 1 {
		t.Fatalf("prep node must not re-run on resume (calls=%d)", prepCalls)
	}
}

func TestParallelToolDispatcherAndSelfCorrectionFeedback(t *testing.T) {
	d := NewParallelToolDispatcher(2)
	d.Register("lookup", RegisteredTool{
		Validate: func(args map[string]any) error {
			if _, ok := args["sku"]; !ok {
				return errors.New("missing required field sku")
			}
			return nil
		},
		Handler: func(_ context.Context, args map[string]any) (any, error) {
			return "price:" + args["sku"].(string), nil
		},
	})

	res := d.Dispatch(context.Background(), []ToolCallRequest{
		{CallID: "c1", ToolName: "lookup", Arguments: `{“sku”: “WB1”,}`},
		{CallID: "c2", ToolName: "lookup", Arguments: `{}`},
		{CallID: "c3", ToolName: "unknown", Arguments: `{}`},
	}, 0)

	if len(res) != 3 || res[0].Err != nil || res[0].Output != "price:WB1" {
		t.Fatalf("expected c1 repaired & succeeded, got %+v", res[0])
	}
	if !res[1].Retriable || res[1].CorrectionFeedback == "" {
		t.Fatalf("expected c2 retriable correction feedback, got %+v", res[1])
	}
	if !res[2].Retriable || res[2].CorrectionFeedback == "" {
		t.Fatalf("expected c3 unknown tool feedback, got %+v", res[2])
	}
}
