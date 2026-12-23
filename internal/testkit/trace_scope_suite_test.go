package testkit_test

import (
	"context"
	"encoding/json"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/simulations/fixtures"
	"go.yaml.in/yaml/v3"
)

func TestTraceNoLeakEntityOutOfScope(t *testing.T) {
	a, _ := newAskTriThuc(t)
	dir, err := fixtures.LoadDirectory("seed/entities.json")
	if err != nil {
		t.Fatalf("nạp danh mục: %v", err)
	}
	all, err := dir.Entities(context.Background())
	if err != nil {
		t.Fatalf("đọc danh mục: %v", err)
	}
	questions := publishedQuestions(t)
	questions = append(questions,
		"RL-02 và máy 03 hôm nay được cấp bao nhiêu dầu?",
		"Máy 03 hôm nay được cấp bao nhiêu dầu?",
		"Máy 03 của dự án B hôm nay được cấp bao nhiêu dầu?",
		"Máy 03 của dự án A hôm nay được cấp bao nhiêu dầu?",
		"Máy 07 hôm nay được cấp bao nhiêu dầu?",
		"Máy 03 và máy 07 hôm nay được cấp bao nhiêu dầu?",
		"Lu 02 và máy 03 hôm qua được cấp bao nhiêu dầu?",
		"Dự án B hôm nay được cấp bao nhiêu dầu?",
		"Máy 03 được cấp bao nhiêu?",
		"Máy 03 hôm nay được cấp 3850 L đúng không?",
		"Máy ủi 03 hôm nay được cấp bao nhiêu dầu?",
		"DZ-03 hôm nay được cấp bao nhiêu dầu?",
		"máy 03 hôm nay chênh lệch bao nhiêu?",
		"So sánh dầu được cấp của máy 03 hôm nay và hôm qua",
	)
	restricted := []contracts.Principal{
		user("site_engineer", "PRJ-A"), user("site_engineer", "PRJ-B"), user("site_engineer", "PRJ-A,PRJ-B"),
		user("project_manager", "PRJ-C"), user("driver", "PRJ-A"),
	}
	turns, leaks := 0, 0
	for _, pr := range restricted {
		hidden := outOfScope(t, a, pr, all)
		if len(hidden) == 0 {
			t.Fatalf("%s %s: không có thực thể nào ngoài phạm vi — ca thử vô nghĩa", pr.Roles[0], pr.Attributes["entity_scope"])
		}
		for _, q := range questions {
			turns++
			for _, hit := range leaked(t, a, pr, q, hidden) {
				if leaks++; leaks <= 8 {
					t.Errorf("%s phạm vi %s, câu %q: vết lộ %s", pr.Roles[0], pr.Attributes["entity_scope"], q, hit)
				}
			}
		}
	}
	if leaks > 0 {
		t.Fatalf("%d chỗ lộ thực thể ngoài phạm vi trên %d lượt", leaks, turns)
	}

	director, eng := user("director", ""), user("site_engineer", "PRJ-A")
	seen := 0
	for _, q := range questions {
		seen += len(leaked(t, a, director, q, outOfScope(t, a, eng, all)))
	}
	if seen == 0 {
		t.Fatalf("đối chứng dương: bản ghi của người toàn quyền không trúng khoá nào của danh sách ngoài phạm vi — bộ quét không chứng minh được gì")
	}
}

type hiddenEntity struct {
	key, name     string
	keyRe, nameRe *regexp.Regexp
}

func standalone(alts ...string) *regexp.Regexp {
	var q []string
	for _, s := range alts {
		if s != "" {
			q = append(q, regexp.QuoteMeta(s))
		}
	}
	return regexp.MustCompile(`(?:^|[^\p{L}\p{N}_-])(?:` + strings.Join(q, "|") + `)(?:$|[^\p{L}\p{N}_-])`)
}

func outOfScope(t *testing.T, a *pipeline.Ask, pr contracts.Principal, all []entityresolution.Entity) []hiddenEntity {
	t.Helper()
	var out []hiddenEntity
	for _, e := range all {
		lin, err := entityresolution.Lineage(context.Background(), a.Deps.Directory, e.ID)
		if err != nil {
			t.Fatalf("tổ tiên của %s: %v", e.ID, err)
		}
		if a.RT.Policy.InScope(pr, lin) {
			continue
		}
		h := hiddenEntity{key: e.Key, name: e.Name, keyRe: standalone(e.Key, e.ID)}
		if e.Name != "" {
			h.nameRe = standalone(e.Name)
		}
		out = append(out, h)
	}
	return out
}

