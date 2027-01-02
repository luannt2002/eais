package validation

import (
	"math/big"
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
		t.Fatalf("valid multi-row comparison on same sentence should not false-positive, got %+v", vs)
	}

	swappedComparison := contracts.Draft{Text: "Trị mụn cơ bản giá 2.500.000 VNĐ còn Trẻ hóa Laser giá 500.000 VNĐ."}
	if vs := TableRowBinding(swappedComparison, ev); len(vs) != 2 {
		t.Fatalf("swapped multi-row comparison must catch both mismatches, got %+v", vs)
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

func TestTableRowBindingEdgeCasesAndMutationBoundaries(t *testing.T) {
	ev := []contracts.Evidence{{
		ID: "e3",
		Text: "| Sản phẩm | Giá | Chiết khấu |\n" +
			"| --- | --- | --- |\n" +
			"| Cân Treo 3 Tấn | 3.500.000 | 5% |\n" +
			"| Cân Treo 5 Tấn | 5.200.000 | 8% |\n" +
			"| M01 | 1.000 | 10 |\n" +
			"| M02 | 1.050 | 12 |",
	}}

	if vs := TableRowBinding(contracts.Draft{Text: "Cân Treo 3 Tấn có chiết khấu 8%."}, ev); len(vs) != 1 || vs[0].Code != "CROSS_ROW_NUMBER_MISMATCH" {
		t.Fatalf("expected small percentage swap 8%% to be caught, got %+v", vs)
	}
	if vs := TableRowBinding(contracts.Draft{Text: "M01 có giá 5.200.000 VNĐ."}, ev); len(vs) != 1 || vs[0].Code != "CROSS_ROW_NUMBER_MISMATCH" {
		t.Fatalf("expected 3-char code M01 mismatch to be caught, got %+v", vs)
	}
	if vs := TableRowBinding(contracts.Draft{Text: "M02 đi kèm số 10."}, ev); len(vs) != 1 || vs[0].Code != "CROSS_ROW_NUMBER_MISMATCH" {
		t.Fatalf("exact boundary number 10 must be checked across rows, got %+v", vs)
	}
	if vs := TableRowBinding(contracts.Draft{Text: "M01 có giá 1.100 VNĐ."}, ev); len(vs) != 1 || vs[0].Code != "ROW_NUMBER_HALLUCINATION" {
		t.Fatalf("exact boundary row number 1000 must trigger near-row hallucination, got %+v", vs)
	}
	if vs := TableRowBinding(contracts.Draft{Text: "Cân Treo 3 Tấn giá 3.500.000 giảm 10% còn 3.150.000 VNĐ."}, ev); len(vs) != 0 {
		t.Fatalf("legitimate discount calculation citing base price must not false-positive, got %+v", vs)
	}

	evTwoCol := []contracts.Evidence{{
		ID: "e4",
		Text: "| Hạng mục | Giá |\n" +
			"| --- | --- |\n" +
			"| Gói Chuẩn | 2000 |\n" +
			"| Gói Nâng Cao | 4000 |",
	}}
	if vs := TableRowBinding(contracts.Draft{Text: "Gói Chuẩn giá 4000"}, evTwoCol); len(vs) != 1 {
		t.Fatalf("2-column table must be parsed and checked, got %+v", vs)
	}
	if !isMarkdownSeparator([]string{"---", ":---:"}) || isMarkdownSeparator([]string{"Tên", "Giá"}) {
		t.Fatal("isMarkdownSeparator boundary check failed")
	}
	if containsLetter("123456") || !containsLetter("M01") {
		t.Fatal("containsLetter boundary check failed")
	}
	if _, ok := findNearRowNumber([]*big.Rat{big.NewRat(1000, 1)}, big.NewRat(1050, 1)); !ok {
		t.Fatal("findNearRowNumber at exact 1000 boundary must match")
	}
	if _, ok := findNearRowNumber([]*big.Rat{big.NewRat(999, 1)}, big.NewRat(1050, 1)); ok {
		t.Fatal("findNearRowNumber below 1000 must not match")
	}
	dupDraft := contracts.Draft{Text: "M01 có giá 5.200.000; M01 có giá 5.200.000"}
	if vs := TableRowBinding(dupDraft, ev); len(vs) != 1 {
		t.Fatalf("duplicate violation must be deduplicated to 1, got %d", len(vs))
	}
	if isSmallUnitNumber("không có số", "5") {
		t.Fatal("missing raw number must return false from isSmallUnitNumber")
	}
	evTwoPipe := []contracts.Evidence{{
		ID: "e5",
		Text: "| Hạng mục | Giá\n" +
			"| --- | ---\n" +
			"| Gói Một | 2000\n" +
			"| Gói Hai | 4000",
	}}
	if vs := TableRowBinding(contracts.Draft{Text: "Gói Một giá 4000"}, evTwoPipe); len(vs) != 1 {
		t.Fatalf("2-pipe markdown rows without trailing pipe must be parsed, got %+v", vs)
	}
	evTextOnlyRow := []contracts.Evidence{{
		ID: "e6",
		Text: "| Hạng mục | Giá |\n" +
			"| --- | --- |\n" +
			"| Gói Một | Miễn phí |\n" +
			"| Gói Hai | 4000 |",
	}}
	if tbls := extractEvidenceTables(evTextOnlyRow); len(tbls) != 0 {
		t.Fatalf("row with zero numbers must be skipped leaving <2 numeric rows, got %+v", tbls)
	}
}
