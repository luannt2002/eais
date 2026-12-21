package planner

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
)

type fn func(st Subtask, in map[string]any) (any, Usage, error)

func (f fn) Run(_ context.Context, st Subtask, in map[string]any) (any, Usage, error) {
	return f(st, in)
}

func TestValidateRejectsCycleAndBadDeps(t *testing.T) {
	_, err := Plan{Subtasks: []Subtask{
		{ID: "A", Executor: ExecCode, DependsOn: []string{"B"}}, {ID: "B", Executor: ExecCode, DependsOn: []string{"A"}}}}.Validate()
	if !errors.Is(err, ErrCycle) {
		t.Fatalf("phải ErrCycle: %v", err)
	}
	if _, err = (Plan{Subtasks: []Subtask{{ID: "A", Executor: ExecCode, DependsOn: []string{"Z"}}}}).Validate(); err == nil {
		t.Fatal("dep không tồn tại phải lỗi")
	}
	if _, err = (Plan{Subtasks: []Subtask{{ID: "A", Executor: ExecCode, Budget: Budget{MaxModelCalls: 1}}}}).Validate(); err == nil {
		t.Fatal("code xin budget model phải lỗi")
	}
}

func TestCodeFirstZeroTokens(t *testing.T) {
	r := &Runner{Executors: map[string]Executor{ExecCode: fn(func(st Subtask, in map[string]any) (any, Usage, error) {
		return st.ID + "-ok", Usage{}, nil
	})}}
	rep, err := r.Run(context.Background(), Plan{Subtasks: []Subtask{
		{ID: "S1", Executor: ExecCode}, {ID: "S2", Executor: ExecCode, DependsOn: []string{"S1"}}}})
	if err != nil || rep.TotalTokens != 0 || rep.Results["S2"].Status != StDone {
		t.Fatalf("%+v %v", rep, err)
	}
}

func TestCodeExecutorCallingModelFails(t *testing.T) {
	r := &Runner{Executors: map[string]Executor{ExecCode: fn(func(Subtask, map[string]any) (any, Usage, error) {
		return nil, Usage{ModelCalls: 1, InputTokens: 5}, nil
	})}}
	rep, _ := r.Run(context.Background(), Plan{Subtasks: []Subtask{{ID: "S1", Executor: ExecCode}}})
	if rep.Results["S1"].Status != StFailed {
		t.Fatal("code gọi model phải fail")
	}
}

func TestRetryFallbackAndDoneWhen(t *testing.T) {
	var n int32
	r := &Runner{
		Executors: map[string]Executor{
			"llm": fn(func(Subtask, map[string]any) (any, Usage, error) {
				atomic.AddInt32(&n, 1)
				return "bad", Usage{InputTokens: 10, OutputTokens: 5, ModelCalls: 1}, nil
			}),
			"llm-small": fn(func(Subtask, map[string]any) (any, Usage, error) {
				return "good", Usage{InputTokens: 3, OutputTokens: 2, ModelCalls: 1}, nil
			}),
		},
		Checks: map[string]DoneCheck{"is_good": func(o any) error {
			if o != "good" {
				return errors.New("chưa good")
			}
			return nil
		}},
	}
	rep, _ := r.Run(context.Background(), Plan{Subtasks: []Subtask{{ID: "S1", Executor: "llm", DoneWhen: "is_good",
		OnFailure: FailurePolicy{MaxRetries: 1, FallbackExecutor: "llm-small"}}}})
	res := rep.Results["S1"]
	if res.Status != StDone || !res.Fallback || n != 2 || res.Usage.Total() != 35 {
		t.Fatalf("%+v n=%d", res, n)
	}
}

func TestBudgetExceededAndReplan(t *testing.T) {
	r := &Runner{Executors: map[string]Executor{"llm": fn(func(Subtask, map[string]any) (any, Usage, error) {
		return "x", Usage{InputTokens: 900, OutputTokens: 200, ModelCalls: 1}, nil
	})}}
	rep, _ := r.Run(context.Background(), Plan{Subtasks: []Subtask{
		{ID: "S1", Executor: "llm", Budget: Budget{MaxInputTokens: 1000, MaxOutputTokens: 100}}}})
	if rep.Results["S1"].Status != StBudgetExceeded || !rep.NeedsReplan {
		t.Fatalf("%+v", rep.Results["S1"])
	}
}

func TestTotalBudgetEarlyStopKeepsCodeSteps(t *testing.T) {
	r := &Runner{Executors: map[string]Executor{
		"llm": fn(func(Subtask, map[string]any) (any, Usage, error) {
			return "x", Usage{InputTokens: 100, ModelCalls: 1}, nil
		}),
		ExecCode: fn(func(Subtask, map[string]any) (any, Usage, error) { return "c", Usage{}, nil }),
	}}
	rep, _ := r.Run(context.Background(), Plan{TotalBudgetTokens: 100, Subtasks: []Subtask{
		{ID: "S1", Executor: "llm"},
		{ID: "S2", Executor: "llm", DependsOn: []string{"S1"}},
	}})
	if rep.Results["S2"].Status != StBudgetExceeded || !rep.EarlyStop {
		t.Fatalf("%+v", rep.Results["S2"])
	}
}

func TestConfirmationGateBlocksDownstream(t *testing.T) {
	var ran int32
	r := &Runner{Executors: map[string]Executor{ExecCode: fn(func(Subtask, map[string]any) (any, Usage, error) {
		atomic.AddInt32(&ran, 1)
		return "ok", Usage{}, nil
	})}}
	rep, _ := r.Run(context.Background(), Plan{Subtasks: []Subtask{
		{ID: "S1", Executor: ExecCode},
		{ID: "S2", Executor: ExecCode, DependsOn: []string{"S1"}, NeedsConfirmation: true},
		{ID: "S3", Executor: ExecCode, DependsOn: []string{"S2"}},
	}})
	if rep.Results["S2"].Status != StAwaitingConfirmation || rep.Results["S3"].Status != StSkipped || ran != 1 {
		t.Fatalf("S2=%+v S3=%+v ran=%d", rep.Results["S2"], rep.Results["S3"], ran)
	}
}

func TestParallelIndependentBranches(t *testing.T) {
	r := &Runner{Executors: map[string]Executor{ExecCode: fn(func(st Subtask, in map[string]any) (any, Usage, error) {
		return len(in), Usage{}, nil
	})}, MaxParallel: 2}
	rep, _ := r.Run(context.Background(), Plan{Subtasks: []Subtask{
		{ID: "A", Executor: ExecCode}, {ID: "B", Executor: ExecCode}, {ID: "C", Executor: ExecCode, DependsOn: []string{"A", "B"}}}})
	if rep.Results["C"].Output != 2 {
		t.Fatalf("điểm đồng bộ phải nhận output của cả A và B: %+v", rep.Results["C"])
	}
}
