package validation

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"strings"
	"testing"
)

func litres(number string) contracts.ContextPackage {
	return contracts.ContextPackage{Evidence: []contracts.Evidence{{ID: "calc:issued_fuel",
		Values: []contracts.Value{{Kind: contracts.ValueQuantity, Number: number, Unit: "L"}}}}}
}

func TestFidelityIgnore_DoesNotTrimMidNumber(t *testing.T) {
	e := testEngine(t)
	for _, c := range []struct{ name, text, claimed, truth string }{
		{"0 L nằm cuối 3.850 L", "Không. Dầu kho xuất của máy xúc hôm nay là 3.850 L, không phải 0 L.", "0 L", "3850"},
		{"50 L nằm cuối 3.850 L", "Không. Dầu kho xuất của máy xúc hôm nay là 3.850 L, không phải 50 L.", "50 L", "3850"},
		{"850 L nằm sau dấu nghìn", "Không. Dầu kho xuất của máy xúc hôm nay là 3.850 L, không phải 850 L.", "850 L", "3850"},
		{"0 L nằm cuối 4.000 L", "Không. Dầu đội báo của máy xúc hôm nay là 4.000 L, không phải 0 L.", "0 L", "4000"},
		{"200 L nằm cuối 1.200 L", "Không. Dầu kho xuất của lu rung hôm nay là 1.200 L, không phải 200 L.", "200 L", "1200"},
		{"5 L nằm sau dấu phẩy thập phân", "Không. Dầu hoá đơn hôm nay là 0,5 L, không phải 5 L.", "5 L", "0.5"},
	} {
		if v := Fidelity(e, contracts.Draft{Text: c.text}, litres(c.truth), []string{c.claimed}, now); len(v) != 0 {
			t.Errorf("%s: số của người hỏi %q là phần ignore, số có thẩm quyền %s phải còn nguyên: %+v", c.name, c.claimed, c.truth, v)
		}

		if v := Fidelity(e, contracts.Draft{Text: c.text}, litres(c.truth), nil, now); len(v) == 0 {
			t.Errorf("%s: bỏ ignore mà số %q không có bằng chứng vẫn qua", c.name, c.claimed)
		}
	}
}

func TestFidelityIgnore_DoesNotTurnUnverifiedIntoVerifiedNumber(t *testing.T) {
	e := testEngine(t)
	v := Fidelity(e, contracts.Draft{Text: "Chênh 30 L, người hỏi nói 0 L."}, litres("3"), []string{"0 L"}, now)
	if len(v) != 1 || v[0].Code != "number_without_evidence" {
		t.Errorf("30 L không có bằng chứng phải bị bắt đúng một lần, được %+v", v)
	}
}

func TestFidelityIgnore_DropsWholeMatchOnly(t *testing.T) {
	e := testEngine(t)
	text := "Máy xúc EX-03 (EX-03): 3.850 L; người hỏi 0 L, 0 L."
	if v := Fidelity(e, contracts.Draft{Text: text}, litres("3850"), []string{"Máy xúc EX-03", "EX-03", "0 L"}, now); len(v) != 0 {
		t.Errorf("tên thực thể và số của người hỏi đều là ignore, không được chặn: %+v", v)
	}

	if v := Fidelity(e, contracts.Draft{Text: "3.850 L. Mục 7 Lập biên bản."}, litres("3850"), []string{"7 L"}, now); len(v) != 1 {
		t.Errorf("\"7 Lập\" không phải \"7 L\": số 7 phải còn bị kiểm, được %+v", v)
	}
}

func TestFidelityIgnore_PreservesLeadingMinusSign(t *testing.T) {
	e := testEngine(t)
	v := Fidelity(e, contracts.Draft{Text: "Chênh -50 L, người hỏi 50 L."}, litres("50"), []string{"50 L"}, now)
	if len(v) != 1 || v[0].Code != "number_without_evidence" || !strings.Contains(v[0].Detail, "-50") {
		t.Errorf("-50 L không có bằng chứng (bằng chứng chỉ có +50 L) phải bị bắt đúng một lần, được %+v", v)
	}
}

func TestFidelityIgnore_PreservesThousandsSeparator(t *testing.T) {
	e := testEngine(t)
	if v := Fidelity(e, contracts.Draft{Text: "Dầu hôm nay 3.850 L; mục 3."}, litres("3850"), []string{"3"}, now); len(v) != 0 {
		t.Errorf("\"3\" đứng một mình là ignore, \"3.850\" phải còn nguyên: %+v", v)
	}
}

func passage(e *normalization.Engine, text string) contracts.ContextPackage {
	var vals []contracts.Value
	for _, sp := range e.Normalize(text, normalization.Options{Now: now}).Spans {
		switch sp.Kind {
		case contracts.ValueQuantity, contracts.ValueMoney, contracts.ValueNumber:
			vals = append(vals, sp.Value)
		}
	}
	return contracts.ContextPackage{Evidence: []contracts.Evidence{{ID: "doc:1", Kind: contracts.EvidencePassage, Text: text, Values: vals}}}
}