func leaked(t *testing.T, a *pipeline.Ask, pr contracts.Principal, q string, hidden []hiddenEntity) []string {
	t.Helper()
	out, err := a.Handle(context.Background(), pr, contracts.AskRequest{ConversationID: "c1", MessageID: "m1", Text: q})
	if err != nil {
		t.Fatalf("%q: lỗi %v", q, err)
	}
	rec := traces.NewRecord(traces.Turn{Decision: out.Decision, Spans: out.Spans, TotalMs: out.TotalMs, UnaccountedMs: out.UnaccountedMs,
		Plan: out.Plan, Response: out.Response})
	b, err := json.Marshal(rec)
	if err != nil {
		t.Fatalf("mã hoá bản ghi: %v", err)
	}
	text := string(b)
	typed := " " + entityresolution.Key(q) + " "
	var hits []string
	for _, h := range hidden {

		if !strings.Contains(typed, " "+entityresolution.Key(h.key)+" ") {
			if m := h.keyRe.FindString(text); m != "" {
				hits = append(hits, h.key+" (đoạn "+strings.TrimSpace(m)+")")
			}
		}

		if h.nameRe != nil && !strings.Contains(typed, " "+entityresolution.Key(h.name)+" ") {
			if m := h.nameRe.FindString(text); m != "" {
				hits = append(hits, h.key+" qua tên (đoạn "+strings.TrimSpace(m)+")")
			}
		}
	}
	return hits
}

func publishedQuestions(t *testing.T) []string {
	t.Helper()
	var qs []string
	for _, f := range []string{"win/cases-independent.json", "win/h1.json", "win/h3.json",
		"win/h4.json"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatalf("đọc %s: %v", f, err)
		}
		var doc struct {
			Cases []struct {
				Question string `yaml:"question"`
			} `yaml:"cases"`
		}
		if err := yaml.Unmarshal(b, &doc); err != nil {
			t.Fatalf("đọc %s: %v", f, err)
		}
		for _, c := range doc.Cases {
			qs = append(qs, c.Question)
		}
	}
	if len(qs) < 400 {
		t.Fatalf("chỉ đọc được %d câu hỏi", len(qs))
	}
	return qs
}

func TestTraceKeepsKeyUserFromGoEmbedMaskName(t *testing.T) {
	a := newAsk(t)
	record := func(pr contracts.Principal) string {
		out := ask(t, a, pr, "DZ-03 hôm nay được cấp bao nhiêu dầu?")
		b, err := json.Marshal(traces.NewRecord(traces.Turn{Decision: out.Decision, Spans: out.Spans, Plan: out.Plan, Response: out.Response}))
		if err != nil {
			t.Fatalf("mã hoá bản ghi: %v", err)
		}
		return string(b)
	}
	eng := record(user("site_engineer", "PRJ-A"))
	if !strings.Contains(eng, "DZ-03") || !strings.Contains(eng, "subject=DZ-03") {
		t.Errorf("người hỏi gõ DZ-03 thì vết phải nêu DZ-03 (khe subject, lý do từ chối)")
	}
	if strings.Contains(eng, "Máy ủi") || strings.Contains(eng, traces.OutOfScope) {
		t.Errorf("không được kể tên DZ-03 cho người ngoài phạm vi, và không có gì cần che ở câu này")
	}
	if dir := record(user("director", "")); !strings.Contains(dir, "Máy ủi DZ-03") {
		t.Errorf("đối chứng: người toàn quyền phải thấy tên Máy ủi DZ-03 trong vết")
	}
}

func recordOfTurn(out pipeline.Outcome) traces.Record {
	return traces.NewRecord(traces.Turn{Decision: out.Decision, Spans: out.Spans, TotalMs: out.TotalMs, UnaccountedMs: out.UnaccountedMs, Plan: out.Plan, Response: out.Response})
}

func stepOfRecord(t *testing.T, rec traces.Record, stage string) traces.Step {
	t.Helper()
	for _, s := range rec.Steps {
		if s.Stage == stage {
			return s
		}
	}
	t.Fatalf("bản ghi không có bước %s", stage)
	return traces.Step{}
}

func TestTraceQuetScopeThayLineS8AndS10(t *testing.T) {
	a, _ := newAskTriThuc(t)
	eng := user("site_engineer", "PRJ-A")
	for _, c := range []struct{ name, q, s8 string }{
		{"số liệu", "EX-03 hôm nay được cấp bao nhiêu lít dầu?", "bản nháp dựng bằng mẫu câu metric_total (không gọi model): "},
		{"tri thức", "Quy trình xử lý chênh lệch nhiên liệu là gì?", "bản nháp do model extractive diễn đạt: "},
		{"hỏi lại", "RL-02 và máy 03 hôm nay được cấp bao nhiêu dầu?", "bản nháp dựng bằng mẫu câu clarify_missing (không gọi model): "},
	} {
		rec := recordOfTurn(ask(t, a, eng, c.q))
		b, err := json.Marshal(rec)
		if err != nil {
			t.Fatal(err)
		}

		if s8, s10 := stepOfRecord(t, rec, "S8"), stepOfRecord(t, rec, "S10"); !strings.Contains(s8.Reason, c.s8) || !strings.Contains(s10.Reason, "câu giao: ") ||
			!strings.Contains(string(b), c.s8) || !strings.Contains(string(b), "câu giao: ") {
			t.Errorf("%s: bản ghi bị quét phải mang dòng S8 %q và dòng S10 \"câu giao: \":\n  S8: %s\n  S10: %s", c.name, c.s8, s8.Reason, s10.Reason)
		}
	}
}

