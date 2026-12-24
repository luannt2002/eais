package validation

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestTableRowBindingDetectsCrossRowPriceSwap(t *testing.T) {
	ev := []contracts.Evidence{{
		ID: "e1",
		Text: "| STT | Dịch vụ | Giá |\n" +
			"| --- | --- | --- |\n" +
			"| 1 | Trị mụn cơ bản | 500.000 VNĐ |\n" +
			"| 2 | Trẻ hóa Laser | 2.500.000 VNĐ |\n" +
			"| 3 | Peel da sinh học | 1.200.000 VNĐ |",
	}}

	good := contracts.Draft{Text: "Dịch vụ Trị mụn cơ bản có giá 500.000 VNĐ."}
	if vs := TableRowBinding(good, ev); len(vs) != 0 {
		t.Fatalf("expected valid same-row answer to pass, got %+v", vs)
	}

	swapped := contracts.Draft{Text: "Dịch vụ Trị mụn cơ bản có giá 2.500.000 VNĐ."}
	vs := TableRowBinding(swapped, ev)
	if len(vs) != 1 || vs[0].Code != "CROSS_ROW_NUMBER_MISMATCH" {
		t.Fatalf("expected CROSS_ROW_NUMBER_MISMATCH for swapped row price, got %+v", vs)
	}

	comparison := contracts.Draft{Text: "Trị mụn cơ bản giá 500.000 VNĐ còn Trẻ hóa Laser giá 2.500.000 VNĐ."}
	if vs := TableRowBinding(comparison, ev); len(vs) != 0 {
		t.Fatalf("multi-row comparison on same sentence should not false-positive, got %+v", vs)
	}

	evMulti := []contracts.Evidence{{
		ID: "e2",
		Text: "| STT | Vùng triệt | Giá buổi lẻ | Giá Combo 10 buổi |\n" +
			"| --- | --- | --- | --- |\n" +
			"| 1 | Nách | 199000 | 1199000 |\n" +
			"| 2 | Bikini (Bi) | 499000 | 2990000 |",
	}}
	typo := contracts.Draft{Text: "- Bikini (Bi): Giá buổi lẻ 499.000 đ | Giá Combo 10 buổi 2.999.000 đ"}
	vsTypo := TableRowBinding(typo, evMulti)
	if len(vsTypo) != 1 || vsTypo[0].Code != "ROW_NUMBER_HALLUCINATION" {
		t.Fatalf("expected ROW_NUMBER_HALLUCINATION for 2.999.000 vs 2.990.000, got %+v", vsTypo)
	}
}
