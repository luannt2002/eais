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

func TestApplyCharCapUsesRunesAndLostInMiddleAndWindows(t *testing.T) {
	vn := []RankedChunk{
		{ID: "1", Content: "Tiếng Việt", Score: 0.9},
		{ID: "2", Content: "Bản ghi số hai", Score: 0.8},
		{ID: "3", Content: "Đoạn rất dài vượt quá giới hạn ký tự rune", Score: 0.7},
	}
	capped := ApplyCharCapAndReorder(vn, 25)
	if len(capped) != 2 {
		t.Fatalf("expected 2 Vietnamese chunks within 25-rune cap (10+14=24 runes), got %d: %#v", len(capped), capped)
	}

	reordered := ReorderLostInMiddle([]RankedChunk{
		{ID: "1"}, {ID: "2"}, {ID: "3"}, {ID: "4"},
	})
	if reordered[0].ID != "1" || reordered[len(reordered)-1].ID != "2" {
		t.Fatalf("expected top-2 bookended at start and end, got %#v", reordered)
	}

	cliff := CliffDetectFilter([]RankedChunk{
		{ID: "1", Score: 0.9}, {ID: "2", Score: 0.8}, {ID: "3", Score: 0.1},
	}, 0.5, 1)
	if len(cliff) != 2 {
		t.Fatalf("expected cliff drop at index 2, got %d", len(cliff))
	}

	wins := PlanNeighborWindows([]struct {
		DocID string
		Index int
	}{
		{DocID: "d1", Index: 2},
		{DocID: "d1", Index: 4},
		{DocID: "d2", Index: 10},
	}, 1)
	if len(wins) != 2 || wins[0] != (IndexWindow{DocID: "d1", Lo: 1, Hi: 5}) || wins[1] != (IndexWindow{DocID: "d2", Lo: 9, Hi: 11}) {
		t.Fatalf("unexpected merged windows: %#v", wins)
	}

	if math.Abs(CosineSim32([]float32{1, 0}, []float32{1, 0})-1.0) > 1e-9 {
		t.Fatalf("expected CosineSim32=1.0")
	}
	if CosineSim32([]float32{1}, []float32{1, 2}) != 0 || CosineSim32(nil, nil) != 0 {
		t.Fatalf("expected CosineSim32=0 on mismatch/empty")
	}
}