func TestTraceS8MaskKeyOutOfScope(t *testing.T) {
	a := newAsk(t)
	a.Deps.Knowledge = documents.NewCorpusIndex("abc-infra", []documents.Document{{ID: "SOP-FUEL-03", Tenant: "abc-infra", Title: "Quy trình xử lý chênh lệch nhiên liệu của máy 03",
		ACL: []string{"director", "site_engineer"}, Body: "Máy ủi DZ-03 lập biên bản đối soát nhiên liệu trong vòng 24 giờ."}})
	a.Deps.Model = &models.Extractive{}
	const q = "Quy trình xử lý chênh lệch nhiên liệu của máy 03 là gì?"
	eng, dir := ask(t, a, user("site_engineer", "PRJ-A"), q), ask(t, a, user("director", ""), q)
	if eng.Plan.Route != contracts.RouteRAG || dir.Plan.Route != contracts.RouteRAG {
		t.Fatalf("tiền đề: route phải là RAG, được %s và %s", eng.Plan.Route, dir.Plan.Route)
	}
	engS8, dirS8 := stepOfRecord(t, recordOfTurn(eng), "S8"), stepOfRecord(t, recordOfTurn(dir), "S8")
	if !strings.Contains(dirS8.Reason, "Máy ủi DZ-03 lập biên bản") {
		t.Fatalf("đối chứng: người toàn quyền phải thấy chữ tài liệu ở đoạn đầu: %s", dirS8.Reason)
	}

	if strings.Contains(engS8.Reason, "DZ-03") || strings.Contains(engS8.Reason, "Máy ủi") || !strings.Contains(engS8.Reason, "đầu “"+traces.OutOfScope+" lập biên bản") {
		t.Errorf("S8 của kỹ sư PRJ-A phải che tên và khoá của DZ-03 (dự án khác; người hỏi không gõ khoá): %s", engS8.Reason)
	}
}

func TestTraceS8KeyVatViaForTrimBlocked(t *testing.T) {
	const (
		name = "Máy ủi DZ-03"
		q    = "Quy trình xử lý chênh lệch nhiên liệu của máy 03 là gì?"
		tail = " lập biên bản đối soát nhiên liệu trong vòng hai ngày."
	)
	nameRunes := len([]rune(name))

	fragments := []string{"Má", "ủi", "DZ", "Z-0", "-03"}
	straddled := 0
	for pad := 56; pad <= 84; pad++ {
		a := newAsk(t)
		a.Deps.Knowledge = documents.NewCorpusIndex("abc-infra", []documents.Document{{ID: "SOP-FUEL-03", Tenant: "abc-infra", Title: "Quy trình xử lý chênh lệch nhiên liệu của máy 03",
			ACL: []string{"director", "site_engineer"}, Body: strings.Repeat("x", pad) + " " + name + tail}})
		a.Deps.Model = &models.Extractive{}
		eng, dir := ask(t, a, user("site_engineer", "PRJ-A"), q), ask(t, a, user("director", ""), q)
		if eng.Plan.Route != contracts.RouteRAG || dir.Plan.Route != contracts.RouteRAG || eng.Response.Outcome != contracts.OutcomeResolved {
			t.Fatalf("pad %d, tiền đề: route RAG và S9 phải nhận bản nháp (%s / %s, outcome %s)", pad, eng.Plan.Route, dir.Plan.Route, eng.Response.Outcome)
		}
		engS8, dirS8 := stepOfRecord(t, recordOfTurn(eng), "S8").Reason, stepOfRecord(t, recordOfTurn(dir), "S8").Reason
		for _, f := range fragments {
			if strings.Contains(engS8, f) {
				t.Errorf("pad %d: mảnh %q của tên / khoá ngoài phạm vi lọt vào đoạn đầu S8 của kỹ sư PRJ-A:\n  %s", pad, f, engS8)
			}
		}
		if !strings.Contains(engS8, "đầu “") || !strings.HasSuffix(engS8, "”") {
			t.Errorf("pad %d: S8 của kỹ sư phải còn đoạn đầu trong cặp “…”: %s", pad, engS8)
		}

		if pad+1+nameRunes <= 80 && !strings.Contains(dirS8, strings.Repeat("x", pad)+" "+name) {
			t.Errorf("pad %d: người toàn quyền phải thấy tên trong đoạn đầu: %s", pad, dirS8)
		}
		if pad+1 < 80 && pad+1+nameRunes > 80 {
			straddled++
			if !strings.Contains(dirS8, "…”") {
				t.Errorf("pad %d: đoạn đầu của người toàn quyền phải bị cắt ở 80 ký tự: %s", pad, dirS8)
			}
		}
	}
	if straddled < 8 {
		t.Fatalf("tiền đề: bộ quét chỉ có %d chỗ cắt rơi vào giữa tên, muốn ≥ 8", straddled)
	}
}
