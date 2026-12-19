package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/intelligence/rag/chunk"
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

func TestAutoContextualizerTableCalcAndBiTemporal(t *testing.T) {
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

	store := chunk.NewTemporalFactStore()
	t1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	store.Supersede(chunk.TemporalFact{ID: "f1", TenantID: "t1", Subject: "SKU-A", Predicate: "price", Value: "1000", ValidFrom: t1})
	store.Supersede(chunk.TemporalFact{ID: "f2", TenantID: "t1", Subject: "SKU-A", Predicate: "price", Value: "1200", ValidFrom: t2})

	oldFacts := store.QueryAt("t1", "SKU-A", "price", time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC))
	newFacts := store.QueryAt("t1", "SKU-A", "price", time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC))
	if len(oldFacts) != 1 || oldFacts[0].Value != "1000" {
		t.Fatalf("expected historical price 1000 at March, got %+v", oldFacts)
	}
	if len(newFacts) != 1 || newFacts[0].Value != "1200" {
		t.Fatalf("expected superseded price 1200 at July, got %+v", newFacts)
	}
}
