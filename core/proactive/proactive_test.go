package proactive

import "testing"

func TestAlwaysAtMostOneQuestion(t *testing.T) {
	d := Decide(Input{Tier: TierCommitment, Certainty: CertHigh, Ambiguities: []Ambiguity{
		{Type: AmbVagueValue, Key: "a"}, {Type: AmbMissingRequired, Key: "time", Detail: "Mấy giờ?", Options: []string{"09:00", "15:00"}},
		{Type: AmbUnclearReference, Key: "r"},
	}})
	if d.Mode != AskFirst || d.Question == nil || d.Question.Key != "time" || len(d.Question.QuickOptions) != 2 {
		t.Fatalf("phải hỏi MissingRequired trước, 1 câu: %+v", d)
	}
}

func TestConflictWinsEverywhere(t *testing.T) {
	for _, tier := range []Tier{TierRead, TierDraft, TierCommitment} {
		d := Decide(Input{Tier: tier, Certainty: CertHigh, Ambiguities: []Ambiguity{
			{Type: AmbVagueValue}, {Type: AmbConflict, Key: "budget", Detail: "10tr hay 12tr?"}}})
		if d.Mode != AskFirst || d.Question.Type != AmbConflict {
			t.Fatalf("tier %d: conflict phải hỏi trước: %+v", tier, d)
		}
	}
}

func TestSafeActionsRunFirst(t *testing.T) {
	d := Decide(Input{Tier: TierRead, Certainty: CertMedium, Ambiguities: []Ambiguity{{Type: AmbVagueValue, Detail: "giả định: rẻ ≤ 10tr"}}})
	if d.Mode != AutoRunWithAssumptions || len(d.Assumptions) != 1 || d.Question != nil {
		t.Fatalf("%+v", d)
	}
	if Decide(Input{Tier: TierDraft, Certainty: CertHigh}).Mode != AutoRun {
		t.Fatal("không mơ hồ → AutoRun")
	}
	if Decide(Input{Tier: TierRead, Certainty: CertLow, Ambiguities: []Ambiguity{{Type: AmbMissingRequired}}}).Mode != AskFirst {
		t.Fatal("thiếu bắt buộc + certainty thấp → hỏi")
	}
}

func TestCommitmentNeverAutoRuns(t *testing.T) {
	if Decide(Input{Tier: TierCommitment, Certainty: CertHigh}).Mode != RequireConfirm {
		t.Fatal("commitment phải RequireConfirm")
	}
	if Decide(Input{Tier: TierFinancialLegal, Certainty: CertHigh}).Mode != RequireFourEyes {
		t.Fatal("financial phải 4-eyes")
	}
}

func TestUnknownActionFailClosed(t *testing.T) {
	if ActionTier("send_money", map[string]Tier{"search": TierRead}) != TierFinancialLegal {
		t.Fatal("hành động lạ phải tầng cao nhất")
	}
}
