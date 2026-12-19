package retrieve

import (
	"math"
	"testing"
)

func TestRRFRoundRobinAndConvexFusion(t *testing.T) {
	lexical := []RankedChunk{
		{ID: "sku-exact", Entity: "A", Score: 10.0},
		{ID: "doc-2", Entity: "A", Score: 2.0},
		{ID: "doc-3", Entity: "B", Score: 1.0},
	}
	dense := []RankedChunk{
		{ID: "doc-3", Entity: "B", Score: 0.90},
		{ID: "doc-2", Entity: "A", Score: 0.85},
		{ID: "sku-exact", Entity: "A", Score: 0.10},
	}

	ccLexHeavy := ConvexFusion(lexical, dense, 0.25, 3)
	if len(ccLexHeavy) != 3 || ccLexHeavy[0].ID != "sku-exact" {
		t.Fatalf("expected sku-exact #1 when alpha=0.25 favors dominant lexical score, got %#v", ccLexHeavy)
	}
	ccDenseHeavy := ConvexFusion(lexical, dense, 0.8, 2)
	if len(ccDenseHeavy) != 2 || ccDenseHeavy[0].ID != "doc-3" {
		t.Fatalf("expected doc-3 #1 when alpha=0.8 favors dense score, got %#v", ccDenseHeavy)
	}
	if ConvexFusion(nil, nil, 0.5, 3) != nil || ConvexFusion(lexical, dense, 0.5, 0) != nil {
		t.Fatalf("expected nil on empty input or non-positive topK")
	}

	rr := RRFRoundRobin([][]RankedChunk{lexical, dense}, 0, 2, 1)
	if len(rr) != 2 || rr[0].Entity == rr[1].Entity {
		t.Fatalf("expected round-robin entity diversity across top 2, got %#v", rr)
	}
	if math.Abs(RRFScore(0, 0)-1.0/61.0) > 1e-9 {
		t.Fatalf("unexpected default RRFScore(0,0): %f", RRFScore(0, 0))
	}
}

func TestAutoMergeModalityBoostAndSafetyNet(t *testing.T) {
	chunks := []RankedChunk{
		{ID: "c1", ParentID: "p1", Entity: "E1", ChunkType: "text", Content: "part 1", Score: 0.8},
		{ID: "c2", ParentID: "p1", Entity: "E1", ChunkType: "text", Content: "part 2", Score: 0.9},
		{ID: "c3", ParentID: "p2", Entity: "E2", ChunkType: "table", Content: "| A | 1 |", Score: 0.7},
	}
	merged := AutoMergeSiblings(chunks, map[string]string{"p1": "full parent 1"}, 2, 2)
	if len(merged) != 2 || merged[0].ID != "p1" || merged[0].ChunkType != "parent" || merged[0].Score != 0.9 {
		t.Fatalf("unexpected AutoMergeSiblings result: %#v", merged)
	}

	boosted := ApplyModalityBoost(merged, "lookup", map[string]float64{"lookup:table": 2.0})
	if boosted[0].ID != "c3" {
		t.Fatalf("expected table chunk promoted to #1 after modality boost, got %#v", boosted)
	}

	safe := ApplyRerankSafetyNet(boosted[:1], []RankedChunk{{ID: "c3", Score: 1.0}, {ID: "pre-1", Score: 0.95}}, 2)
	if len(safe) != 2 || safe[1].ID != "pre-1" || safe[1].Score != boosted[0].Score {
		t.Fatalf("unexpected ApplyRerankSafetyNet result: %#v", safe)
	}
}
