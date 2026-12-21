package pipeline

import (
	"context"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/brief"
	"github.com/luannt2002/eais/observability/traces"
)

type BriefObserver interface {
	Observe(ctx context.Context, pr contracts.Principal, text string, now time.Time) (brief.Observation, error)
}

type briefLinesKey struct{}

func briefLinesFrom(ctx context.Context) []string {
	l, _ := ctx.Value(briefLinesKey{}).([]string)
	return l
}

func (a *Ask) observeBrief(ctx context.Context, pr contracts.Principal, text string, now time.Time) (context.Context, brief.Observation) {
	if a.Deps.Brief == nil {
		return ctx, brief.Observation{}
	}
	obs, err := a.Deps.Brief.Observe(ctx, pr, text, now)
	if err != nil {
		return ctx, brief.Observation{}
	}
	lines := obs.Lines
	if obs.ResolvedRef != "" {
		lines = append(append([]string(nil), lines...), "selected_ref: "+obs.ResolvedRef)
	}
	if len(lines) > 0 {
		ctx = context.WithValue(ctx, briefLinesKey{}, lines)
	}
	return ctx, obs
}

type briefRefRecorder interface {
	RecordResultRefs(ctx context.Context, pr contracts.Principal, ids []string) error
}

func (a *Ask) recordBriefResultRefs(ctx context.Context, pr contracts.Principal, ev []contracts.Evidence) {
	if a.Deps.Brief == nil || len(ev) == 0 {
		return
	}
	rec, ok := a.Deps.Brief.(briefRefRecorder)
	if !ok {
		return
	}
	ids := make([]string, 0, len(ev))
	for _, e := range ev {
		if e.ID != "" {
			ids = append(ids, e.ID)
		}
	}
	_ = rec.RecordResultRefs(ctx, pr, ids)
}

func (a *Ask) briefConflictOutcome(pr contracts.Principal, text, traceID string, tr *traces.Trace, now time.Time, obs brief.Observation) Outcome {
	q := obs.Question
	resp := contracts.AskResponse{
		Answer:        q.Text,
		Outcome:       contracts.OutcomeClarificationRequired,
		Route:         contracts.RouteClarification,
		Clarification: &contracts.Clarification{Question: q.Text, Missing: []string{q.Key}},
		Verdict:       contracts.Verdict{Pass: true, Action: contracts.ActionClarify},
		PackVersion:   a.RT.PackVersion,
		TraceID:       traceID,
	}
	plan := contracts.RoutePlan{Route: contracts.RouteClarification, Template: "brief_conflict", Outcome: contracts.OutcomeClarificationRequired}
	scrubbed := a.scrubText(text)
	d := a.decision(pr, now, scrubbed, contracts.NormalizedInput{Raw: scrubbed}, contracts.Resolution{}, contracts.Intent{}, resp)
	return Outcome{Response: resp, Plan: plan, Decision: d, Spans: tr.Spans(), TotalMs: tr.TotalMs()}
}
