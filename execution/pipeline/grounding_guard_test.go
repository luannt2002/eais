package pipeline

import (
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func TestUngroundedQueryAnchorsSkipsSelfIntroductionName(t *testing.T) {
	ev := []contracts.Evidence{{
		ID:     "doc#1",
		Kind:   contracts.EvidencePassage,
		Text:   "Điều 30. Quản lý truy cập hệ thống thông tin và phân quyền người dùng.",
		Source: contracts.SourceRef{Name: "Thông tư 09"},
	}}
	missing := ungroundedQueryAnchors("Tôi là Minh, SĐT 0987 654 321, hỏi quy định phân quyền truy cập", ev)
	if len(missing) != 0 {
		t.Fatalf("expected self-intro name 'Minh' to be ignored, got missing=%v", missing)
	}
}

func TestPrioritizeFallbackEvidencePrefersCitedSubstantiveChunk(t *testing.T) {
	ev := []contracts.Evidence{
		{ID: "doc#tiny", Text: "Mục 9"},
		{ID: "doc#other", Text: "Điều 56. Hiệu lực thi hành của Thông tư này kể từ ngày 01 tháng 01 năm 2021."},
		{ID: "doc#cited", Text: "Điều 28. Yêu cầu đối với mật khẩu và xác thực người dùng khi truy cập hệ thống thông tin."},
	}
	draft := contracts.Draft{
		Claims: []contracts.Claim{{Text: "Điều 28", EvidenceIDs: []string{"doc#cited"}}},
	}
	ordered := prioritizeFallbackEvidence(draft, ev)
	if len(ordered) != 3 || ordered[0].ID != "doc#cited" || ordered[2].ID != "doc#tiny" {
		t.Fatalf("unexpected fallback evidence order: %+v", ordered)
	}
}

func TestHasLeadingCitationDetectsMidOpeningTheo(t *testing.T) {
	if !hasLeadingCitation("Anh/chị ơi, theo Bảng Ma Trận Gói Chăm Sóc Da thì gói 6tr có 6 buổi.", "Bảng Ma Trận Gói Chăm Sóc Da") {
		t.Fatal("expected mid-opening 'theo ' to be detected")
	}
	if hasLeadingCitation("Triệt lông cả chân giá buổi lẻ 699000.", "Bảng Giá Triệt Lông") {
		t.Fatal("did not expect plain answer without source mention to match")
	}
}

func TestEnrichRetrievalQueryWithHistoryCarriesShortEllipsis(t *testing.T) {
	turns := []Turn{{
		Question: "Quy định kiểm tra, đánh giá an ninh mạng tại Điều 42 như thế nào?",
		Answer:   "Điều 42 quy định tổ chức phải kiểm tra, đánh giá an ninh mạng định kỳ.",
	}}
	got := enrichRetrievalQueryWithHistory("tần suất bao lâu một lần?", turns, func(s string) string { return s })
	if !strings.Contains(got, "Điều 42") {
		t.Fatalf("expected short ellipsis follow-up to carry previous topic, got %q", got)
	}
}

func TestSplitQuestionsDoesNotSplitVerbPairAtVa(t *testing.T) {
	parts := normalization.SplitQuestions("Các test case về thêm và xóa Zalo bot gồm những bước nào?")
	if len(parts) > 1 {
		t.Fatalf("expected single question not to split on 'thêm và xóa', got %v", parts)
	}
}
