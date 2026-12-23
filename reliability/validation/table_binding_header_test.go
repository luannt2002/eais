package validation

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestTableRowBindingIgnoresOrdinalColumnAndHeaderNumbers(t *testing.T) {
	table := `| STT | Vùng triệt | Giá buổi lẻ | Giá Combo 10 buổi |
| --- | --- | --- | --- |
| 1 | Mép | 129000 | 899000 |
| 7 | Cả chân | 699000 | 3999000 |
| 10 | Bikini (Bi) | 499000 | 2999000 |`

	ev := []contracts.Evidence{{
		ID:     "doc#0",
		Kind:   contracts.EvidencePassage,
		Text:   table,
		Source: contracts.SourceRef{Name: "Bảng Giá Triệt Lông"},
	}}

	validDraft := contracts.Draft{
		Text: "Triệt lông cả chân giá buổi lẻ 699000, giá Combo 10 buổi 3999000 ạ.",
	}
	if vs := TableRowBinding(validDraft, ev); len(vs) > 0 {
		t.Fatalf("expected 0 violations when citing Combo 10 (header) vs STT 10, got %+v", vs)
	}

	wrongPriceDraft := contracts.Draft{
		Text: "Triệt lông cả chân giá buổi lẻ 499000, giá Combo 10 buổi 2999000 ạ.",
	}
	if vs := TableRowBinding(wrongPriceDraft, ev); len(vs) == 0 {
		t.Fatalf("expected CROSS_ROW_NUMBER_MISMATCH when swapping Bikini prices onto Cả chân")
	}
}
