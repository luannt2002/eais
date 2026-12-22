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
}
