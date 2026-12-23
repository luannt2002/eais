package pipeline

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestPinCatalogEvidenceIdempotent(t *testing.T) {
	base := []contracts.Evidence{{ID: "doc-1#0", Text: "Chi tiết mẫu A", Source: contracts.SourceRef{DocumentID: "doc-1"}}}
	pinned := pinCatalogEvidence(base, "- Kho A: Tổng 500 mục gồm 4 nhóm")
	if len(pinned) != 2 || pinned[0].Source.DocumentID != "catalog:index" {
		t.Fatalf("expected catalog:index pinned at index 0, got %+v", pinned)
	}
	again := pinCatalogEvidence(pinned, "- Kho A: Tổng 500 mục gồm 4 nhóm")
	if len(again) != 2 {
		t.Fatalf("expected idempotent pin, got %d entries", len(again))
	}
	if empty := pinCatalogEvidence(base, "   "); len(empty) != 1 {
		t.Fatalf("expected empty catalog to leave evidence unchanged, got %d", len(empty))
	}
}
