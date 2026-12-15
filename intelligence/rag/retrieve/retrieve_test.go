package retrieve

import (
	"context"
	"math"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestBoostEngineValidationAndCompute(t *testing.T) {
	badCases := []BoostRule{
		{Name: "missing-query", Bonus: 0.5},
		{Name: "bad-bonus", QueryRegex: "a", Bonus: 1.5},
		{Name: "bad-head-bonus", QueryRegex: "a", Bonus: 0.5, HeadBonus: -0.1},
		{Name: "bad-head-runes", QueryRegex: "a", Bonus: 0.5, HeadRunes: -5},
		{Name: "bad-query-re", QueryRegex: "[unclosed", Bonus: 0.5},
		{Name: "bad-doc-re", QueryRegex: "a", DocRegex: "[unclosed", Bonus: 0.5},
	}
	for _, r := range badCases {
		if _, err := NewBoostEngine([]BoostRule{r}); err == nil {
			t.Fatalf("NewBoostEngine(%s) expected error", r.Name)
		}
	}

	eng, err := NewBoostEngine([]BoostRule{
		{Name: "sku", QueryRegex: `SKU-\d+`, Bonus: 0.3, HeadBonus: 0.8, HeadRunes: 30},
		{Name: "policy", QueryRegex: `refund`, DocRegex: `return\s+policy`, Bonus: 0.4, HeadBonus: 0.9, HeadRunes: 25},
	})
	if err != nil {
		t.Fatalf("NewBoostEngine err = %v", err)
	}
	if got := (*BoostEngine)(nil).Compute("q", "d"); got != 0 {
		t.Fatalf("nil engine Compute = %v", got)
	}
	if got := eng.Compute("check SKU-42", "SKU-42 details at start"); got != 0.8 {
		t.Fatalf("head match = %v, want 0.8", got)
	}
	if got := eng.Compute("check SKU-42", strings.Repeat("x", 50)+" SKU-42 later"); got != 0.3 {
		t.Fatalf("body match = %v, want 0.3", got)
	}
	if got := eng.Compute("refund rules", "Return Policy overview"); got != 0.9 {
		t.Fatalf("docRe head match = %v, want 0.9", got)
	}
	if got := eng.Compute("refund rules", strings.Repeat("z", 40)+" return policy"); got != 0.4 {
		t.Fatalf("docRe body match = %v, want 0.4", got)
	}
}

func TestCacheEpochAndFence(t *testing.T) {
	if DigestPrompt("   ") != "" {
		t.Fatal("empty prompt must return empty digest")
	}
	d1 := DigestPrompt("system prompt v1")
	if len(d1) != 16 || d1 != DigestPrompt("  system prompt v1  ") {
		t.Fatalf("DigestPrompt unexpected = %q", d1)
	}
	e1 := CacheEpoch{PromptDigest: d1, CorpusVersion: "v1", ModelID: "m1"}
	e2 := CacheEpoch{PromptDigest: d1, CorpusVersion: "v2", ModelID: "m1"}
	if e1.Changed(e1) || !e1.Changed(e2) {
		t.Fatal("CacheEpoch.Changed mismatch")
	}
	if HistoryFenceDirective(e1, e1) != "" {
		t.Fatal("unchanged epoch must produce empty fence")
	}
	if fence := HistoryFenceDirective(e1, e2); !strings.Contains(fence, "<generation_fence") {
		t.Fatalf("unexpected fence = %q", fence)
	}
	if _, ok := CacheEpochFrom(nil); ok {
		t.Fatal("nil ctx must not return epoch")
	}
	ctx := WithCacheEpoch(context.Background(), e2)
	got, ok := CacheEpochFrom(ctx)
	if !ok || got.Signature() != e2.Signature() {
		t.Fatalf("CacheEpochFrom = %+v, ok=%v", got, ok)
	}
}

func TestScoreCalibrators(t *testing.T) {
	raw := []float64{0.2, 0.8, 0.4}
	id := IdentityCalibrator{}.Calibrate(raw)
	if len(id) != 3 || id[1] != 0.8 {
		t.Fatalf("IdentityCalibrator = %v", id)
	}
	rel := (RelativePeakCalibrator{MinRawPeak: 0.5}).Calibrate(raw)
	if math.Abs(rel[1]-1.0) > 1e-9 || math.Abs(rel[2]-0.5) > 1e-9 {
		t.Fatalf("RelativePeakCalibrator = %v", rel)
	}
	below := (RelativePeakCalibrator{MinRawPeak: 1.0}).Calibrate(raw)
	if below[0] != 0 || below[1] != 0 || below[2] != 0 {
		t.Fatalf("RelativePeakCalibrator below MinRawPeak = %v", below)
	}
	sig := (SigmoidLogitCalibrator{Scale: 1.0, Bias: 0.0}).Calibrate([]float64{0, math.NaN(), math.Inf(1), math.Inf(-1), -2.0})
	if math.Abs(sig[0]-0.5) > 1e-9 || sig[1] != 0 || sig[2] != 1.0 || sig[3] != 0.0 || sig[4] <= 0 || sig[4] >= 0.5 {
		t.Fatalf("SigmoidLogitCalibrator = %v", sig)
	}
}

func TestWorkspaceGlossaryIsolationAndExpand(t *testing.T) {
	g := NewWorkspaceGlossary("t1", "ws1", "ep1", map[string]string{
		"SLA":   "Service Level Agreement",
		"kpi":   "Key Performance Indicator",
		"  ":    "ignored",
		"empty": "  ",
	})
	prOK := contracts.Principal{TenantID: "t1", WorkspaceID: "ws1"}
	prOtherTenant := contracts.Principal{TenantID: "t2", WorkspaceID: "ws1"}
	prOtherWS := contracts.Principal{TenantID: "t1", WorkspaceID: "ws2"}

	if out, ok := g.Expand(prOtherTenant, "ep1", "check sla"); ok || out != "check sla" {
		t.Fatalf("cross-tenant must not expand: %q, %v", out, ok)
	}
	if out, ok := g.Expand(prOtherWS, "ep1", "check sla"); ok || out != "check sla" {
		t.Fatalf("cross-workspace must not expand: %q, %v", out, ok)
	}
	if out, ok := g.Expand(prOK, "ep2", "check sla"); ok || out != "check sla" {
		t.Fatalf("mismatched epoch must not expand: %q, %v", out, ok)
	}
	out, ok := g.Expand(prOK, "ep1", "Review SLA and KPI targets")
	if !ok || !strings.Contains(out, "Service Level Agreement") || !strings.Contains(out, "Key Performance Indicator") {
		t.Fatalf("Expand = %q, ok=%v", out, ok)
	}
}
