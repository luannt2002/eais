package runtime

import (
	"testing"
	"time"
)

func TestApplyTenantRAGOverridesClampsAndApplies(t *testing.T) {
	base, err := LoadEnterpriseRAGConfig(nil)
	if err != nil {
		t.Fatalf("LoadEnterpriseRAGConfig: %v", err)
	}
	overridden := ApplyTenantRAGOverrides(base, map[string]any{
		"rag": map[string]any{
			"crag_enabled":        true,
			"top_k":               10,
			"mmr_lambda":          0.55,
			"crag_confident_high": 0.8,
			"crag_confident_low":  0.3,
			"crag_timeout_ms":     7500,
			"chunk_max_runes":     1600,
		},
	})
	if !overridden.CRAGEnabled || overridden.TopK != 10 || overridden.MMRLambda != 0.55 ||
		overridden.CRAGConfidentHigh != 0.8 || overridden.CRAGConfidentLow != 0.3 ||
		overridden.CRAGTimeout != 7500*time.Millisecond || overridden.ChunkMaxRunes != 1600 {
		t.Fatalf("unexpected overrides: %+v", overridden)
	}

	outOfBounds := ApplyTenantRAGOverrides(base, map[string]any{
		"rag": map[string]any{
			"top_k":              999,
			"mmr_lambda":         5.0,
			"crag_confident_low": 0.99,
			"crag_timeout_ms":    50,
			"chunk_max_runes":    10,
		},
	})
	if outOfBounds.TopK != base.TopK || outOfBounds.MMRLambda != base.MMRLambda ||
		outOfBounds.CRAGConfidentLow != base.CRAGConfidentLow || outOfBounds.CRAGTimeout != base.CRAGTimeout ||
		outOfBounds.ChunkMaxRunes != base.ChunkMaxRunes {
		t.Fatalf("out-of-bounds overrides must be ignored, got %+v", outOfBounds)
	}

	loweredHigh := ApplyTenantRAGOverrides(base, map[string]any{
		"rag": map[string]any{"crag_confident_high": 0.25},
	})
	if loweredHigh.CRAGConfidentLow > loweredHigh.CRAGConfidentHigh || loweredHigh.CRAGConfidentLow != 0.25 {
		t.Fatalf("expected CRAGConfidentLow clamped to CRAGConfidentHigh (0.25), got low=%v high=%v", loweredHigh.CRAGConfidentLow, loweredHigh.CRAGConfidentHigh)
	}
}

func TestHasPGMultiPodStoresRejectsNonPGAndFileJobPath(t *testing.T) {
	hasConfirm, hasJobs := HasPGMultiPodStores(nil, "")
	if hasConfirm || hasJobs {
		t.Fatalf("expected (false, false) for nil store, got (%v, %v)", hasConfirm, hasJobs)
	}
	_, hasJobsWithPath := HasPGMultiPodStores(nil, "/tmp/jobs.json")
	if hasJobsWithPath {
		t.Fatal("expected hasPGJobs=false when EAIS_JOBS_STATE_PATH is set")
	}
}
