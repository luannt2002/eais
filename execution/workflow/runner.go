package workflow

import (
	"context"
	"errors"
	"fmt"
	"maps"

	"github.com/luannt2002/eais/core/tenant/overlay"
)

var (
	ErrGraphInvalid = errors.New("workflow: invalid graph")
	ErrUnknownKind  = errors.New("workflow: no executor registered for node kind")
)

type NodeStatus string

const (
	StatusExecuted   NodeStatus = "executed"
	StatusSkipped    NodeStatus = "skipped"
	StatusFailed     NodeStatus = "failed"
	StatusNotStarted NodeStatus = "not_started"
)

type StepResult struct {
	Output       any
	Handles      []string
	StopPipeline bool
}

type NodeExecutor func(ctx context.Context, node Node, state map[string]any) (StepResult, error)

type StepRecord struct {
	NodeID string     `json:"node_id"`
	Kind   NodeKind   `json:"kind"`
	Status NodeStatus `json:"status"`
	Output any        `json:"output,omitempty"`
	Error  string     `json:"error,omitempty"`
}

type RunResult struct {
	Data  map[string]any
	Steps []StepRecord
}

type Runner struct {
	executors map[NodeKind]NodeExecutor
}

func NewRunner() *Runner {
	return &Runner{executors: make(map[NodeKind]NodeExecutor)}
}

func (r *Runner) Register(kind NodeKind, fn NodeExecutor) {
	r.executors[kind] = fn
}

func TopoOrder(g Graph) ([]Node, error) {
	byID := make(map[string]Node, len(g.Nodes))
	inDeg := make(map[string]int, len(g.Nodes))
	adj := make(map[string][]string, len(g.Nodes))
	for _, n := range g.Nodes {
		byID[n.ID] = n
		inDeg[n.ID] = 0
	}
	for _, e := range g.Edges {
		adj[e.From] = append(adj[e.From], e.To)
		inDeg[e.To]++
	}
	queue := make([]string, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		if inDeg[n.ID] == 0 {
			queue = append(queue, n.ID)
		}
	}
	order := make([]Node, 0, len(g.Nodes))
	for len(queue) > 0 {
		id := queue[0]
		queue = queue[1:]
		order = append(order, byID[id])
		for _, dst := range adj[id] {
			inDeg[dst]--
			if inDeg[dst] == 0 {
				queue = append(queue, dst)
			}
		}
	}
	if len(order) != len(g.Nodes) {
		return nil, ErrGraphInvalid
	}
	return order, nil
}

type runOptions struct {
	runID            string
	prior            []StepRecord
	approvalRequired map[string]struct{}
	resumeAt         string
	activeIn         map[string][]string
	failFastOnErr    bool
}

func (r *Runner) Execute(ctx context.Context, g Graph, initial map[string]any) (RunResult, error) {
	res, err := r.runEngine(ctx, g, initial, runOptions{})
	return res.RunResult, err
}

func (r *Runner) runEngine(ctx context.Context, g Graph, initial map[string]any, opt runOptions) (InterruptibleResult, error) {
	if issues := ValidateGraph(g); HasErrors(issues) {
		return InterruptibleResult{}, fmt.Errorf("%w: %s", ErrGraphInvalid, issues[0].Message)
	}
	order, err := TopoOrder(g)
	if err != nil {
		return InterruptibleResult{}, err
	}
	outEdges, inSources := buildGraphMaps(g)
	activeIn := restoreActiveIn(opt.activeIn, len(g.Nodes))
	activate := func(fromID string, handles []string) {
		activateEdges(outEdges[fromID], fromID, handles, activeIn)
	}

	data := make(map[string]any, len(initial)+len(g.Nodes))
	maps.Copy(data, initial)
	ov, hasOverlay := overlay.FromContext(ctx)
	steps := make([]StepRecord, 0, len(opt.prior)+len(order))
	steps = append(steps, opt.prior...)
	stopped := false
	skipUntilResume := opt.resumeAt != ""

	for _, n := range order {
		if err := ctx.Err(); err != nil {
			return InterruptibleResult{RunResult: RunResult{Data: data, Steps: steps}}, err
		}
		if skipUntilResume {
			if n.ID != opt.resumeAt {
				if len(opt.activeIn) == 0 {
					activate(n.ID, []string{MainHandle})
				}
				continue
			}
			skipUntilResume = false
		}
		if stopped {
			steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusNotStarted})
			continue
		}
		if !isNodeActive(n, inSources[n.ID], activeIn[n.ID]) {
			steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusSkipped})
			continue
		}
		if n.Disabled {
			steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusSkipped})
			if _, isRouting := routingKinds[n.Kind]; !isRouting {
				activate(n.ID, []string{MainHandle})
			}
			continue
		}
		if hasOverlay && ov.SkipSideEffects && (isSideEffect(n.Kind) || n.Kind == NodeDebounce) {
			steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusSkipped})
			activate(n.ID, []string{MainHandle})
			continue
		}
		if _, needApproval := opt.approvalRequired[n.ID]; needApproval {
			return pauseAtNode(opt, n.ID, data, steps, activeIn), nil
		}
		execFn, ok := r.executors[n.Kind]
		if !ok {
			steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusFailed, Error: ErrUnknownKind.Error()})
			return InterruptibleResult{RunResult: RunResult{Data: data, Steps: steps}}, fmt.Errorf("%w: %s", ErrUnknownKind, n.Kind)
		}
		res, err := execFn(ctx, n, data)
		if err != nil {
			steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusFailed, Error: err.Error()})
			if opt.failFastOnErr {
				return InterruptibleResult{RunResult: RunResult{Data: data, Steps: steps}}, err
			}
			stopped = true
			continue
		}
		data[n.ID] = res.Output
		steps = append(steps, StepRecord{NodeID: n.ID, Kind: n.Kind, Status: StatusExecuted, Output: res.Output})
		if res.StopPipeline {
			stopped = true
			continue
		}
		handles := res.Handles
		if len(handles) == 0 {
			handles = []string{MainHandle}
		}
		activate(n.ID, handles)
	}
	if skipUntilResume {
		return InterruptibleResult{RunResult: RunResult{Data: data, Steps: steps}}, ErrGraphInvalid
	}
	return InterruptibleResult{RunResult: RunResult{Data: data, Steps: steps}}, nil
}

