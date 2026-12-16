package models

import "testing"

func TestScoreVisionProbesDeterministicAndTriState(t *testing.T) {
	empty := ScoreVisionProbes(map[string]string{
		ProbeCTAClarity: "n/a",
		ProbeScanPath:   "na",
	})
	if empty.Band != "unmeasured" || empty.Evaluated != 0 || empty.SkippedNA != 2 {
		t.Fatalf("expected unmeasured tri-state, got %+v", empty)
	}

	good := ScoreVisionProbes(map[string]string{
		ProbeCTAClarity:          "A",
		ProbePrimaryHierarchy:    "A",
		ProbeFormErrorActionable: "B",
		ProbeDarkConfirmshaming:  "n/a",
		ProbeDarkRejectParity:    "A",
	})
	if good.Score != 87 || good.Band != "good" || good.Evaluated != 4 || good.SkippedNA != 1 {
		t.Fatalf("unexpected good probe score: %+v", good)
	}

	poor := ScoreVisionProbes(map[string]string{
		ProbeDarkConfirmshaming: "C",
		ProbeDarkRejectParity:   "C",
		ProbeCTAClarity:         "B",
		"UNKNOWN_PROBE":         "A",
	})
	if poor.Score != 16 || poor.Band != "poor" || poor.Invalid != 1 {
		t.Fatalf("unexpected poor probe score: %+v", poor)
	}
}

func TestValidateVisionFindingsEvidenceFloorAndDedup(t *testing.T) {
	in := []VisionFinding{
		{Dimension: "color-contrast", Severity: "minor", Region: "hero_cta", Evidence: "white text on light gray"},
		{Dimension: "color_contrast", Severity: "critical", Region: "Hero_CTA", Evidence: "ratio 1.8:1 unreadable"},
		{Dimension: "typography", Severity: "high", Region: "", Evidence: "small font"},
		{Dimension: "layout", Severity: "medium", Region: "footer", Evidence: ""},
		{Dimension: "responsive_design", Severity: "major", Region: "mobile_nav", Evidence: "overflows 42px"},
	}
	kept, dropped, deduped := ValidateVisionFindings(in)
	if dropped != 2 {
		t.Fatalf("expected 2 findings dropped for missing region/evidence, got %d", dropped)
	}
	if deduped != 1 {
		t.Fatalf("expected 1 deduplicated finding, got %d", deduped)
	}
	if len(kept) != 2 {
		t.Fatalf("expected 2 kept findings, got %d: %+v", len(kept), kept)
	}
	if kept[0].Dimension != "color_contrast" || kept[0].Severity != "critical" {
		t.Fatalf("expected highest severity critical kept on dedup, got %+v", kept[0])
	}
	if kept[1].Dimension != "responsive" || kept[1].Severity != "high" {
		t.Fatalf("expected normalized responsive/high, got %+v", kept[1])
	}
	score, band := CalibratedVisionScore(ProbeScoreResult{Score: 100, Evaluated: 4, Band: "good"}, kept)
	if score != 68 || band != "fair" {
		t.Fatalf("expected calibrated score 68/fair (100 - 20 - 12), got %d/%s", score, band)
	}
}
