package rag

import (
	"context"
	"testing"
)

type stubEmbedder struct{ vec []float32 }

func (s stubEmbedder) Embed(_ context.Context, texts []string, _ bool) ([][]float32, error) {
	out := make([][]float32, len(texts))
	for i := range texts {
		out[i] = s.vec
	}
	return out, nil
}
func (s stubEmbedder) Name() string { return "stub/embed" }

type stubVectorSearcher struct {
	hits  map[string]float64
	calls int
}

func (s *stubVectorSearcher) SearchTopK(_ context.Context, _ []float32, _ int) (map[string]float64, error) {
	s.calls++
	return s.hits, nil
}

func TestScoreCosineUsesDBVectorSearcherWhenVectorsEmpty(t *testing.T) {
	c1 := &hybridCand{c: &chunk{key: "hash-a"}}
	c2 := &hybridCand{c: &chunk{key: "hash-b"}}
	searcher := &stubVectorSearcher{hits: map[string]float64{"hash-a": 0.91}}
	sem := &Semantic{
		Embedder: stubEmbedder{vec: []float32{0.5, 0.5}},
		Searcher: searcher,
		Pool:     10,
	}
	qvec, err := scoreCosine(context.Background(), sem, "test query", []*hybridCand{c1, c2})
	if err != nil {
		t.Fatalf("scoreCosine with DB searcher failed: %v", err)
	}
	if len(qvec) != 2 || searcher.calls != 1 {
		t.Fatalf("expected DB searcher to be called once, calls=%d len(qvec)=%d", searcher.calls, len(qvec))
	}
	if c1.cos != 0.91 || c2.cos != 0 {
		t.Fatalf("unexpected cosine scores: c1=%v c2=%v", c1.cos, c2.cos)
	}
}