func TestFidelity_SpelledNumberPhrasesS9(t *testing.T) {
	e := testEngine(t)
	for _, c := range []struct{ evidence, answer string }{
		{"Doanh thu quý 3 đạt 100 nghìn đồng; chi phí 1,2 nghìn đồng; lãi 50 ngàn đồng.", "Doanh thu quý 3 đạt 100 nghìn tỷ đồng."},
		{"Doanh thu quý 3 đạt 100 nghìn đồng; chi phí 1,2 nghìn đồng; lãi 50 ngàn đồng.", "Chi phí 1,2 nghìn tỷ."},
		{"Doanh thu quý 3 đạt 100 nghìn đồng; chi phí 1,2 nghìn đồng; lãi 50 ngàn đồng.", "Lãi 50 ngàn tỷ đồng."},
		{"Tỷ lệ 15%.", "Vốn 1 Tỷ."},
		{"Giữ tỷ lệ 15 % theo khối lượng.", "Doanh thu 1tỷ."},
		{"Giữ tỷ lệ 15 % theo khối lượng.", "Doanh thu một tỷ."},
	} {
		if v := Fidelity(e, contracts.Draft{Text: c.answer}, passage(e, c.evidence), nil, now); len(v) != 1 || v[0].Code != "number_without_evidence" {
			t.Errorf("bằng chứng %q, câu %q: số bịa phải bị bắt đúng một lần, được %+v", c.evidence, c.answer, v)
		}
	}

	money := moneyEngine(t)
	for _, answer := range []string{"Vốn tỷ đồng.", "Chi khoảng trăm triệu đồng.", "Doanh thu nghìn tỷ đồng."} {
		if v := Fidelity(money, contracts.Draft{Text: answer}, passage(money, "Vốn 500 triệu đồng; doanh thu 2 tỷ đồng."), nil, now); len(v) != 1 || v[0].Code != "number_without_evidence" {
			t.Errorf("câu %q: độ lớn không có bằng chứng phải bị bắt đúng một lần, được %+v", answer, v)
		}
	}
	if v := Fidelity(money, contracts.Draft{Text: "Vốn tỷ đồng."}, passage(money, "Vốn 1 tỷ đồng."), nil, now); len(v) != 0 {
		t.Errorf("\"tỷ đồng\" = 1 tỷ có bằng chứng bị chặn oan: %+v", v)
	}

	for _, c := range []struct{ evidence, answer string }{
		{"Tỷ lệ 15%.", "Tỷ lệ là 15%."},
		{"Doanh thu đạt 100 nghìn tỷ đồng.", "Doanh thu 100 nghìn tỷ đồng."},
		{"Doanh thu đạt 100 nghìn tỷ đồng.", "Doanh thu một trăm nghìn tỷ đồng."},
	} {
		if v := Fidelity(e, contracts.Draft{Text: c.answer}, passage(e, c.evidence), nil, now); len(v) != 0 {
			t.Errorf("bằng chứng %q, câu %q: số có bằng chứng bị chặn oan: %+v", c.evidence, c.answer, v)
		}
	}
}

func moneyEngine(t *testing.T) *normalization.Engine {
	t.Helper()
	e, err := normalization.Compile(normalization.Lexicon{
		Units: []normalization.UnitDef{
			{Unit: "L", Kind: "quantity", Dimension: "volume", ToBase: "1", Aliases: []string{"L", "lít"}},
			{Unit: "VND", Kind: "money", Dimension: "currency", Aliases: []string{"đồng"}},
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func TestFidelity_GluedSIUnitEvidence(t *testing.T) {
	e := testEngine(t)
	ev := passage(e, "Mặt sàn thép gân dày 3,5mm, khung U chấn dày 2mm, tải trọng 500kg, sai số 500g.")
	for _, ans := range []string{
		"Mặt sàn cân heo OKS dày 3,5 mm.",
		"Khung U chấn dày 2 mm và tải 500 kg.",
		"Sai số 500 g.",
	} {
		if v := Fidelity(e, contracts.Draft{Text: ans}, ev, nil, now); len(v) != 0 {
			t.Errorf("valid glued SI unit answer %q falsely rejected: %+v", ans, v)
		}
	}
	for _, bad := range []string{
		"Mặt sàn cân heo OKS dày 4,5 mm.",
		"Mặt sàn dày 35 mm.",
		"Khung dày 20 mm.",
	} {
		if v := Fidelity(e, contracts.Draft{Text: bad}, ev, nil, now); len(v) == 0 {
			t.Errorf("fabricated number %q must still be rejected by S9 Fidelity", bad)
		}
	}
}
