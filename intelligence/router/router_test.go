package router

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/intelligence/intent"
	"strings"
	"sync"
	"testing"
)

func TestAllowsIsFailClosed(t *testing.T) {
	pol := policy.New(map[string]policy.RoleDef{
		"director": {Capabilities: []string{"metrics.read"}, Scope: "all"},
		"driver":   {Scope: "attribute"},
	})
	director := contracts.Principal{Roles: []string{"director"}}
	driver := contracts.Principal{Roles: []string{"driver"}}
	for _, c := range []struct {
		name string
		pr   contracts.Principal
		cap  string
		want bool
	}{
		{"có đúng capability", director, "metrics.read", true},
		{"capability khác", director, "documents.read", false},
		{"capability rỗng", director, "", false},
		{"vai không có capability", driver, "metrics.read", false},
		{"vai lạ", contracts.Principal{Roles: []string{"ghost"}}, "metrics.read", false},
	} {
		if got := pol.Allows(c.pr, c.cap); got != c.want {
			t.Errorf("%s: Allows = %v, muốn %v", c.name, got, c.want)
		}
	}
}

func TestRouteClarificationReasonDetails(t *testing.T) {
	yes := func(string) bool { return true }
	set, err := intent.Compile([]intent.Def{{
		Name: "q", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Capability: "metrics.read",
		Slots: []intent.SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}},
	}}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	pol := policy.New(map[string]policy.RoleDef{"director": {Capabilities: []string{"metrics.read"}, Scope: "all"}})
	pr := contracts.Principal{Roles: []string{"director"}}
	lineage := func(contracts.EntityRef) []string { return nil }
	ex, rl := contracts.EntityRef{ID: "EX-03", Type: "equipment"}, contracts.EntityRef{ID: "RL-02", Type: "equipment"}
	for _, c := range []struct {
		name    string
		unclear intent.Unclear
		want    string
	}{
		{"khe thiếu thật", intent.Unclear{}, "thiếu khe bắt buộc: subject"},
		{"nhiều thực thể", intent.Unclear{Entities: []contracts.EntityRef{ex, rl}}, "nhiều giá trị khác nhau hoặc ngày hỏng cho khe: subject"},
		{"ngày hỏng", intent.Unclear{Invalid: []string{"31/02"}}, "nhiều giá trị khác nhau hoặc ngày hỏng cho khe: subject"},
	} {
		cls := intent.Result{Intent: contracts.Intent{Name: "q", Missing: []string{"subject"}}, Unclear: c.unclear}
		plan := Route(set, cls, contracts.NormalizedInput{}, pr, pol, Settings{}, lineage)
		if plan.Route != contracts.RouteClarification || plan.Outcome != contracts.OutcomeClarificationRequired || plan.Template != "clarify_missing" {
			t.Errorf("%s: route/outcome/template = %s/%s/%s", c.name, plan.Route, plan.Outcome, plan.Template)
		}
		if !strings.Contains(plan.Reason, c.want) {
			t.Errorf("%s: lý do = %q, muốn chứa %q", c.name, plan.Reason, c.want)
		}
	}
}

