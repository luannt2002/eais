package pipeline

import (
	"strings"
	"testing"
)

func TestEnrichRetrievalQueryWithHistoryAnchorsReferentialFollowUp(t *testing.T) {
	turns := []Turn{{
		Question: "Bên shop có gói chăm sóc da cấp ẩm không?",
		Answer:   "Có gói CSD Cấp nước đa tầng 299k và Hydra Ballet 699k.",
	}}
	got := enrichRetrievalQueryWithHistory("Cái gói 299k đó mua liệu trình thì giá sao?", turns, func(s string) string { return s })
	if !strings.Contains(got, "CSD Cấp nước đa tầng") || !strings.Contains(got, "chăm sóc da") {
		t.Fatalf("expected retrieval query to be anchored with prior turn, got %q", got)
	}
	standalone := enrichRetrievalQueryWithHistory("Triệt lông vùng râu nam giá bao nhiêu?", turns, func(s string) string { return s })
	if standalone != "Triệt lông vùng râu nam giá bao nhiêu?" {
		t.Fatalf("non-referential query must remain unchanged, got %q", standalone)
	}
}
