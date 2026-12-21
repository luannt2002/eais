package guardrails

import "testing"

func TestDecideModerationThresholdsAndOverrides(t *testing.T) {
	pol := DefaultModerationPolicy()
	if r := DecideModeration(pol, true, map[string]float64{"harassment": 0.45}); r.Action != ModerationSoftFlag {
		t.Fatalf("expected soft_flag below threshold, got %+v", r)
	}
	if r := DecideModeration(pol, true, map[string]float64{"harassment": 0.95}); r.Action != ModerationBlock {
		t.Fatalf("expected block above threshold, got %+v", r)
	}
	if r := DecideModeration(pol, false, map[string]float64{"sexual/minors": 0.06}); r.Action != ModerationBlock || r.TopCategory != "sexual/minors" {
		t.Fatalf("expected always-block override even when unflagged, got %+v", r)
	}
	if r := DecideModeration(pol, true, map[string]float64{"harassment": 0.45, "sexual/minors": 0.0001}); r.Action != ModerationSoftFlag {
		t.Fatalf("near-zero noise must not false-block, got %+v", r)
	}
	if r := DecideModeration(pol, true, nil); r.Action != ModerationBlock {
		t.Fatalf("expected fail-closed block when flagged without scores, got %+v", r)
	}
	pol.CategoryThresholds = map[string]float64{"self-harm": 0.20}
	if r := DecideModeration(pol, true, map[string]float64{"harassment": 0.40, "self-harm": 0.35}); r.Action != ModerationBlock || r.TopCategory != "self-harm" {
		t.Fatalf("expected custom category threshold block, got %+v", r)
	}
}
