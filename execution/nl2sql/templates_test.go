package nl2sql

import "testing"

func TestMatchTemplateForQuestionWeightedAndAmbiguity(t *testing.T) {
	templates := []SQLReportTemplate{
		{
			ID:       "rev_by_branch",
			Name:     "Báo cáo doanh thu theo chi nhánh",
			Aliases:  []string{"doanh số chi nhánh", "tổng thu từng cơ sở"},
			Keywords: []string{"doanh thu", "chi nhánh"},
		},
		{
			ID:       "cost_by_branch",
			Name:     "Báo cáo chi phí theo chi nhánh",
			Aliases:  []string{"tổng chi từng cơ sở"},
			Keywords: []string{"chi phí", "chi nhánh"},
		},
	}

	t.Run("matches via Vietnamese synonym alias", func(t *testing.T) {
		got, ok := MatchTemplateForQuestion(templates, "Cho tôi xem doanh số chi nhánh tháng này")
		if !ok || got.ID != "rev_by_branch" {
			t.Fatalf("got (%q, %v), want (rev_by_branch, true)", got.ID, ok)
		}
	})

	t.Run("rejects ambiguous query matching both templates equally", func(t *testing.T) {
		if got, ok := MatchTemplateForQuestion(templates, "Cho tôi xem báo cáo theo chi nhánh"); ok {
			t.Fatalf("expected ambiguous query to return false, got %q", got.ID)
		}
	})

	t.Run("rejects stopwords-only question", func(t *testing.T) {
		if got, ok := MatchTemplateForQuestion(templates, "cho tôi xem các và của trong"); ok {
			t.Fatalf("expected stopwords-only question to return false, got %q", got.ID)
		}
	})

	t.Run("matches accent-free Vietnamese query", func(t *testing.T) {
		got, ok := MatchTemplateForQuestion(templates, "cho toi xem doanh thu chi nhanh thang nay")
		if !ok || got.ID != "rev_by_branch" {
			t.Fatalf("got (%q, %v), want (rev_by_branch, true)", got.ID, ok)
		}
	})

	t.Run("matches mixed-accent Vietnamese query", func(t *testing.T) {
		got, ok := MatchTemplateForQuestion(templates, "tổng chi từng co so quy 1")
		if !ok || got.ID != "cost_by_branch" {
			t.Fatalf("got (%q, %v), want (cost_by_branch, true)", got.ID, ok)
		}
	})

	t.Run("still rejects ambiguous accent-free query matching both templates", func(t *testing.T) {
		if got, ok := MatchTemplateForQuestion(templates, "cho toi xem bao cao theo chi nhanh"); ok {
			t.Fatalf("expected ambiguous accent-free query to return false, got %q", got.ID)
		}
	})
}

func TestStudyCase_RevenueVsExpenseBranchReport_NeverCrossMatches(t *testing.T) {
	templates := []SQLReportTemplate{
		{ID: "branch_revenue_report", Name: "Báo cáo doanh thu chi nhánh"},
		{ID: "branch_expense_report", Name: "Báo cáo chi phí chi nhánh"},
	}
	cases := []struct {
		question string
		wantID   string
	}{
		{"Báo cáo doanh thu chi nhánh", "branch_revenue_report"},
		{"bao cao doanh thu chi nhanh", "branch_revenue_report"},
		{"BÁO CÁO DOANH THU CHI NHÁNH tháng này", "branch_revenue_report"},
		{"Báo cáo chi phí chi nhánh", "branch_expense_report"},
		{"bao cao chi phi chi nhanh", "branch_expense_report"},
		{"BÁO CÁO CHI PHÍ CHI NHÁNH quý 1", "branch_expense_report"},
		{"Báo cáo chi nhánh", ""},
		{"bao cao chi nhanh", ""},
		{"Báo cáo chi nhánh doanh thu chi phí", ""},
		{"cho tôi xem báo cáo chi nhánh", ""},
	}
	for _, tc := range cases {
		got, ok := MatchTemplateForQuestion(templates, tc.question)
		if tc.wantID == "" {
			if ok {
				t.Errorf("%q: ambiguous question must fall back, got wrong match %q", tc.question, got.ID)
			}
			continue
		}
		if !ok || got.ID != tc.wantID {
			t.Errorf("%q: got (%q, %v), want (%q, true)", tc.question, got.ID, ok, tc.wantID)
		}
	}
}
