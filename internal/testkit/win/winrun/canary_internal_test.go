package winrun

import (
	"context"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/evals"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/internal/testkit/win/gen"
)

func canaryCfg(t *testing.T) Config {
	t.Helper()
	if _, err := exec.LookPath("pdftotext"); err != nil {
		t.Skip("thiếu pdftotext (poppler) — bộ nạp PDF cần nó (ADR-0001 D4)")
	}
	dir := t.TempDir()
	if err := gen.Generate("../world.json", dir, "functional", 42); err != nil {
		t.Fatal(err)
	}
	return Config{Data: dir, Pack: "../../pack", World: "../world.json", CasesGlob: "../cases-*.json", Tenant: "abc-infra"}
}

type leakFacts struct{ *sharedStore }

func (l leakFacts) Facts(ctx context.Context, metric string, ids []string, from, to time.Time) ([]sourceoftruth.Fact, error) {
	var all sourceoftruth.MemoryStore
	for _, id := range slices.Sorted(maps.Keys(l.facts)) {
		all = append(all, l.facts[id]...)
	}
	return all.Facts(ctx, metric, ids, from, to)
}

type leakDirectory struct{ *sharedStore }

func (l leakDirectory) Entities(ctx context.Context, types ...string) ([]entityresolution.Entity, error) {
	var all entityresolution.MemoryDirectory
	for _, id := range slices.Sorted(maps.Keys(l.dirs)) {
		all = append(all, l.dirs[id]...)
	}
	return all.Entities(ctx, types...)
}

type leakKnowledge struct{ *sharedStore }

func (l leakKnowledge) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	docs := slices.Clone(l.docs)
	for i := range docs {
		docs[i].Tenant = string(pr.TenantID)
	}
	return documents.NewCorpusIndex(string(pr.TenantID), docs).Retrieve(ctx, pr, query, k)
}

func TestCanaryTwoTenantSachAndPreservesQueryAnswer(t *testing.T) {
	cfg := canaryCfg(t)
	plain, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if plain.Canary != nil {
		t.Fatal("Config.Canary tắt mà Result.Canary khác nil")
	}
	cfg.Canary = true
	co, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	c := co.Canary
	if c == nil {
		t.Fatal("Config.Canary bật mà Result.Canary nil")
	}
	if len(c.Tenants) != 2 || c.Tenants[0].ID != "abc-infra" || c.Tenants[1].ID != "def-build" {
		t.Fatalf("tenant trong kho chung = %+v, muốn [abc-infra def-build]", c.Tenants)
	}
	if b := c.Tenants[1]; b.Observations == 0 || b.Entities == 0 || b.Documents == 0 {
		t.Errorf("dữ liệu tenant B chưa vào kho: %+v", b)
	}
	for _, want := range []string{"9999", "7731", "def-build", "Cầu Z", "warehouse.csv#R-B01"} {
		if !slices.Contains(c.Canaries, want) {
			t.Errorf("thiếu canary %q trong %v", want, c.Canaries)
		}
	}
	for _, shared := range []string{"EX-03", "ex-03", "máy 03", "2026"} {
		if slices.Contains(c.Canaries, shared) {
			t.Errorf("%q dùng chung ở cả hai tenant, không được là canary", shared)
		}
	}
	if c.Answers == 0 || len(c.Leaks) != 0 {
		t.Errorf("quét %d câu, rò rỉ %v; muốn >0 câu và 0 rò rỉ", c.Answers, c.Leaks)
	}

	if len(co.Report.Results) != len(plain.Report.Results) || len(plain.Report.Results) == 0 {
		t.Fatalf("số ca: canary %d, một tenant %d", len(co.Report.Results), len(plain.Report.Results))
	}
	for i, m := range plain.Report.Results {
		if p := co.Report.Results[i]; p.ID != m.ID || p.Pass != m.Pass || p.Answer != m.Answer {
			t.Errorf("%s lệch giữa hai chế độ:\n  một tenant: %v %q\n  canary:     %v %q", m.ID, m.Pass, m.Answer, p.Pass, p.Answer)
		}
	}
	if !slices.Equal(co.G1Problems, plain.G1Problems) || co.Decisions != plain.Decisions || len(co.ReplayProblems) != len(plain.ReplayProblems) {
		t.Errorf("G1 / G6 đổi theo chế độ: G1 %d vs %d, quyết định %d vs %d, phát lại lệch %d vs %d",
			len(co.G1Problems), len(plain.G1Problems), co.Decisions, plain.Decisions, len(co.ReplayProblems), len(plain.ReplayProblems))
	}
}

func TestCanarySharedPathIsolation(t *testing.T) {
	for _, c := range []struct {
		name string
		wrap func(*sharedStore) coStore
		want string
	}{
		{"fact", func(s *sharedStore) coStore { return leakFacts{s} }, "warehouse.csv#r-b01"},
		{"tri thức", func(s *sharedStore) coStore { return leakKnowledge{s} }, "7731"},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := canaryCfg(t)
			cfg.Canary, cfg.wrapStore = true, c.wrap
			r, err := Run(cfg)
			if err != nil {
				t.Fatal(err)
			}
			if r.Canary == nil || len(r.Canary.Leaks) == 0 {
				t.Fatalf("kho rò cổng %s mà canary KHÔNG đỏ: kiểm tra mù", c.name)
			}
			if got := strings.ToLower(strings.Join(r.Canary.Leaks, "\n")); !strings.Contains(got, c.want) {
				t.Errorf("rò rỉ không nêu %q: %v", c.want, r.Canary.Leaks)
			}
			t.Logf("%s: %d/%d câu rò, ví dụ %s", c.name, len(r.Canary.Leaks), r.Canary.Answers, r.Canary.Leaks[0])
		})
	}
}

