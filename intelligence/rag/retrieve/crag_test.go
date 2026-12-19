package retrieve

import (
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

type spyCRAGRetriever struct {
	results []contracts.Evidence
}

func (s *spyCRAGRetriever) Retrieve(context.Context, contracts.Principal, string, int) ([]contracts.Evidence, error) {
	return s.results, nil
}

type spyCRAGRewriter struct {
	called bool
}

func (s *spyCRAGRewriter) Rewrite(context.Context, string, int) ([]string, error) {
	s.called = true
	return []string{"rewritten"}, nil
}

func TestCorrectiveRetrieverBlocksSecretEgressToRewriter(t *testing.T) {
	base := &spyCRAGRetriever{results: []contracts.Evidence{{ID: "d1#1", Confidence: 0.2}}}
	rw := &spyCRAGRewriter{}
	crag := &CorrectiveRetriever{
		Base:     base,
		Rewriter: rw,
		Sanitizer: func(s string) string {
			return strings.ReplaceAll(s, "sk-secret1234567890", "[REDACTED]")
		},
	}

	ev, err := crag.Retrieve(context.Background(), contracts.Principal{TenantID: "t1"}, "chính sách sk-secret1234567890", 3)
	if err != nil {
		t.Fatalf("Retrieve: %v", err)
	}
	if rw.called {
		t.Fatal("expected CRAG to skip external Rewriter when query contains a secret")
	}
	if len(ev) != 1 || ev[0].ID != "d1#1" {
		t.Fatalf("expected initial evidence returned, got %+v", ev)
	}
}

func TestCorrectiveRetrieverThreeTierAndContextCancel(t *testing.T) {
	pr := contracts.Principal{TenantID: "t1"}
	base := &stubCRAGRetriever{
		byQuery: map[string][]contracts.Evidence{
			"vague":     {{ID: "noise-1", Confidence: 0.10}},
			"rewritten": {{ID: "good-1", Confidence: 0.85}},
		},
	}
	crag := &CorrectiveRetriever{
		Base:          base,
		Rewriter:      stubCRAGRewriter{out: []string{"rewritten"}},
		ConfidentHigh: 0.65,
		ConfidentLow:  0.25,
	}
	ev, err := crag.Retrieve(context.Background(), pr, "vague", 5)
	if err != nil {
		t.Fatalf("Retrieve failed: %v", err)
	}
	if len(ev) != 1 || ev[0].ID != "good-1" {
		t.Fatalf("expected Incorrect tier (< ConfidentLow) to drop noisy initial chunk, got %#v", ev)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	evCanceled, err := crag.Retrieve(ctx, pr, "vague", 5)
	if err != nil || len(evCanceled) != 1 || evCanceled[0].ID != "noise-1" {
		t.Fatalf("expected canceled ctx to skip sub-queries and return initial fallback, got %#v err=%v", evCanceled, err)
	}
}

type stubCRAGRetriever struct {
	byQuery map[string][]contracts.Evidence
}

func (s *stubCRAGRetriever) Retrieve(_ context.Context, _ contracts.Principal, query string, _ int) ([]contracts.Evidence, error) {
	return s.byQuery[query], nil
}

type stubCRAGRewriter struct {
	out []string
}

func (s stubCRAGRewriter) Rewrite(_ context.Context, _ string, _ int) ([]string, error) {
	return s.out, nil
}
