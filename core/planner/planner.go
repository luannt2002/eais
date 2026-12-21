package planner

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"
)

const ExecCode = "code"

type Budget struct {
	MaxInputTokens  int
	MaxOutputTokens int
	MaxModelCalls   int
	TimeoutMS       int
}

type FailurePolicy struct {
	MaxRetries       int
	FallbackExecutor string
	ReplanOnFail     bool
}

type Subtask struct {
	ID                string
	Goal              string
	Executor          string
	AllowedTools      []string
	DependsOn         []string
	DoneWhen          string
	Budget            Budget
	NeedsConfirmation bool
	OnFailure         FailurePolicy
}

type Plan struct {
	ID                string
	Subtasks          []Subtask
	TotalBudgetTokens int
}

type Usage struct{ InputTokens, OutputTokens, ModelCalls int }

func (u Usage) Total() int { return u.InputTokens + u.OutputTokens }

type Executor interface {
	Run(ctx context.Context, st Subtask, inputs map[string]any) (any, Usage, error)
}

type DoneCheck func(output any) error

type Status string

const (
	StDone                 Status = "done"
	StFailed               Status = "failed"
	StSkipped              Status = "skipped"
	StAwaitingConfirmation Status = "awaiting_confirmation"
	StBudgetExceeded       Status = "budget_exceeded"
)

type Result struct {
	ID       string
	Status   Status
	Output   any
	Usage    Usage
	Attempts int
	Err      string
	Fallback bool
}

type Report struct {
	Results     map[string]*Result
	TotalTokens int
	EarlyStop   bool
	NeedsReplan bool
}

var (
	ErrCycle = errors.New("planner: DAG có chu trình")
)

func (p Plan) Validate() ([][]string, error) {
	idx := map[string]*Subtask{}
	for i := range p.Subtasks {
		s := &p.Subtasks[i]
		if s.ID == "" || idx[s.ID] != nil {
			return nil, fmt.Errorf("planner: id rỗng hoặc trùng: %q", s.ID)
		}
		if s.Executor == "" {
			return nil, fmt.Errorf("planner: %s thiếu executor", s.ID)
		}
		if s.Executor == ExecCode && s.Budget.MaxModelCalls > 0 {
			return nil, fmt.Errorf("planner: %s là code nhưng xin budget model", s.ID)
		}
		idx[s.ID] = s
	}
	indeg := map[string]int{}
	for _, s := range p.Subtasks {
		for _, d := range s.DependsOn {
			if idx[d] == nil {
				return nil, fmt.Errorf("planner: %s phụ thuộc %q không tồn tại", s.ID, d)
			}
			indeg[s.ID]++
		}
	}
	var levels [][]string
	done := 0
	for done < len(p.Subtasks) {
		var lvl []string
		for _, s := range p.Subtasks {
			if indeg[s.ID] == 0 && !contains(flatten(levels), s.ID) {
				lvl = append(lvl, s.ID)
			}
		}
		if len(lvl) == 0 {
			return nil, ErrCycle
		}
		for _, id := range lvl {
			for _, s := range p.Subtasks {
				if contains(s.DependsOn, id) {
					indeg[s.ID]--
				}
			}
		}
		levels = append(levels, lvl)
		done += len(lvl)
	}
	return levels, nil
}

func contains(a []string, x string) bool {
	for _, v := range a {
		if v == x {
			return true
		}
	}
	return false
}

func flatten(l [][]string) []string {
	var o []string
	for _, x := range l {
		o = append(o, x...)
	}
	return o
}

type Runner struct {
	Executors   map[string]Executor
	Checks      map[string]DoneCheck
	MaxParallel int
}

