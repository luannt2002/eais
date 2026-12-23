package httpapi

import (
	"testing"

	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

func TestDetectNearDuplicateTitles(t *testing.T) {
	items := []documentListItem{
		{DocumentSummary: storecontracts.DocumentSummary{ID: "1", Title: "Bảng Giá Dịch Vụ Chăm Sóc Da 2025"}, WorkspaceID: "ws1", AgentID: "bot1"},
		{DocumentSummary: storecontracts.DocumentSummary{ID: "2", Title: "Bảng Giá Dịch Vụ Chăm Sóc Da 2026"}, WorkspaceID: "ws1", AgentID: "bot1"},
		{DocumentSummary: storecontracts.DocumentSummary{ID: "3", Title: "Quy Trình Tiếp Đón Khách Hàng"}, WorkspaceID: "ws1", AgentID: "bot1"},
	}
	detectNearDuplicateTitles(items)
	if items[0].NearDuplicateOf != "Bảng Giá Dịch Vụ Chăm Sóc Da 2026" {
		t.Fatalf("expected near duplicate detected for item 0, got %q", items[0].NearDuplicateOf)
	}
	if items[1].NearDuplicateOf != "Bảng Giá Dịch Vụ Chăm Sóc Da 2025" {
		t.Fatalf("expected near duplicate detected for item 1, got %q", items[1].NearDuplicateOf)
	}
	if items[2].NearDuplicateOf != "" {
		t.Fatalf("expected no duplicate for unrelated doc, got %q", items[2].NearDuplicateOf)
	}
}

func TestDetectNearDuplicatesByContentDifferentFilenames(t *testing.T) {
	items := []documentListItem{
		{DocumentSummary: storecontracts.DocumentSummary{ID: "old-1", Title: "Bảng Giá 2025"}, WorkspaceID: "ws1", AgentID: "bot1"},
		{DocumentSummary: storecontracts.DocumentSummary{ID: "new-2", Title: "Chi Phí Dịch Vụ Spa Áp Dụng Mới"}, WorkspaceID: "ws1", AgentID: "bot1"},
	}
	body2025 := "| Dịch vụ | Giá |\n|---|---|\n| Chăm sóc da cấp nước đa tầng chuyên sâu | 299.000đ |\n| Triệt lông công nghệ diode laser nách | 499.000đ |\n| Liệu trình phục hồi da nhạy cảm sau peel | 799.000đ |\n| Gội đầu dưỡng sinh thảo dược thư giãn | 199.000đ |"
	body2026 := "| Dịch vụ | Giá |\n|---|---|\n| Chăm sóc da cấp nước đa tầng chuyên sâu | 350.000đ |\n| Triệt lông công nghệ diode laser nách | 550.000đ |\n| Liệu trình phục hồi da nhạy cảm sau peel | 850.000đ |\n| Gội đầu dưỡng sinh thảo dược thư giãn | 220.000đ |"
	sigs := []map[string]struct{}{
		contentTokenSignature(body2025),
		contentTokenSignature(body2026),
	}
	detectNearDuplicates(items, sigs)
	if items[0].NearDuplicateID != "new-2" || items[1].NearDuplicateID != "old-1" {
		t.Fatalf("expected content duplicate detected across different filenames, got %+v / %+v", items[0], items[1])
	}
}
