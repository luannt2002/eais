package retrieve

import (
	"math"
	"testing"
)

func TestMMRFilterVectorAndTrigramDiversity(t *testing.T) {
	chunks := []RankedChunk{
		{ID: "a", Content: "policy alpha", Score: 0.95, Vector: []float32{1, 0}},
		{ID: "a-dup", Content: "policy alpha copy", Score: 0.94, Vector: []float32{0.99, 0.01}},
		{ID: "b", Content: "pricing beta", Score: 0.85, Vector: []float32{0, 1}},
	}
	got := MMRFilter(chunks, 0.7, 0.9, 2, 1)
	if len(got) != 2 || got[0].ID != "a" || got[1].ID != "b" {
		t.Fatalf("expected diverse selection [a, b], got %#v", got)
	}

	textChunks := []RankedChunk{
		{ID: "t1", Content: "chính sách bảo hành sản phẩm chính hãng", Score: 0.9},
		{ID: "t2", Content: "chính sách bảo hành sản phẩm chính hãng", Score: 0.89},
		{ID: "t3", Content: "quy trình hoàn tiền trong bảy ngày", Score: 0.8},
	}
	gotText := MMRFilter(textChunks, 0.7, 0.8, 2, 1)
	if len(gotText) != 2 || gotText[1].ID != "t3" {
		t.Fatalf("expected trigram MMR to skip duplicate t2, got %#v", gotText)
	}
}

func TestLostInMiddleAndCosineSim(t *testing.T) {
	reordered := ReorderLostInMiddle([]RankedChunk{
		{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"},
	})
	if reordered[0].ID != "1" || reordered[len(reordered)-1].ID != "2" {
		t.Fatalf("expected top-2 bookended at start and end, got %#v", reordered)
	}

	if math.Abs(CosineSim32([]float32{1, 0}, []float32{1, 0})-1.0) > 1e-9 {
		t.Fatalf("expected CosineSim32=1.0")
	}
	if CosineSim32([]float32{1}, []float32{1, 2}) != 0 || CosineSim32(nil, nil) != 0 {
		t.Fatalf("expected CosineSim32=0 on mismatch/empty")
	}
}
