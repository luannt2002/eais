package pipeline

import (
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestEnrichRetrievalQueryWithHistoryAnchorsShortFollowUp(t *testing.T) {
	turns := []Turn{{
		Question: "Bên shop có gói chăm sóc da cấp ẩm không?",
		Answer:   "Có gói CSD Cấp nước đa tầng 299k và Hydra Ballet 699k.",
	}}
	got := enrichRetrievalQueryWithHistory("Gói 299k mua liệu trình giá sao?", turns, func(s string) string { return s })
	if !strings.Contains(got, "CSD Cấp nước đa tầng") || !strings.Contains(got, "chăm sóc da") {
		t.Fatalf("expected short follow-up query to be anchored with prior turn, got %q", got)
	}
	standalone := enrichRetrievalQueryWithHistory("Cho mình hỏi thông tin chi tiết về dịch vụ triệt lông vùng râu nam có bảo hành không?", turns, func(s string) string { return s })
	if strings.Contains(standalone, "ngữ cảnh lượt trước") {
		t.Fatalf("long standalone query must remain unchanged, got %q", standalone)
	}
}

func TestEnrichRetrievalQueryWithContextFallsBackToRoomSummary(t *testing.T) {
	summary := "- Mình muốn tư vấn gói trị mụn cho da nhạy cảm\n- Ngân sách khoảng 3 triệu"
	got := enrichRetrievalQueryWithContext("Vậy nên chọn gói nào?", nil, summary, func(s string) string { return s })
	if !strings.Contains(got, "trị mụn") || !strings.Contains(got, "da nhạy cảm") {
		t.Fatalf("expected short follow-up with empty recent turns to anchor on roomSummary, got %q", got)
	}
}

func TestCapLeanEvidenceCharsKeepsTopAndEnforcesBudget(t *testing.T) {
	ev := []contracts.Evidence{
		{ID: "c1", Text: strings.Repeat("a", 2000)},
		{ID: "c2", Text: strings.Repeat("b", 1000)},
		{ID: "c3", Text: strings.Repeat("c", 1000)},
	}
	got := capLeanEvidenceChars(ev, 3200)
	if len(got) != 2 || got[0].ID != "c1" || got[1].ID != "c2" {
		t.Fatalf("expected [c1, c2] under 3200-char cap, got %d items", len(got))
	}
}
