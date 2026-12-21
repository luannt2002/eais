package telemetry

import (
	"encoding/json"
	"errors"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	UsageProvider  = "provider"
	UsageEstimated = "estimated"
)

type Call struct {
	CallID            string  `json:"call_id"`
	Turn              int     `json:"turn"`
	Agent             string  `json:"agent"`
	SubtaskID         string  `json:"subtask_id"`
	Purpose           string  `json:"purpose"`
	InputTokens       int     `json:"input_tokens"`
	CachedInputTokens int     `json:"cached_input_tokens"`
	OutputTokens      int     `json:"output_tokens"`
	UsageSource       string  `json:"usage_source"`
	RetryOf           *string `json:"retry_of"`
	LatencyMS         int64   `json:"latency_ms"`
}

type Subtask struct {
	ID          string `json:"id"`
	Status      string `json:"status"`
	TokensUsed  int    `json:"tokens_used"`
	TokenBudget int    `json:"token_budget"`
}

type Totals struct {
	Calls        int `json:"calls"`
	InputTokens  int `json:"input_tokens"`
	OutputTokens int `json:"output_tokens"`
	TotalTokens  int `json:"total_tokens"`
}

type Task struct {
	TaskID     string          `json:"task_id"`
	DurationMS int64           `json:"duration_ms"`
	Plan       json.RawMessage `json:"plan"`
	Subtasks   []Subtask       `json:"subtasks"`
	Calls      []Call          `json:"calls"`
	Totals     Totals          `json:"totals"`
}

type Log struct {
	RunID        string `json:"run_id"`
	Model        string `json:"model"`
	ProviderHost string `json:"provider_host"`
	Tasks        []Task `json:"tasks"`
	DroppedCalls int    `json:"dropped_calls"`
}

const MaxCalls = 20000

type Usage struct {
	Reported          bool
	InputTokens       int
	CachedInputTokens int
	OutputTokens      int
}

type Recorder struct {
	mu      sync.Mutex
	log     Log
	current string
	started map[string]time.Time
	seq     int
	scrub   func(string) string
}

func New(runID, model, providerHost string, scrub func(string) string) *Recorder {
	return &Recorder{log: Log{RunID: runID, Model: model, ProviderHost: providerHost, Tasks: []Task{}},
		started: map[string]time.Time{}, scrub: scrub}
}

func (r *Recorder) SetTask(id string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.current = id
	if _, ok := r.started[id]; !ok {
		r.started[id] = now
	}
}

func (r *Recorder) task(id string) *Task {
	for i := range r.log.Tasks {
		if r.log.Tasks[i].TaskID == id {
			return &r.log.Tasks[i]
		}
	}
	r.log.Tasks = append(r.log.Tasks, Task{TaskID: id, Plan: json.RawMessage("null"), Subtasks: []Subtask{}, Calls: []Call{}})
	return &r.log.Tasks[len(r.log.Tasks)-1]
}

func estimate(text string) int { return (utf8.RuneCountInString(text) + 3) / 4 }

func (r *Recorder) RecordCall(turn int, agent, subtaskID, purpose string, u Usage, inText, outText string, retryOf *string, latency time.Duration) string {
	r.mu.Lock()
	cur := r.current
	r.mu.Unlock()
	return r.RecordCallFor(cur, turn, agent, subtaskID, purpose, u, inText, outText, retryOf, latency)
}

func (r *Recorder) RecordCallFor(taskID string, turn int, agent, subtaskID, purpose string, u Usage, inText, outText string, retryOf *string, latency time.Duration) string {
	r.mu.Lock()
	defer r.mu.Unlock()
	total := 0
	for i := range r.log.Tasks {
		total += len(r.log.Tasks[i].Calls)
	}
	if total >= MaxCalls {
		r.log.DroppedCalls++
		return ""
	}
	r.seq++
	id := "c" + itoa(r.seq)
	c := Call{CallID: id, Turn: turn, Agent: agent, SubtaskID: subtaskID, Purpose: purpose,
		RetryOf: retryOf, LatencyMS: latency.Milliseconds()}
	if u.Reported {
		c.InputTokens, c.CachedInputTokens, c.OutputTokens, c.UsageSource = u.InputTokens, u.CachedInputTokens, u.OutputTokens, UsageProvider
	} else {
		c.InputTokens, c.OutputTokens, c.UsageSource = estimate(inText), estimate(outText), UsageEstimated
	}
	t := r.task(taskID)
	t.Calls = append(t.Calls, c)
	return id
}

func (r *Recorder) SetPlan(planJSON []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if json.Valid(planJSON) {
		r.task(r.current).Plan = append(json.RawMessage(nil), planJSON...)
	}
}

func (r *Recorder) SetSubtasks(s []Subtask) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.task(r.current).Subtasks = append([]Subtask(nil), s...)
}

func (r *Recorder) Finish(taskID string, now time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if s, ok := r.started[taskID]; ok {
		r.task(taskID).DurationMS = now.Sub(s).Milliseconds()
	}
}

var ErrNoScrubber = errors.New("telemetry: thiếu scrubber — từ chối xuất để tránh lộ secret/PII")

func (r *Recorder) Export() ([]byte, error) {
	if r.scrub == nil {
		return nil, ErrNoScrubber
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := r.log
	cp.Tasks = make([]Task, len(r.log.Tasks))
	for i, t := range r.log.Tasks {
		t.Totals = Totals{}
		for _, c := range t.Calls {
			t.Totals.Calls++
			t.Totals.InputTokens += c.InputTokens
			t.Totals.OutputTokens += c.OutputTokens
		}
		t.Totals.TotalTokens = t.Totals.InputTokens + t.Totals.OutputTokens
		cp.Tasks[i] = t
	}
	raw, err := json.Marshal(cp)
	if err != nil {
		return nil, err
	}
	out := []byte(r.scrub(string(raw)))
	if !json.Valid(out) {
		return nil, errors.New("telemetry: scrubber làm hỏng JSON")
	}
	return out, nil
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
