package rag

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
