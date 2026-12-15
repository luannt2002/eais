package overlay

import (
	"strings"
	"testing"
)

func TestDiffBundlesCoversAllFields(t *testing.T) {
	t1, t2 := 0.1, 0.4
	am1, am2 := false, true
	c1, c2 := 0.5, 0.75
	a := ConfigBundle{
		Instructions:              "old",
		Temperature:               &t1,
		MaxTokens:                 512,
		AnswerModel:               &am1,
		DLPProfile:                "vn_standard",
		KnowledgeFallbackMinCover: &c1,
		PackFiles:                 map[string]string{"pack.yaml": "v1"},
		Extra:                     map[string]any{"bot_mode": "hybrid"},
	}
	b := ConfigBundle{
		Instructions:              "new",
		Temperature:               &t2,
		MaxTokens:                 1024,
		AnswerModel:               &am2,
		DLPProfile:                "strict",
		KnowledgeFallbackMinCover: &c2,
		PackFiles:                 map[string]string{"pack.yaml": "v2"},
		Extra:                     map[string]any{"bot_mode": "docs_only"},
	}
	diffs := DiffBundles(a, b)
	wantFields := map[string]bool{
		"instructions":                 false,
		"temperature":                  false,
		"max_tokens":                   false,
		"answer_model":                 false,
		"dlp_profile":                  false,
		"knowledge_fallback_min_cover": false,
		"pack_files.pack.yaml":         false,
		"extra.bot_mode":               false,
	}
	for _, d := range diffs {
		wantFields[d.Field] = true
		if d.Field == "pack_files.pack.yaml" {
			s, ok := d.After.(string)
			if !ok || !strings.HasPrefix(s, "sha256:") {
				t.Fatalf("expected sha256 summary for pack_files diff, got %v", d.After)
			}
		}
	}
	for field, seen := range wantFields {
		if !seen {
			t.Errorf("missing expected diff field %q", field)
		}
	}
	if same := DiffBundles(a, a.Clone()); len(same) != 0 {
		t.Fatalf("expected zero diffs for identical clone, got %v", same)
	}
}
