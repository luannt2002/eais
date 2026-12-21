package pipeline

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/brief"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
)

var briefTestZone = time.FixedZone("ICT", 7*3600)

func briefAsk(obs BriefObserver) *Ask {
	return &Ask{RT: &packloader.Runtime{PackVersion: "v1"}, Deps: Deps{Brief: obs}}
}

type failingObserver struct{}

func (failingObserver) Observe(context.Context, contracts.Principal, string, time.Time) (brief.Observation, error) {
	return brief.Observation{}, errors.New("db down")
}

func TestObserveBriefDisabledIsNoop(t *testing.T) {
	ctx, obs := briefAsk(nil).observeBrief(context.Background(), contracts.Principal{}, "ngân sách 10 triệu", time.Now())
	if obs.Question != nil || len(obs.Lines) != 0 || briefLinesFrom(ctx) != nil {
		t.Fatal("flag tắt thì không được đổi hành vi")
	}
}

func TestObserveBriefFailsOpen(t *testing.T) {
	ctx, obs := briefAsk(failingObserver{}).observeBrief(context.Background(), contracts.Principal{}, "x", time.Now())
	if obs.Question != nil || briefLinesFrom(ctx) != nil {
		t.Fatal("lỗi store phải fail-open, không chặn câu hỏi")
	}
}

func TestObserveBriefPublishesLinesAndConflictClarifies(t *testing.T) {
	svc := brief.NewService(brief.NewStore(), nil)
	a := briefAsk(svc)
	pr := contracts.Principal{ID: "u1", TenantID: "t1"}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, briefTestZone)
	ctx, obs := a.observeBrief(context.Background(), pr, "ngân sách 10 triệu", now)
	if obs.Question != nil || len(briefLinesFrom(ctx)) != 1 {
		t.Fatalf("%+v %v", obs, briefLinesFrom(ctx))
	}
	_, obs = a.observeBrief(context.Background(), pr, "ngân sách 12 triệu", now)
	if obs.Question == nil {
		t.Fatal("phải sinh câu hỏi conflict")
	}
	out := a.briefConflictOutcome(pr, "ngân sách 12 triệu", "trace-1", traces.New(nil), now, obs)
	r := out.Response
	if r.Outcome != contracts.OutcomeClarificationRequired || r.Route != contracts.RouteClarification ||
		r.Verdict.Action != contracts.ActionClarify || !strings.Contains(r.Answer, "10000000") || !strings.Contains(r.Answer, "12000000") {
		t.Fatalf("%+v", r)
	}
}

func TestRecentHistoryShrinksOnlyWhenBriefPresent(t *testing.T) {
	h := NewMemoryHistory(10)
	pr := contracts.Principal{ID: "u1", TenantID: "t1"}
	for i := 0; i < 3; i++ {
		_ = h.Append(context.Background(), pr.TenantID, pr.ID, "c1", Turn{Question: "q", Answer: "a"})
	}
	a := briefAsk(nil)
	a.Deps.History = h
	a.BriefHistoryTurns = 1
	plain, _ := a.recentHistory(context.Background(), pr, "c1")
	withBrief, _ := a.recentHistory(context.WithValue(context.Background(), briefLinesKey{}, []string{"k: v"}), pr, "c1")
	if len(plain) != 3 || len(withBrief) != 1 {
		t.Fatalf("không có brief giữ 3 lượt, có brief còn 1: %d %d", len(plain), len(withBrief))
	}
	a.BriefHistoryTurns = 0
	same, _ := a.recentHistory(context.WithValue(context.Background(), briefLinesKey{}, []string{"k: v"}), pr, "c1")
	if len(same) != 3 {
		t.Fatal("mặc định không đổi hành vi")
	}
}

func TestRecordBriefResultRefsPublishesSelectedRef(t *testing.T) {
	svc := brief.NewService(brief.NewStore(), nil)
	a := briefAsk(svc)
	pr := contracts.Principal{ID: "u1", TenantID: "t1"}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, briefTestZone)
	a.recordBriefResultRefs(context.Background(), pr, []contracts.Evidence{{ID: "ev-a"}, {ID: "ev-b"}})
	ctx, obs := a.observeBrief(context.Background(), pr, "xem mục thứ 2", now)
	if obs.ResolvedRef != "ev-b" {
		t.Fatalf("expected ev-b, got %q", obs.ResolvedRef)
	}
	found := false
	for _, l := range briefLinesFrom(ctx) {
		if l == "selected_ref: ev-b" {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected selected_ref line in context, got %v", briefLinesFrom(ctx))
	}
}