func TestRouteChecksSlotsInDeterministicOrder(t *testing.T) {
	yes := func(string) bool { return true }
	set, err := intent.Compile([]intent.Def{{
		Name: "q2", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Capability: "metrics.read",
		Slots: []intent.SlotDef{
			{Name: "z_may", From: "entity", Types: []string{"equipment"}, Required: true},
			{Name: "a_may", From: "entity", Types: []string{"equipment"}, Required: true},
			{Name: "m_may", From: "entity", Types: []string{"equipment"}, Required: true},
		},
	}}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	pol := policy.New(map[string]policy.RoleDef{"eng": {Capabilities: []string{"metrics.read"}, Scope: "attribute"}})
	pr := contracts.Principal{Roles: []string{"eng"}, Attributes: map[string]string{"entity_scope": "PRJ-X"}}
	lineage := func(e contracts.EntityRef) []string { return []string{e.Key, "PRJ-KHAC"} }
	slot := func(name, key string) contracts.Slot {
		return contracts.Slot{Name: name, Entity: &contracts.EntityRef{ID: key, Key: key, Type: "equipment"}}
	}
	cls := intent.Result{Intent: contracts.Intent{Name: "q2", Slots: map[string]contracts.Slot{
		"z_may": slot("z_may", "EX-ZZ"), "a_may": slot("a_may", "EX-AA"), "m_may": slot("m_may", "EX-MM"),
	}}}
	for i := range 200 {
		plan := Route(set, cls, contracts.NormalizedInput{}, pr, pol, Settings{}, lineage)
		if plan.Route != contracts.RouteReject || plan.Reason != "thực thể EX-AA ngoài phạm vi dữ liệu của người hỏi" {
			t.Fatalf("lần %d: route %s, lý do %q — muốn REJECT nêu EX-AA (khe a_may, đứng đầu theo tên)", i, plan.Route, plan.Reason)
		}
	}
}

func TestRouteMultiRoleSingleRoleScope(t *testing.T) {
	yes := func(string) bool { return true }
	subject := []intent.SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}}
	set, err := intent.Compile([]intent.Def{
		{Name: "q", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Capability: "metrics.read", Slots: subject},
		{Name: "a", Route: "SQL_QUERY", Keywords: []string{"xuất"}, Capability: "a.read", Slots: subject},
		{Name: "b", Route: "SQL_QUERY", Keywords: []string{"báo"}, Capability: "b.read", Slots: subject},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	pol := policy.New(map[string]policy.RoleDef{
		"eng":  {Capabilities: []string{"metrics.read"}, Scope: "attribute"},
		"xem":  {Scope: "all"},
		"x":    {Capabilities: []string{"a.read"}, Scope: "all"},
		"y":    {Capabilities: []string{"a.read", "b.read"}, Scope: "attribute"},
		"boss": {Capabilities: []string{"metrics.read"}, Scope: "all"},
	})
	parent := map[string]string{"EX-03": "PRJ-A", "DZ-03": "PRJ-B"}
	lineage := func(e contracts.EntityRef) []string { return []string{e.Key, parent[e.Key]} }
	ex := contracts.EntityRef{ID: "EX-03", Key: "EX-03", Type: "equipment"}
	dz := contracts.EntityRef{ID: "DZ-03", Key: "DZ-03", Type: "equipment"}
	filled := func(name string, e contracts.EntityRef) contracts.Intent {
		return contracts.Intent{Name: name, Slots: map[string]contracts.Slot{"subject": {Name: "subject", Entity: &e}}}
	}
	who := func(roles ...string) contracts.Principal {
		return contracts.Principal{Roles: roles, Attributes: map[string]string{"entity_scope": "PRJ-A"}}
	}
	type ke struct {
		route            contracts.RouteKind
		outcome          contracts.Outcome
		template, reason string
		intent           string
		subject, missing any
	}
	plan := func(pr contracts.Principal, cls intent.Result) ke {
		p := Route(set, cls, contracts.NormalizedInput{}, pr, pol, Settings{}, lineage)
		var subj any
		if s, ok := p.Intent.Slots["subject"]; ok && s.Entity != nil {
			subj = s.Entity.Key
		}
		return ke{p.Route, p.Outcome, p.Template, p.Reason, p.Intent.Name, subj, len(p.Intent.Missing)}
	}
	for _, c := range []struct {
		name        string
		cls         intent.Result
		alone, both contracts.Principal
		want        contracts.RouteKind
	}{
		{"khe thực thể ngoài phạm vi", intent.Result{Intent: filled("q", dz)}, who("eng"), who("eng", "xem"), contracts.RouteReject},
		{"bí danh mơ hồ gỡ theo phạm vi", intent.Result{Intent: contracts.Intent{Name: "q", Missing: []string{"subject"}}, Candidates: []contracts.EntityRef{ex, dz}},
			who("eng"), who("eng", "xem"), contracts.RouteSQLQuery},
		{"câu hỏi nghĩa số liệu", intent.Result{NeedMeaning: []string{"q"}, Mentioned: []contracts.EntityRef{dz}}, who("eng"), who("eng", "xem"), contracts.RouteReject},
		{"câu so sánh hai capability", intent.Result{Intent: filled("a", dz), Compare: "b"}, who("y"), who("x", "y"), contracts.RouteReject},
	} {
		alone, both := plan(c.alone, c.cls), plan(c.both, c.cls)
		if alone.route != c.want {
			t.Errorf("%s: tiền đề — vai %v một mình muốn %s, được %+v", c.name, c.alone.Roles, c.want, alone)
		}
		if both != alone {
			t.Errorf("%s: người %v được %+v — muốn đúng kế hoạch của %v một mình %+v (phạm vi do CÙNG vai có capability thoả, Q11)",
				c.name, c.both.Roles, both, c.alone.Roles, alone)
		}
	}

	if p := plan(who("boss", "xem"), intent.Result{Intent: filled("q", dz)}); p.route != contracts.RouteSQLQuery {
		t.Errorf("đối chứng: [boss + xem] hỏi DZ-03 muốn SQL_QUERY, được %+v", p)
	}
	if p := plan(who("boss", "xem"), intent.Result{Intent: contracts.Intent{Name: "q", Missing: []string{"subject"}}, Candidates: []contracts.EntityRef{ex, dz}}); p.route != contracts.RouteClarification {
		t.Errorf("đối chứng: [boss + xem] với bí danh mơ hồ muốn hỏi lại, được %+v", p)
	}
}

func TestRouterUnknownIntentEscalationUnresolvedAndConcurrency(t *testing.T) {
	defs := []intent.Def{
		{Name: "fuel_q", Route: string(contracts.RouteSQLQuery), Template: "tpl_fuel", Capability: "metrics.read", Terms: []string{"fuel"}, MetricByTerm: map[string]string{"fuel": "fuel"}, Keywords: []string{"nhiên liệu"}},
		{Name: "escalate_q", Route: string(contracts.RouteHumanEscalation), Template: "tpl_esc", Capability: "metrics.read", Keywords: []string{"khiếu nại"}},
		{Name: "rag_q", Route: string(contracts.RouteRAG), Template: "tpl_rag", Capability: "metrics.read", Keywords: []string{"quy định"}},
	}
	set, err := intent.Compile(defs, func(string) bool { return true }, func(m string) bool { return m == "fuel" })
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	pol := policy.New(map[string]policy.RoleDef{
		"mgr": {Capabilities: []string{"metrics.read"}, Scope: policy.ScopeAll},
	})
	pol.Compile()
	pr := contracts.Principal{ID: "u-1", TenantID: "t-1", Kind: contracts.PrincipalUser, Roles: []string{"mgr"}}
	st := Settings{UnmatchedRoute: string(contracts.RouteRAG), UnmatchedTemplate: "tpl_rag"}
	lin := func(e contracts.EntityRef) []string { return []string{e.Key} }

	unknownPlan := Route(set, intent.Result{Intent: contracts.Intent{Name: "nonexistent"}}, contracts.NormalizedInput{}, pr, pol, st, lin)
	if unknownPlan.Route != contracts.RouteReject || unknownPlan.Outcome != contracts.OutcomeOutOfScope {
		t.Fatalf("unknown intent must fail closed to RouteReject/OutcomeOutOfScope, got %+v", unknownPlan)
	}

	escPlan := Route(set, intent.Result{Intent: contracts.Intent{Name: "escalate_q"}}, contracts.NormalizedInput{}, pr, pol, st, lin)
	if escPlan.Route != contracts.RouteHumanEscalation || escPlan.Outcome != contracts.OutcomeHumanReviewRequired {
		t.Fatalf("escalation intent must set OutcomeHumanReviewRequired, got %+v", escPlan)
	}

	unmatchedPlan := Route(set, intent.Result{}, contracts.NormalizedInput{}, pr, pol, st, lin)
	if unmatchedPlan.Route != contracts.RouteRAG || len(unmatchedPlan.Steps) == 0 {
		t.Fatalf("unmatched RouteRAG must populate Steps, got %+v", unmatchedPlan)
	}

	failClosedUnmatched := Route(set, intent.Result{}, contracts.NormalizedInput{}, pr, pol, Settings{}, lin)
	if failClosedUnmatched.Route != contracts.RouteReject || failClosedUnmatched.Outcome != contracts.OutcomeOutOfScope {
		t.Fatalf("empty UnmatchedRoute must fail closed to RouteReject/OutcomeOutOfScope, got %+v", failClosedUnmatched)
	}

	ambigPlan := Route(set, intent.Result{Ambiguous: []string{"fuel_q", "rag_q"}}, contracts.NormalizedInput{}, pr, pol, st, lin)
	if ambigPlan.Route != contracts.RouteClarification || ambigPlan.Outcome != contracts.OutcomeClarificationRequired {
		t.Fatalf("ambiguous intents must route to clarification, got %+v", ambigPlan)
	}

	needTermPlan := Route(set, intent.Result{NeedTerm: []string{"fuel_q"}}, contracts.NormalizedInput{}, pr, pol, st, lin)
	if needTermPlan.Route != contracts.RouteClarification {
		t.Fatalf("NeedTerm must route to clarification, got %+v", needTermPlan)
	}

	needMeanPlan := Route(set, intent.Result{
		NeedMeaning: []string{"fuel_q"},
		Mentioned:   []contracts.EntityRef{{Key: "PRJ-A"}},
	}, contracts.NormalizedInput{}, pr, pol, st, lin)
	if needMeanPlan.Route != contracts.RouteClarification {
		t.Fatalf("NeedMeaning in-scope must route to clarification, got %+v", needMeanPlan)
	}

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			p := Route(set, intent.Result{Intent: contracts.Intent{Name: "fuel_q"}}, contracts.NormalizedInput{}, pr, pol, st, lin)
			if p.Route != contracts.RouteSQLQuery {
				t.Errorf("concurrent Route = %q, want SQL_QUERY", p.Route)
			}
		}()
	}
	wg.Wait()
}

