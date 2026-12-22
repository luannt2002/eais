package runtime

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

type g2SQLRecorder struct {
	mu  sync.Mutex
	sql []string
}

func (r *g2SQLRecorder) QueryReadOnly(_ context.Context, sql string) ([]string, []map[string]any, error) {
	r.mu.Lock()
	r.sql = append(r.sql, sql)
	r.mu.Unlock()
	return []string{"total"}, []map[string]any{{"total": 7}}, nil
}

func (r *g2SQLRecorder) all() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.sql...)
}

func g2BranchReportReader() *fakeSQLPackReader {
	return &fakeSQLPackReader{
		pack: nl2sql.SQLPack{
			Tenant:        "tenant-1",
			AllowedTables: []string{"orders", "expenses"},
			TablesSemantic: []nl2sql.TableSchema{
				{Name: "orders", Columns: []nl2sql.ColumnSchema{{Name: "amount", DataType: "numeric"}}},
				{Name: "expenses", Columns: []nl2sql.ColumnSchema{{Name: "amount", DataType: "numeric"}}},
			},
		},
		templates: []nl2sql.SQLReportTemplate{
			{
				ID:            "branch_revenue_report",
				Name:          "Doanh thu chi nhánh",
				Aliases:       []string{"DT HN"},
				Keywords:      []string{"doanh thu"},
				AllowedTables: []string{"orders"},
				SQLTemplate:   "SELECT SUM(amount) AS total FROM orders",
			},
			{
				ID:            "branch_expense_report",
				Name:          "Chi phí chi nhánh",
				Aliases:       []string{"CP HN"},
				Keywords:      []string{"chi phí"},
				AllowedTables: []string{"expenses"},
				SQLTemplate:   "SELECT SUM(amount) AS total FROM expenses",
			},
		},
		sessions: map[string]nl2sql.SQLSessionState{},
	}
}

func TestStudyCase_HNManagerAsksRevenueInThreeVNSpellings_MatchesTemplateWithZeroLLMCalls(t *testing.T) {
	pr := contracts.Principal{ID: "hn-mgr", TenantID: "tenant-1", WorkspaceID: "ws-1"}
	questions := []string{
		"doanh thu chi nhánh tháng này",
		"doanh thu chi nhanh thang nay",
		"DT HN T12",
	}
	for _, q := range questions {
		t.Run(q, func(t *testing.T) {
			runner := &g2SQLRecorder{}
			gw := &countingSQLGateway{}
			exec := &ProjectDBExecutor{st: g2BranchReportReader(), model: gw, runner: runner}

			if !exec.ShouldPreferStructuredQuery(context.Background(), pr, q) {
				t.Fatalf("%q: template matcher must claim the question", q)
			}
			handled, ans, err := exec.TryStructuredQuery(context.Background(), pr, "", q)
			if err != nil || !handled || !strings.Contains(ans, "7") {
				t.Fatalf("%q: handled=%v ans=%q err=%v", q, handled, ans, err)
			}
			if gw.calls.Load() != 0 {
				t.Fatalf("%q: template hit must make 0 LLM calls, got %d", q, gw.calls.Load())
			}
			got := runner.all()
			if len(got) != 1 || !strings.Contains(got[0], "orders") || strings.Contains(got[0], "expenses") {
				t.Fatalf("%q: revenue question must run only the revenue SQL, got %v", q, got)
			}
		})
	}
}

func TestStudyCase_RevenueVsExpenseBranchReport_NeverCrossMatches_Executor(t *testing.T) {
	pr := contracts.Principal{ID: "u", TenantID: "tenant-1", WorkspaceID: "ws-1"}
	exec := &ProjectDBExecutor{st: g2BranchReportReader(), model: &countingSQLGateway{}}
	cases := map[string]bool{
		"doanh thu chi nhánh": true,
		"chi phí chi nhánh":   true,
		"báo cáo chi nhánh":   false,
		"chi nhánh":           false,
	}
	for q, want := range cases {
		if got := exec.ShouldPreferStructuredQuery(context.Background(), pr, q); got != want {
			t.Errorf("%q: ShouldPreferStructuredQuery=%v want %v", q, got, want)
		}
	}
	runner := &g2SQLRecorder{}
	exec.runner = runner
	_, _, _ = exec.TryStructuredQuery(context.Background(), pr, "", "chi phí chi nhánh")
	for _, s := range runner.all() {
		if strings.Contains(s, "orders") {
			t.Fatalf("expense question executed revenue SQL: %s", s)
		}
	}
}

