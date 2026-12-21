package runtime

import (
	"context"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
)

type staticKnowledgeRetriever struct {
	ev []contracts.Evidence
}

func (s staticKnowledgeRetriever) Retrieve(_ context.Context, _ contracts.Principal, _ string, _ int) ([]contracts.Evidence, error) {
	return s.ev, nil
}

func TestDiverseRetrieverDeduplicatesNearIdenticalChunks(t *testing.T) {
	dr := &diverseRetriever{
		base: staticKnowledgeRetriever{
			ev: []contracts.Evidence{
				{ID: "c1", Text: "Bảng giá sản phẩm dòng A là 1.500.000 VNĐ bảo hành 12 tháng", Confidence: 0.95},
				{ID: "c2", Text: "Bảng giá sản phẩm dòng A là 1.500.000 VNĐ bảo hành 12 tháng", Confidence: 0.90},
				{ID: "c3", Text: "Chính sách giao hàng toàn quốc miễn phí cho đơn hàng trên 2 triệu", Confidence: 0.85},
			},
		},
	}
	got, err := dr.Retrieve(context.Background(), contracts.Principal{TenantID: "t1"}, "giá và giao hàng", 3)
	if err != nil {
		t.Fatalf("diverse retrieve err: %v", err)
	}
	if len(got) != 2 {
		t.Fatalf("expected MMR to drop near-duplicate chunk c2 (3 -> 2), got %d: %+v", len(got), got)
	}
}

func TestAutoContextualizerAndTableCalc(t *testing.T) {
	md := "# Bảng giá chuẩn\n\n| Sản phẩm | Giá |\n|---|---|\n| Loại A | 1000 |\n| Loại B | 2500 |\n"
	doc, err := rag.ParseMarkdownDocument("pricing.md", md, "t1")
	if err != nil {
		t.Fatalf("parse markdown: %v", err)
	}
	enriched := (&rag.AutoContextualizer{}).Enrich(context.Background(), doc)
	if enriched.Summary == "" || enriched.Body == "" {
		t.Fatalf("expected AutoContextualizer to populate Summary and keep Body, got summary=%q", enriched.Summary)
	}

	calcRes, err := retrieve.CalculateMarkdownTable(md, "Giá", retrieve.TableOpSum, "", "")
	if err != nil || calcRes.Value == nil || calcRes.Value.RatString() != "3500" {
		t.Fatalf("expected exact table SUM=3500, got %+v err=%v", calcRes, err)
	}
}
