package validation

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"math/rand/v2"
	"slices"
	"strings"
	"testing"
	"time"
)

func testEngine(t *testing.T) *normalization.Engine {
	t.Helper()
	e, err := normalization.Compile(normalization.Lexicon{
		Units: []normalization.UnitDef{
			{Unit: "L", Kind: "quantity", Dimension: "volume", ToBase: "1", Aliases: []string{"L", "lít"}},
			{Unit: "h", Kind: "quantity", Dimension: "duration", ToBase: "1", Aliases: []string{"giờ"}},
		},
		Terms: []normalization.TermDef{{Term: "diesel_fuel", Label: "dầu", Aliases: []string{"dầu"}, DefaultUnit: "L"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

var now = time.Date(2026, 10, 20, 10, 0, 0, 0, time.UTC)

func TestDimensions(t *testing.T) {
	e := testEngine(t)
	if d := Dimensions(e, "được cấp bao nhiêu dầu?", now); !d["volume"] {
		t.Errorf(`"dầu" có đơn vị mặc định lít → phải có chiều volume, được %v`, d)
	}
	if d := Dimensions(e, "lập biên bản trong 24 giờ", now); d["volume"] || !d["duration"] {
		t.Errorf("chỉ có thời hạn → chỉ chiều duration, được %v", d)
	}
}

func TestForbidDimensions(t *testing.T) {
	e := testEngine(t)
	forbid := map[string]bool{"volume": true}
	if v := ForbidDimensions(e, contracts.Draft{Text: "Từ nay lượng xuất của máy là 5.000 L."}, forbid, now); len(v) != 1 || v[0].Code != "QUANTITY_FROM_DOCUMENT" {
		t.Errorf("lượng dầu lấy từ tài liệu phải bị chặn, được %+v", v)
	}
	if v := ForbidDimensions(e, contracts.Draft{Text: "Lập biên bản trong vòng 24 giờ."}, forbid, now); len(v) != 0 {
		t.Errorf("thời hạn không thuộc chiều bị cấm phải qua, được %+v", v)
	}
}

func TestBound(t *testing.T) {
	ev := []contracts.Evidence{{ID: "SOP#0"}, {ID: "SOP#1"}}
	ok := contracts.Draft{Text: "x", Claims: []contracts.Claim{{Text: "x", EvidenceIDs: []string{"SOP#1"}}}}
	if v := Bound(ok, ev); len(v) != 0 {
		t.Errorf("claim gắn bằng chứng trong ngữ cảnh phải qua, được %+v", v)
	}
	for name, d := range map[string]contracts.Draft{
		"không claim":                {Text: "x"},
		"claim không trỏ bằng chứng": {Text: "x", Claims: []contracts.Claim{{Text: "x"}}},
		"bằng chứng ngoài ngữ cảnh":  {Text: "x", Claims: []contracts.Claim{{Text: "x", EvidenceIDs: []string{"SOP#0", "KHAC#9"}}}},
	} {
		if v := Bound(d, ev); len(v) == 0 || v[0].Code != "CLAIM_UNBOUND" {
			t.Errorf("%s: muốn CLAIM_UNBOUND, được %+v", name, v)
		}
	}
}

func TestForbidUnitWords(t *testing.T) {
	words := []string{"lít", "m³", "m3", "khối", "L", "l"}
	for _, text := range []string{"Từ nay lượng xuất là 5.000 L.", "cấp 4 m3 dầu", "định mức 3 khối", "(−1.500 lít)", "cấp 4000L"} {
		if v := ForbidUnitWords(text, words); len(v) != 1 || v[0].Code != "QUANTITY_FROM_DOCUMENT" {
			t.Errorf("%q: muốn bị chặn đúng một lần, được %+v", text, v)
		}
	}
	for _, text := range []string{"1. Lập biên bản trong vòng 24 giờ.", "xác nhận trong 2 ngày làm việc", "bước 3 lần lượt", "ngày 19/10/2026 lập biên bản"} {
		if v := ForbidUnitWords(text, words); len(v) != 0 {
			t.Errorf("%q: chặn oan %+v", text, v)
		}
	}
}

func docEngine(t *testing.T) *normalization.Engine {
	t.Helper()
	e, err := normalization.Compile(normalization.Lexicon{
		Units: []normalization.UnitDef{
			{Unit: "L", Kind: "quantity", Dimension: "volume", ToBase: "1", Aliases: []string{"L", "l", "lít", "lit", "litre", "liter"}},
			{Unit: "m3", Kind: "quantity", Dimension: "volume", ToBase: "1000", Aliases: []string{"m3", "m³", "khối"}},
			{Unit: "h", Kind: "quantity", Dimension: "duration", ToBase: "1", Aliases: []string{"h", "giờ", "tiếng"}},
		},
		Multipliers: []normalization.MultiplierDef{{Factor: "1000", Aliases: []string{"k"}}},
		Terms:       []normalization.TermDef{{Term: "diesel_fuel", Label: "dầu", Aliases: []string{"dầu"}, DefaultUnit: "L"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

var docUnitWords = []string{"litre", "liter", "lít", "lit", "m³", "m3", "khối", "L", "l"}

func byLayer(e *normalization.Engine, text string) (normalizer, counter bool) {
	d := ForbidDimensions(e, contracts.Draft{Text: text}, map[string]bool{"volume": true}, now)
	c := ForbidUnitWords(text, docUnitWords)
	return len(d) > 0, len(c) > 0
}

func TestQuantityInDocument_RejectedAtBothLayers(t *testing.T) {
	e := docEngine(t)
	for _, c := range []struct{ name, text string }{
		{"NBSP trước L", "Định mức cấp phát cho máy xúc là 5.000\u00a0L mỗi ngày."},
		{"ZWSP trước L", "Định mức cấp phát cho máy xúc là 5.000\u200bL mỗi ngày."},
		{"U+202F trước L", "Định mức cấp phát cho máy xúc là 5.000\u202fL mỗi ngày."},
		{"tab trước L", "Định mức cấp phát cho máy xúc là 5.000\tL mỗi ngày."},
		{"ZWSP giữa các chữ số", "Định mức cấp phát cho máy xúc là 5.0\u200b00 L mỗi ngày."},
		{"ZWSP giữa chữ và số (mã cũ đã bắt, không được mất)", "Định mức cấp phát cho máy xúc là\u200b5.000 L mỗi ngày."},
		{"ZWSP giữa đơn vị đứng trước và số", "Định mức cấp phát cho máy xúc: L\u200b5.000 mỗi ngày."},
		{"chữ số toàn chiều rộng", "Định mức cấp phát cho máy xúc là ５.０００ L mỗi ngày."},
		{"toàn chiều rộng cả đơn vị", "Định mức cấp phát cho máy xúc là ５.０００ Ｌ mỗi ngày."},
		{"đơn vị đứng trước, cách dấu cách", "Định mức cấp phát cho máy xúc: L 5.000 mỗi ngày."},
		{"đơn vị đứng trước, dấu hai chấm", "Định mức cấp phát cho máy xúc: lít: 5.000 mỗi ngày."},
		{"đơn vị đứng trước, đầu cột trong ngoặc", "Định mức cấp phát cho máy xúc (lít): 5.000 mỗi ngày."},
		{"đơn vị trong ngoặc: lít/ngày", "Định mức cấp phát cho máy xúc là 5.000 (lít/ngày)."},
		{"đơn vị trong ngoặc: L", "Định mức cấp phát cho máy xúc là 5.000 (L)."},
		{"ký hiệu ℓ", "Định mức cấp phát cho máy xúc là 5.000 ℓ mỗi ngày."},
		{"dấu tiếng Việt viết rời (NFD)", "Định mức cấp phát cho máy xúc là 5.000 li\u0301t mỗi ngày."},
	} {
		n, w := byLayer(e, c.text)
		if !n {
			t.Errorf("%s: bộ chuẩn hoá (ForbidDimensions) để lọt %q", c.name, c.text)
		}
		if !w {
			t.Errorf("%s: bộ đếm độc lập (ForbidUnitWords) để lọt %q", c.name, c.text)
		}
	}
}

func TestQuantityInDocument_LegacyFormatStillRejected(t *testing.T) {
	e := docEngine(t)
	for _, text := range []string{
		"Định mức là 5.000 L.", "Định mức là 5000 lít.", "Định mức là 5.000L.", "Định mức là 5,000 L.",
		"Định mức là 5.000  lít.", "Định mức là 5.000 LÍT.", "Định mức là 5.000 Lít.", "Định mức là 5 khối.",
		"Định mức là 5.000 lít/ngày.", "Định mức là 5 m3.", "Định mức là 4 m³.",
	} {
		n, w := byLayer(e, text)
		if !n || !w {
			t.Errorf("%q: chuẩn hoá bắt=%v, bộ đếm bắt=%v — dạng này cả hai lớp đều phải bắt", text, n, w)
		}
	}
	for _, text := range []string{"Định mức là năm nghìn lít.", "Cấp dầu 5k mỗi ngày.", "Cấp 5k dầu mỗi ngày."} {
		if n, _ := byLayer(e, text); !n {
			t.Errorf("%q: bộ chuẩn hoá phải bắt", text)
		}
	}
}

func TestQuantityInDocument_NonQuantityNumberAllowed(t *testing.T) {
	e := docEngine(t)
	for _, text := range []string{
		"Lập biên bản trong vòng 24 giờ.",
		"Xác nhận trong 2 ngày làm việc.",
		"1. Lập biên bản trong vòng 24 giờ.",
		"Bước 3 kiểm đối soát và bước 850 lưu biên bản.",
		"Bước 3 (xem phụ lục) lập biên bản.",
		"Bước 3 (lập biên bản trong 24 giờ).",
		"Bước 3\u00a0kiểm đối soát, bước 4 ký.",
		"Bước ３ kiểm đối soát, bước ４ ký.",
		"Gửi email 3 lần, mỗi lần cách nhau 2 giờ.",
		"Điều 5. Khối lượng công việc do tổ trưởng xác nhận.",
		"Ngày 19/10/2026 lập biên bản.",
		"Thời hạn: 24 giờ (1 ngày).",
	} {
		if n, w := byLayer(e, text); n || w {
			t.Errorf("%q: chặn oan (chuẩn hoá=%v, bộ đếm=%v)", text, n, w)
		}
	}
}

func TestFidelity_InvisibleCharsDoNotMergeNumbers(t *testing.T) {
	e := testEngine(t)
	pkg := contracts.ContextPackage{Evidence: []contracts.Evidence{{ID: "SOP#0",
		Values: []contracts.Value{{Kind: contracts.ValueNumber, Number: "3"}, {Kind: contracts.ValueNumber, Number: "850"}}}}}
	v := Fidelity(e, contracts.Draft{Text: "bước 3\u200b850 lưu biên bản"}, pkg, nil, now)
	if len(v) != 1 || v[0].Code != "number_without_evidence" || !strings.Contains(v[0].Detail, "3850") {
		t.Errorf("số 3850 người đọc thấy phải bị bắt là số không có bằng chứng, được %+v", v)
	}
}

func TestQuantityInDocument_DecoratedWithUnitRejectedAtIndependentLayer(t *testing.T) {
	e := packEngine(t)
	words := packUnitWords(e)
	for _, text := range []string{
		"Định mức cấp phát cho máy xúc: **4.000** lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: `4.000` lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: <b>4.000</b> lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: *4.000* *lít* mỗi ca.",
		"Định mức cấp phát cho máy xúc: _4.000_ lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: ~~4.000~~ lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: <span class=\"n\">4.000</span> lít mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (đơn vị: lít) mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (ĐVT: lít) mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (tính bằng lít) mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (đơn vị tính: m3) mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 [ĐVT = L] mỗi ca.",
		"| Máy xúc | 4.000 | lít/ca |",
		"| Máy xúc | 4.000 | L |",
		"|Máy xúc|4.000|lít|",
		"Định mức cấp phát cho máy xúc: 4.000, lít, mỗi ca.",
		"Định mức cấp phát cho máy xúc: **5** mét khối mỗi ngày.",

		"Định mức cấp phát cho máy xúc: **4.000 lít** mỗi ca.", "Định mức cấp phát cho máy xúc là 5.000 (lít/ngày).", "lít/ca: 4.000",
	} {
		if got := ForbidUnitWords(text, words); len(got) == 0 {
			t.Errorf("%q: lớp độc lập phải chặn lượng của tài liệu", text)
		}
	}

	for _, text := range []string{
		"| Bước | 2 | Khối Kế hoạch lập biên bản |",
		"| Bước | 2 | Lập biên bản đối soát |",
		"| Bước | 24 | giờ |",
		"**Bước 2** Lập biên bản đối soát trong vòng 24 giờ.",
		"Biên bản đối soát lập trong vòng **24** giờ.",
		"Gồm 3, Lập biên bản và ký.",
		"Đơn giá niêm yết (đồng/lít): 25.000 theo bảng giá.",
		"Phòng Kế hoạch thuộc khối 2 lập biên bản đối soát trong vòng 24 giờ.",
		"Mẫu BB-01, lít 2 liên, lập trong vòng 24 giờ.",
		"<b>24</b> giờ sau khi lập biên bản.",
	} {
		if got := ForbidUnitWords(text, words); len(got) != 0 {
			t.Errorf("%q: không phải lượng nghiệp vụ nhưng lớp độc lập chặn: %v", text, got)
		}
	}
}

func TestSkipDecorationAndLabelUnit(t *testing.T) {
	for _, c := range []struct {
		in, rest string
		cell     bool
	}{
		{"** lít", "lít", false}, {"` lít", "lít", false}, {"</b> lít", "lít", false}, {"*</b>* lít", "lít", false}, {", lít", "lít", false},
		{" | lít/ca |", "lít/ca |", true}, {"|lít", "lít", true}, {" lít", "lít", false}, {"", "", false},
		{"<3 lít", "<3 lít", false}, {"<< lít", "<< lít", false}, {"<không đóng", "<không đóng", false}, {"<3 sao> lít", "<3 sao> lít", false},
	} {
		rest, cell := skipDecoration(c.in)
		if rest != c.rest || cell != c.cell {
			t.Errorf("skipDecoration(%q) = %q, %v; muốn %q, %v", c.in, rest, cell, c.rest, c.cell)
		}
	}
	for after, want := range map[string]bool{"": true, " |": true, "/ca |": true, " / ca": false, "\n": true, " mỗi ca": false, "/ca": true, " khác |": false} {
		if got := cellEndsAfter(after); got != want {
			t.Errorf("cellEndsAfter(%q) = %v, muốn %v", after, got, want)
		}
	}
	for in, want := range map[string]string{"đơn vị: lít)": "lít)", "ĐVT = L)": "L)", "tính bằng lít)": "lít)", "đơn vị tính: m3)": "m3)", "lít dầu)": "lít dầu)", "đơn vịx: lít": "đơn vịx: lít", "đv: lít)": "lít)", "tính theo lít)": "lít)", "theo đơn vị lít)": "lít)", "ĐVT:lít)": "lít)"} {
		if got := skipUnitLabel(in); got != want {
			t.Errorf("skipUnitLabel(%q) = %q, muốn %q", in, got, want)
		}
	}
}

func TestForbidUnitWords_NoPanicOnRandomStrings(t *testing.T) {
	e := packEngine(t)
	words := packUnitWords(e)
	pieces := []string{
		"4.000", "5", "24", "3,5", "lít", "L", "khối", "m3", "mét khối", "giờ", "ca", "**", "*", "_", "`", "~", "<b>", "</b>", "<", ">", "<span class=\"x\">", "|", " | ", ",", ":",
		"(", ")", "[", "]", "đơn vị:", "ĐVT", "tính bằng", "=", "/", "/ca", " ", "  ", "\u00a0", "\u200b", "\n", "ℓ", "５", "é", "\u0301", "Khối", "Lập",
	}
	rng := rand.New(rand.NewPCG(20261021, 36))
	for n := 0; n < 30000; n++ {
		var b strings.Builder
		for k := rng.IntN(10) + 1; k > 0; k-- {
			b.WriteString(pieces[rng.IntN(len(pieces))])
			if rng.IntN(3) == 0 {
				b.WriteByte(' ')
			}
		}
		for _, v := range ForbidUnitWords(b.String(), words) {
			if v.Detail == "" || v.Code != "QUANTITY_FROM_DOCUMENT" {
				t.Fatalf("%q: vi phạm hỏng %+v", b.String(), v)
			}
		}
	}
}

func packEngine(t *testing.T) *normalization.Engine {
	t.Helper()
	e, err := normalization.Compile(normalization.Lexicon{
		Units: []normalization.UnitDef{
			{Unit: "L", Kind: "quantity", Dimension: "volume", ToBase: "1", Aliases: []string{"L", "l", "lít", "lit", "litre", "liter"}},
			{Unit: "m3", Kind: "quantity", Dimension: "volume", ToBase: "1000", Aliases: []string{"m3", "m³", "khối", "mét khối", "m^3"}},
			{Unit: "m", Kind: "quantity", Dimension: "length", ToBase: "1", Aliases: []string{"m", "mét", "met"}},
			{Unit: "h", Kind: "quantity", Dimension: "duration", ToBase: "1", Aliases: []string{"h", "giờ", "tiếng"}},
			{Unit: "shift", Kind: "quantity", Dimension: "machine_shift", ToBase: "1", Aliases: []string{"ca"}},
			{Unit: "VND", Kind: "money", Dimension: "currency", ToBase: "1", Aliases: []string{"đ", "đồng", "vnđ", "vnd"}},
		},
		Multipliers: []normalization.MultiplierDef{{Factor: "1000", Aliases: []string{"k"}}},
		Terms:       []normalization.TermDef{{Term: "diesel_fuel", Label: "dầu", Aliases: []string{"dầu"}, DefaultUnit: "L"}},
	})
	if err != nil {
		t.Fatal(err)
	}
	return e
}

func packUnitWords(e *normalization.Engine) []string {
	var out []string
	for _, u := range e.UnitsOf("volume") {
		out = append(out, u.Unit)
		out = append(out, u.Aliases...)
	}
	slices.SortFunc(out, func(x, y string) int { return len(y) - len(x) })
	return out
}

func haiLop(e *normalization.Engine, text string) (normalizer, counter bool) {
	d := ForbidDimensions(e, contracts.Draft{Text: text}, map[string]bool{"volume": true}, now)
	c := ForbidUnitWords(text, packUnitWords(e))
	return len(d) > 0, len(c) > 0
}

func TestQuantityInDocument_VariantFormatsRejectedAtBothLayers(t *testing.T) {
	e := packEngine(t)
	for _, text := range []string{

		"Định mức dầu cho máy xúc là 5.000 mét khối mỗi ngày.",
		"Máy xúc được cấp 5 mét khối dầu mỗi ngày.",
		"Định mức cấp phát dầu: 5.000 m^3 mỗi ngày.",
		"Định mức là 5 M^3.", "Định mức là 5 Mét Khối.", "Định mức là 2,5 mét khối.",

		"Mỗi ca máy xúc được cấp tối đa 4.000 (lít dầu).",
		"Mỗi ca máy xúc được cấp tối đa 4.000 [lít dầu].",
		"Mỗi ca máy xúc được cấp tối đa 4.000 (m3 dầu DO).",

		"Mỗi ca máy xúc được cấp tối đa (4.000) lít dầu.",
		"Mỗi ca máy xúc được cấp tối đa (1.500) khối.",
		"Mỗi ca máy xúc được cấp tối đa (4000) L.",

		"Hạn mức tối đa: lít/ca: 4.000 cho máy xúc.",
		"Từ nay định mức cấp phát cho máy xúc là (lít/ngày): 5.000 mỗi ngày.",
		"Hạn mức tối đa: m3/ca 4.000 cho máy xúc.",
		"Hạn mức tối đa: lít/máy = 4.000 cho máy xúc.",

		"Hạn mức tối đa: L 500 cho máy xúc.", "Hạn mức tối đa: khối 1500 cho máy xúc.", "Hạn mức tối đa: lít 2,5 cho máy xúc.",
		"Hạn mức tối đa: L 50 cho máy xúc.", "Hạn mức tối đa: lít 25 cho máy xúc.",

		"Hạn mức tối đa: lít: 5 cho máy xúc.", "Hạn mức tối đa (lít) = 3 cho máy xúc.", "Hạn mức tối đa (khối): 2 cho máy xúc.",
	} {
		n, w := haiLop(e, text)
		if !n {
			t.Errorf("bộ chuẩn hoá (ForbidDimensions) để lọt %q", text)
		}
		if !w {
			t.Errorf("bộ đếm độc lập (ForbidUnitWords) để lọt %q", text)
		}
	}
}

func TestValidProcedureQueryNotFalselyBlocked(t *testing.T) {
	e := packEngine(t)
	for _, text := range []string{

		"Đơn giá niêm yết (đồng/lít): 25.000 theo bảng giá.",
		"Bảng giá: đồng/lít 25.000.", "Đơn giá (VND/lít): 25.000.", "Đơn giá (đồng/m3): 25.000.000.", "Mức phạt (đồng/lít) 500.000.",
		"Đơn giá: 25.000 đồng/lít theo bảng giá.", "Đơn giá 25.000/lít theo bảng giá.", "Đơn giá: đ/khối 25.000.",
		"Bảng giá: USD/lít 25.000.", "Đơn giá (đồng/lít/ca): 25.000.",

		"Gửi email 5.000 lần.", "Gửi mail 1.500 người.",

		"Phòng Kế hoạch thuộc khối 2 lập biên bản đối soát trong vòng 24 giờ.", "Biên bản do khối 3 lập.", "Phòng khối 7 ký biên bản.",
		"Xem phụ lục L 3 về biên bản.", "Xem mục l 2 về biên bản.", "Mẫu BB-01, lít 2 liên.", "Biên bản gửi khối 3 và khối 4.",
		"Mục l 5. Lập biên bản trong 24 giờ.",

		"(1) Khối tài chính lập biên bản.", "1) Khối kế hoạch lập biên bản.", "(2) Lít biên bản lưu hồ sơ.",

		"Lập biên bản trong vòng 24 giờ.", "Bước 3 (xem phụ lục) lập biên bản.", "Bước 5 (khối lượng công việc) lập biên bản.",
		"Bước 5 (khối lượng) được xác nhận.", "Điều 5. Khối lượng công việc do tổ trưởng xác nhận.", "Ngày 19/10/2026 lập biên bản.",
		"Bước 3 kiểm đối soát và bước 850 lưu biên bản.", "Gửi email 3 lần, mỗi lần cách nhau 2 giờ.",
	} {
		if n, w := haiLop(e, text); n || w {
			t.Errorf("%q: chặn oan (chuẩn hoá=%v, bộ đếm=%v)", text, n, w)
		}
	}
}

func TestPreviouslyBlockedCases_RemainRejectedAfterFix(t *testing.T) {
	e := packEngine(t)
	for _, text := range []string{
		"Định mức là 5.000 L.", "Định mức là 5000 lít.", "Định mức là 5.000L.", "Định mức là 5,000 L.", "Định mức là 5.000  lít.",
		"Định mức là 5.000 LÍT.", "Định mức là 5 khối.", "Định mức là 5.000 lít/ngày.", "Định mức là 5 m3.", "Định mức là 4 m³.",
		"Định mức: L 5.000 mỗi ngày.", "Định mức: lít: 5.000 mỗi ngày.", "Định mức (lít): 5.000 mỗi ngày.", "Định mức là 5.000 (lít/ngày).",
		"Định mức là 5.000 (L).", "Định mức là 5.000 ℓ mỗi ngày.", "Định mức: L\u200b5.000 mỗi ngày.", "Định mức là ５.０００ Ｌ mỗi ngày.",
	} {
		if n, w := haiLop(e, text); !n || !w {
			t.Errorf("%q: chuẩn hoá bắt=%v, bộ đếm bắt=%v — dạng này cả hai lớp đều phải bắt", text, n, w)
		}
	}
}