func TestStudyCase_HNManagerCannotReadHCMCachedTemplateResult(t *testing.T) {
	reader := &fakeSQLPackReader{
		pack: nl2sql.SQLPack{
			Tenant:        "tenant-1",
			AllowedTables: []string{"orders"},
			RowScopeRules: []nl2sql.RowScopeRule{{Claim: "branch_id", Column: "orders.branch_id"}},
			TablesSemantic: []nl2sql.TableSchema{
				{Name: "orders", Columns: []nl2sql.ColumnSchema{{Name: "amount", DataType: "numeric"}, {Name: "branch_id", DataType: "text"}}},
			},
		},
		templates: []nl2sql.SQLReportTemplate{{
			ID:                 "branch_revenue",
			Name:               "doanh thu chi nhanh",
			HumanLogicTemplate: "Doanh thu chi nhánh {{branch_id}}",
			AllowedTables:      []string{"orders"},
			Parameters:         []sqlguard.SQLTemplateParam{{Name: "branch_id", Type: "string", Required: true}},
			SQLTemplate:        "SELECT SUM(amount) AS total FROM orders WHERE branch_id = '{{branch_id}}'",
		}},
		sessions: map[string]nl2sql.SQLSessionState{},
	}
	runner := &scopedStubRunner{bySQL: func(sql string) []map[string]any {
		if strings.Contains(sql, "'HCM'") {
			return []map[string]any{{"total": 900000}}
		}
		if strings.Contains(sql, "'HN'") {
			return []map[string]any{{"total": 100}}
		}
		return []map[string]any{{"total": 555}}
	}}
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	exec := &ProjectDBExecutor{
		st:          reader,
		model:       &countingSQLGateway{},
		runner:      runner,
		resultCache: nl2sql.NewTemplateResultCache(time.Minute),
		now:         func() time.Time { return now },
	}
	prHN := contracts.Principal{ID: "hn", TenantID: "tenant-1", WorkspaceID: "ws-1", Attributes: map[string]string{"branch_id": "HN"}}
	prHCM := contracts.Principal{ID: "hcm", TenantID: "tenant-1", WorkspaceID: "ws-1", Attributes: map[string]string{"branch_id": "HCM"}}
	prNone := contracts.Principal{ID: "none", TenantID: "tenant-1", WorkspaceID: "ws-1"}
	q := "doanh thu chi nhanh"

	_, hcmAns, err := exec.TryStructuredQuery(context.Background(), prHCM, "", q)
	if err != nil || !strings.Contains(hcmAns, "900000") {
		t.Fatalf("hcm baseline: ans=%q err=%v", hcmAns, err)
	}
	handled, hnAns, err := exec.TryStructuredQuery(context.Background(), prHN, "", q)
	if err != nil || !handled {
		t.Fatalf("hn: handled=%v err=%v", handled, err)
	}
	if strings.Contains(hnAns, "900000") || strings.Contains(hnAns, "HCM") || !strings.Contains(hnAns, "100") {
		t.Fatalf("HN manager received HCM cached data: %q", hnAns)
	}
	if runner.calls() != 2 {
		t.Fatalf("each scope must hit the DB once, got %d", runner.calls())
	}
	_, hnAgain, _ := exec.TryStructuredQuery(context.Background(), prHN, "", q)
	if hnAgain != hnAns || runner.calls() != 2 {
		t.Fatalf("same scope must be served from cache: ans=%q calls=%d", hnAgain, runner.calls())
	}
	_, noneAns, _ := exec.TryStructuredQuery(context.Background(), prNone, "", q)
	if strings.Contains(noneAns, "900000") || strings.Contains(noneAns, "100") || strings.Contains(noneAns, "HN") {
		t.Fatalf("principal without branch scope received a cached scoped answer: %q", noneAns)
	}
}