func (r *Runner) Run(ctx context.Context, p Plan) (*Report, error) {
	levels, err := p.Validate()
	if err != nil {
		return nil, err
	}
	byID := map[string]Subtask{}
	for _, s := range p.Subtasks {
		byID[s.ID] = s
	}
	rep := &Report{Results: map[string]*Result{}}
	var mu sync.Mutex
	par := r.MaxParallel
	if par <= 0 {
		par = 4
	}
	sem := make(chan struct{}, par)

	for _, lvl := range levels {
		var wg sync.WaitGroup
		for _, id := range lvl {
			st := byID[id]
			mu.Lock()
			blocked := ""
			inputs := map[string]any{}
			for _, d := range st.DependsOn {
				if dr := rep.Results[d]; dr == nil || dr.Status != StDone {
					blocked = d
					break
				}
				inputs[d] = rep.Results[d].Output
			}
			overBudget := p.TotalBudgetTokens > 0 && rep.TotalTokens >= p.TotalBudgetTokens
			if blocked != "" {
				rep.Results[id] = &Result{ID: id, Status: StSkipped, Err: "dependency " + blocked + " chưa done"}
				mu.Unlock()
				continue
			}
			if overBudget && st.Executor != ExecCode {
				rep.Results[id] = &Result{ID: id, Status: StBudgetExceeded, Err: "vượt tổng ngân sách kế hoạch"}
				rep.EarlyStop, rep.NeedsReplan = true, true
				mu.Unlock()
				continue
			}
			if st.NeedsConfirmation {
				rep.Results[id] = &Result{ID: id, Status: StAwaitingConfirmation}
				mu.Unlock()
				continue
			}
			mu.Unlock()

			wg.Add(1)
			sem <- struct{}{}
			go func() {
				defer wg.Done()
				defer func() { <-sem }()
				res := r.runOne(ctx, st, inputs)
				mu.Lock()
				rep.Results[st.ID] = res
				rep.TotalTokens += res.Usage.Total()
				if res.Status == StBudgetExceeded || (res.Status == StFailed && st.OnFailure.ReplanOnFail) {
					rep.NeedsReplan = true
				}
				mu.Unlock()
			}()
		}
		wg.Wait()
	}
	return rep, nil
}

func (r *Runner) runOne(ctx context.Context, st Subtask, inputs map[string]any) *Result {
	res := &Result{ID: st.ID}
	execName := st.Executor
	try := func(name string) (any, bool) {
		ex := r.Executors[name]
		if ex == nil {
			res.Err = "không có executor " + name
			return nil, false
		}
		for attempt := 0; attempt <= st.OnFailure.MaxRetries; attempt++ {
			if ctx.Err() != nil {
				res.Err = ctx.Err().Error()
				return nil, false
			}
			cctx := ctx
			cancel := func() {}
			if st.Budget.TimeoutMS > 0 {
				cctx, cancel = context.WithTimeout(ctx, time.Duration(st.Budget.TimeoutMS)*time.Millisecond)
			}
			out, u, err := ex.Run(cctx, st, inputs)
			cancel()
			res.Attempts++

			res.Usage.InputTokens += u.InputTokens
			res.Usage.OutputTokens += u.OutputTokens
			res.Usage.ModelCalls += u.ModelCalls
			if name == ExecCode && u.ModelCalls > 0 {
				res.Err = "executor code không được gọi model"
				return nil, false
			}
			if over(st.Budget, res.Usage) {
				res.Status, res.Err = StBudgetExceeded, "vượt budget subtask"
				return nil, false
			}
			if err == nil && st.DoneWhen != "" {
				chk := r.Checks[st.DoneWhen]
				if chk == nil {
					err = fmt.Errorf("done_when %q chưa đăng ký", st.DoneWhen)
				} else {
					err = chk(out)
				}
			}
			if err == nil {
				return out, true
			}
			res.Err = err.Error()
		}
		return nil, false
	}
	out, ok := try(execName)
	if !ok && res.Status != StBudgetExceeded && st.OnFailure.FallbackExecutor != "" && ctx.Err() == nil {
		res.Fallback = true
		out, ok = try(st.OnFailure.FallbackExecutor)
	}
	switch {
	case ok:
		res.Status, res.Output, res.Err = StDone, out, ""
	case res.Status == StBudgetExceeded:
	default:
		res.Status = StFailed
	}
	return res
}

func over(b Budget, u Usage) bool {
	return (b.MaxInputTokens > 0 && u.InputTokens > b.MaxInputTokens) ||
		(b.MaxOutputTokens > 0 && u.OutputTokens > b.MaxOutputTokens) ||
		(b.MaxModelCalls > 0 && u.ModelCalls > b.MaxModelCalls)
}