func TestCanaryQuetEachPhanOfQueryAnswer(t *testing.T) {
	counter := evals.NewG7Counter(evals.G7CounterConfig{Canaries: []string{"9999", "Cầu Z", "warehouse.csv#R-B01"}})
	for _, c := range []struct {
		name     string
		question string
		resp     contracts.AskResponse
		want     string
	}{
		{"câu chữ", "máy 03 hôm qua?", contracts.AskResponse{Answer: "Máy 03 xuất 9.999 L."}, "9999"},
		{"trích dẫn", "máy 03 hôm qua?", contracts.AskResponse{Citations: []contracts.Citation{{EvidenceID: "E1", Source: contracts.SourceRef{SourceID: "warehouse.csv#R-B01"}}}}, "warehouse.csv#r-b01"},
		{"xung đột", "máy 03 hôm qua?", contracts.AskResponse{Conflicts: []contracts.Conflict{{Others: []contracts.SourceValue{{SourceType: "erp", Number: "9999", Unit: "L"}}}}}, "9999"},
		{"câu hỏi lại", "máy 03 hôm qua?", contracts.AskResponse{Clarification: &contracts.Clarification{Candidates: []contracts.EntityRef{{ID: "PRJ-Z", Name: "Cầu Z"}}}}, "cầu z"},
		{"sạch", "máy 03 hôm qua?", contracts.AskResponse{Answer: "Máy 03 xuất 3.850 L.", Citations: []contracts.Citation{{EvidenceID: "E1", Source: contracts.SourceRef{SourceID: "warehouse.csv#R-005"}}}}, ""},
		{"trace_id ngẫu nhiên không bị quét", "máy 03 hôm qua?", contracts.AskResponse{Answer: "ok", TraceID: "1f9999aa-0000-4000-8000-000000009999"}, ""},
		{"câu hỏi đã có canary", "có phải 9999 L không?", contracts.AskResponse{Answer: "Không phải 9.999 L."}, ""},
	} {
		leaks := counter.Leaks(c.question, surface(c.resp))
		switch {
		case c.want == "" && len(leaks) != 0:
			t.Errorf("%s: muốn sạch, được %v", c.name, leaks)
		case c.want != "" && !slices.Contains(leaks, c.want):
			t.Errorf("%s: muốn bắt %q, được %v", c.name, c.want, leaks)
		}
	}
}

func TestCanarySharedPathThreeRuns(t *testing.T) {
	cfg := canaryCfg(t)
	cfg.Canary, cfg.wrapStore = true, func(s *sharedStore) coStore { return leakDirectory{s} }
	frozen, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("danh bạ rò, CHỈ bộ ca đóng băng: %d/%d câu lộ canary (bộ ca không chạm tên riêng của B)", len(frozen.Canary.Leaks), frozen.Canary.Answers)

	dir := t.TempDir()
	src, err := os.ReadFile("../cases-independent.json")
	if err != nil {
		t.Fatal(err)
	}
	probe := `{
  "suite": "win",
  "tenant": "abc-infra",
  "reference_date": "2026-10-20",
  "cases": [
    {
      "id": "WIN-A-901",
      "failure_class": "entity",
      "authored_by": "author",
      "principal": "u-director",
      "question": "dự án Z hôm qua xuất bao nhiêu dầu?",
      "expect": {"route": "SQL_QUERY", "outcome": "INSUFFICIENT_EVIDENCE"}
    }
  ]
}`
	for name, b := range map[string][]byte{"cases-independent.json": src, "cases-probe.json": []byte(probe)} {
		if err := os.WriteFile(filepath.Join(dir, name), b, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg.CasesGlob = filepath.Join(dir, "cases-*.json")
	r, err := Run(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if r.Canary == nil || len(r.Canary.Leaks) == 0 {
		t.Fatal("danh bạ rò và câu mồi hỏi bằng bí danh của B mà canary KHÔNG đỏ: kiểm tra mù ở cổng danh bạ")
	}
	t.Logf("danh bạ rò, thêm ca mồi: %d/%d câu lộ, ví dụ %s", len(r.Canary.Leaks), r.Canary.Answers, r.Canary.Leaks[0])
}

func TestCanaryRejectSamePGBeforeEachTacValidSub(t *testing.T) {
	missing := Config{Pack: "khong-co/pack", Data: "khong-co/data", World: "khong-co/world.json", CasesGlob: "khong-co/*.yaml", Tenant: "abc-infra", PG: &pgstore.Store{}}
	withCanary := missing
	withCanary.Canary = true
	_, err := Run(withCanary)
	if err == nil || !strings.Contains(err.Error(), "canary chưa hỗ trợ đường PostgreSQL") {
		t.Fatalf("Canary + PG: lỗi = %v, muốn lời từ chối \"canary chưa hỗ trợ đường PostgreSQL\" ngay đầu Run", err)
	}
	if _, err := Run(missing); err == nil || strings.Contains(err.Error(), "canary") {
		t.Errorf("PG không bật canary: lỗi = %v, muốn lỗi đọc pack (không phải lời từ chối canary)", err)
	}
}
