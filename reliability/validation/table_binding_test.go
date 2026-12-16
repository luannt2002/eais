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
}