func isSideEffect(k NodeKind) bool {
	_, ok := sideEffectKinds[k]
	return ok
}

func buildGraphMaps(g Graph) (map[string][]Edge, map[string]map[string]struct{}) {
	outEdges := make(map[string][]Edge, len(g.Nodes))
	inSources := make(map[string]map[string]struct{}, len(g.Nodes))
	for _, e := range g.Edges {
		outEdges[e.From] = append(outEdges[e.From], e)
		if inSources[e.To] == nil {
			inSources[e.To] = make(map[string]struct{})
		}
		inSources[e.To][e.From] = struct{}{}
	}
	return outEdges, inSources
}

func restoreActiveIn(src map[string][]string, capHint int) map[string]map[string]struct{} {
	out := make(map[string]map[string]struct{}, capHint)
	for toID, srcs := range src {
		m := make(map[string]struct{}, len(srcs))
		for _, s := range srcs {
			m[s] = struct{}{}
		}
		out[toID] = m
	}
	return out
}

func activateEdges(edges []Edge, fromID string, handles []string, activeIn map[string]map[string]struct{}) {
	wanted := make(map[string]struct{}, len(handles))
	for _, h := range handles {
		wanted[h] = struct{}{}
	}
	for _, e := range edges {
		h := e.FromHandle
		if h == "" {
			h = MainHandle
		}
		if _, ok := wanted[h]; !ok {
			continue
		}
		if activeIn[e.To] == nil {
			activeIn[e.To] = make(map[string]struct{})
		}
		activeIn[e.To][fromID] = struct{}{}
	}
}

func pauseAtNode(opt runOptions, nodeID string, data map[string]any, steps []StepRecord, activeIn map[string]map[string]struct{}) InterruptibleResult {
	remaining := make(map[string]bool, len(opt.approvalRequired))
	for id := range opt.approvalRequired {
		if id != nodeID {
			remaining[id] = true
		}
	}
	cp := &Checkpoint{
		RunID:            opt.runID,
		PendingNodeID:    nodeID,
		Reason:           "human approval required before executing " + nodeID,
		Data:             maps.Clone(data),
		Completed:        append([]StepRecord(nil), steps...),
		ApprovalRequired: remaining,
		ActiveIn:         snapshotActiveIn(activeIn),
	}
	return InterruptibleResult{
		RunResult:  RunResult{Data: data, Steps: steps},
		Paused:     true,
		Checkpoint: cp,
	}
}

func snapshotActiveIn(src map[string]map[string]struct{}) map[string][]string {
	if len(src) == 0 {
		return nil
	}
	out := make(map[string][]string, len(src))
	for toID, set := range src {
		list := make([]string, 0, len(set))
		for fromID := range set {
			list = append(list, fromID)
		}
		out[toID] = list
	}
	return out
}

func isNodeActive(n Node, expected, got map[string]struct{}) bool {
	if len(expected) == 0 {
		return true
	}
	if n.Join == JoinAll {
		return len(got) >= len(expected)
	}
	return len(got) > 0
}
