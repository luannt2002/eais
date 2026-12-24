package httpapi

import (
	"context"
	"github.com/luannt2002/eais/internal/runtime"
	"io"
	"log/slog"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/internal/packloader"
)

func exampleApp(t *testing.T, st runtime.Store, rt *packloader.Runtime, docsDir string) *runtime.App {
	t.Helper()
	docs, err := documents.LoadMarkdown(docsDir, rt.Meta.Tenant)
	if err != nil {
		t.Fatal(err)
	}
	if err := st.Load(contracts.WithTenant(context.Background(), contracts.TenantID(rt.Meta.Tenant)), nil, nil, docs); err != nil {
		t.Fatal(err)
	}
	now, _ := time.Parse(time.RFC3339, clockForTest)
	a := &runtime.App{RT: rt, Store: st, Clock: func() time.Time { return now }, Model: &runtime.MeteredModel{Inner: &models.Extractive{}, Name: "extractive"},
		Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	a.SetAsk("v-test")
	return a
}

func loadExamplePack(t *testing.T, tenantID string) *packloader.Runtime {
	t.Helper()
	rt, err := packloader.Load(repoPath("internal/testkit/kb/pack"))
	if err != nil {
		t.Fatal(err)
	}
	rt.Meta.Tenant = tenantID
	return rt
}

func TestDuPhongS4TheoPack(t *testing.T) {
	const tn = "so-tay-mau"

	const hoi = "Nghỉ ốm đột xuất thì báo cho ai?"
	pr := contracts.Principal{ID: "u-nv", TenantID: tn, Kind: contracts.PrincipalUser, Roles: []string{"nhan-vien"}}
	ask := func(a *runtime.App, q string) (contracts.AskResponse, contracts.RoutePlan) {
		t.Helper()
		out, err := a.AskFor(a.DataVersionNow()).Handle(context.Background(), pr, contracts.AskRequest{ConversationID: "c", MessageID: "m", Text: q})
		if err != nil {
			t.Fatalf("%q: %v", q, err)
		}
		return out.Response, out.Plan
	}
	bat := loadExamplePack(t, tn)
	if bat.KnowledgeFallback != "hoi_so_tay" {
		t.Fatalf("pack ví dụ phải BẬT dự phòng S4 (knowledge_fallback: hoi_so_tay), được %q", bat.KnowledgeFallback)
	}
	tat := *bat
	tat.KnowledgeFallback = ""

	r, plan := ask(exampleApp(t, newMemStore(), bat, repoPath("internal/testkit/kb/docs")), hoi)
	if r.Outcome != contracts.OutcomeResolved || plan.Route != contracts.RouteRAG || plan.Intent.Rule != "intent:fallback" ||
		!strings.Contains(r.Answer, "báo trưởng nhóm trong buổi sáng") || len(r.Citations) == 0 || r.Citations[0].Source.DocumentID != "QT-NGHI-PHEP" {
		t.Errorf("bật: muốn RAG do dự phòng chọn, trích QT-NGHI-PHEP; được %s %s rule=%q → %q %+v", r.Outcome, plan.Route, plan.Intent.Rule, r.Answer, r.Citations)
	}
	if r, _ := ask(exampleApp(t, newMemStore(), &tat, repoPath("internal/testkit/kb/docs")), hoi); r.Outcome != contracts.OutcomeOutOfScope {
		t.Errorf("tắt: cùng câu phải OUT_OF_SCOPE như trước khi bật, được %s → %q", r.Outcome, r.Answer)
	}
	if r, _ := ask(exampleApp(t, newMemStore(), bat, repoPath("internal/testkit/kb/docs")), "Căng tin mở cửa vào cuối tuần không?"); r.Outcome != contracts.OutcomeOutOfScope {
		t.Errorf("bật, câu ngoài kho: muốn OUT_OF_SCOPE, được %s → %q", r.Outcome, r.Answer)
	}
	ct, err := packloader.Load(repoPath("internal/testkit/pack"))
	if err != nil {
		t.Fatal(err)
	}
	if ct.KnowledgeFallback != "" {
		t.Errorf("pack tham chiếu construction phải giữ TẮT dự phòng S4, được %q", ct.KnowledgeFallback)
	}
}