func TestRouteFailClosedOnNilLineageAndUnknownAuxiliaryIntents(t *testing.T) {
	set, err := intent.Compile([]intent.Def{
		{Name: "fuel_usage", Route: string(contracts.RouteSQLQuery), Capability: "metrics.read", Keywords: []string{"usage"}},
	}, nil, nil)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	var pol policy.Policy
	pol.SetRole("admin", policy.RoleDef{Capabilities: []string{"metrics.read"}, Scope: "all"})
	pr := contracts.Principal{ID: "u1", TenantID: "acme", Roles: []string{"admin"}}

	cls := intent.Result{
		Intent: contracts.Intent{
			Name: "fuel_usage",
			Slots: map[string]contracts.Slot{
				"entity": {Name: "entity", Entity: &contracts.EntityRef{ID: "e1", Key: "XE-01", Type: "machine"}},
			},
		},
	}
	plan := Route(set, cls, contracts.NormalizedInput{}, pr, pol, Settings{}, nil)
	if plan.Route != contracts.RouteSQLQuery {
		t.Fatalf("expected nil lineage fallback to allow in-scope route, got %+v", plan)
	}

	clsBadCompare := cls
	clsBadCompare.Compare = "nonexistent_compare"
	if p := Route(set, clsBadCompare, contracts.NormalizedInput{}, pr, pol, Settings{}, nil); p.Route != contracts.RouteReject || p.Outcome != contracts.OutcomeOutOfScope {
		t.Fatalf("expected fail-closed reject for unknown Compare intent, got %+v", p)
	}

	clsBadKnowledge := cls
	clsBadKnowledge.Knowledge = "nonexistent_knowledge"
	if p := Route(set, clsBadKnowledge, contracts.NormalizedInput{}, pr, pol, Settings{}, nil); p.Route != contracts.RouteReject || p.Outcome != contracts.OutcomeOutOfScope {
		t.Fatalf("expected fail-closed reject for unknown Knowledge intent, got %+v", p)
	}

	clsBadMeaning := intent.Result{
		NeedMeaning: []string{"nonexistent_meaning"},
		Mentioned:   []contracts.EntityRef{{ID: "e1", Key: "XE-01", Type: "machine"}},
	}
	if p := Route(set, clsBadMeaning, contracts.NormalizedInput{}, pr, pol, Settings{}, nil); p.Route != contracts.RouteReject || p.Outcome != contracts.OutcomePermissionDenied {
		t.Fatalf("expected fail-closed permission denied for unknown NeedMeaning def, got %+v", p)
	}
}
