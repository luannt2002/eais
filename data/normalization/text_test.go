package normalization

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"golang.org/x/text/unicode/norm"
)

func quantities(in contracts.NormalizedInput) []contracts.Span {
	return in.SpansOf(contracts.ValueQuantity)
}

func TestConfusableCharsFoldedToCanonical(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"cấp 5.000 L", "cấp 5.000\u00a0L", "cấp 5.000\u200bL", "cấp 5.000\u202fL", "cấp 5.000\tL", "cấp 5.000  L",
		"cấp 5.000\u00a0\u00a0L", "cấp 5.000\u3000L", "cấp ５.０００ L", "cấp ５.０００ Ｌ", "cấp ５０００ lít", "cấp 5.0\u200b00 L",
		"cấp 5.000 ℓ", "cấp 5.000ℓ", "cấp ５.０００ ℓ", "cấp 5\u00ad.000 L", "cấp\u200b5.000 L",
	} {
		got := e.Normalize(in, Options{Now: now})
		q := quantities(got)
		if len(q) != 1 || q[0].Value.Number != "5000" || q[0].Value.Unit != "L" {
			t.Errorf("%q: muốn đúng một lượng 5000 L, được:\n%s", in, dump(got.Spans))
			continue
		}
		for _, sp := range got.Spans {
			if got.Raw[sp.Start:sp.End] != sp.Raw {
				t.Errorf("%q: span %q lệch vị trí trong Raw %q: [%d,%d)", in, sp.Raw, got.Raw, sp.Start, sp.End)
			}
		}
	}
}

func TestInvisibleCharsDoNotSplitNumbers(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"bước 3\u200b850", []string{"3850"}},
		{"bước 3\u2060850", []string{"3850"}},
		{"bước 3 850", []string{"3", "850"}},
	} {
		var got []string
		for _, sp := range e.Normalize(c.in, Options{Now: now}).SpansOf(contracts.ValueNumber) {
			got = append(got, sp.Value.Number)
		}
		if len(got) != len(c.want) || (len(got) > 0 && got[0] != c.want[0]) || (len(got) > 1 && got[1] != c.want[1]) {
			t.Errorf("%q: số = %v, muốn %v", c.in, got, c.want)
		}
	}
}

func TestLayoutReadsUnitBeforeAndInBrackets(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"L 5.000", "lít: 5.000", "Lít: 5.000", "(lít): 5.000", "định mức (lít) = 5.000", "5.000 (L)", "5.000 (lít/ngày)",
		"5.000 [L]", "5.000 ( L )", "5.000\u00a0(lít/ngày)", "L ５.０００", "L\u200b5.000",
	} {
		on := quantities(e.Normalize(in, Options{Now: now, Layout: true}))
		if len(on) != 1 || on[0].Value.Number != "5000" || on[0].Value.Unit != "L" {
			t.Errorf("Layout bật, %q: muốn đúng một lượng 5000 L, được %+v", in, on)
		}
		if off := quantities(e.Normalize(in, Options{Now: now})); len(off) != 0 {
			t.Errorf("Layout tắt, %q: không được có lượng, được %+v", in, off)
		}
	}

	q := quantities(e.Normalize("lít 7 giờ", Options{Now: now, Layout: true}))
	if len(q) != 1 || q[0].Value.Unit != "h" || q[0].Value.Number != "7" {
		t.Errorf("\"lít 7 giờ\": muốn đúng một lượng 7 h, được %+v", q)
	}
	if q := quantities(e.Normalize("EX-03 bao nhiêu lít 7 ngày qua", Options{Now: now})); len(q) != 0 {
		t.Errorf("câu hỏi (Layout tắt) bị đọc nhầm \"lít 7\" thành lượng: %+v", q)
	}
}

func TestLayoutIgnoresNonQuantityNumbers(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"Bước 3 (xem phụ lục)", "Bước 5 (khối lượng công việc)", "Bước 5 (khối lượng) được xác nhận", "gửi email 3 lần",
		"Mục l. Lập biên bản trong 24 giờ", "khối lượng 3 hạng mục", "Tầng 3 (lập biên bản)",
	} {
		for _, sp := range quantities(e.Normalize(in, Options{Now: now, Layout: true})) {
			if sp.Value.Unit == "L" || sp.Value.Unit == "m3" {
				t.Errorf("%q: đọc nhầm lượng thể tích %s %s (rule %s)", in, sp.Value.Number, sp.Value.Unit, sp.Rule)
			}
		}
	}
}

func TestLayoutNumberWithOwnUnitNotBoundToPrevUnit(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{"lít 5.000 giờ", "L 500 giờ", "lít: 5.000 giờ", "(lít): 1.500 giờ"} {
		q := quantities(e.Normalize(in, Options{Now: now, Layout: true}))
		if len(q) != 1 || q[0].Value.Unit != "h" {
			t.Errorf("%q: muốn đúng một lượng thuộc giờ, được %+v", in, q)
		}
	}
}

func TestMultiplierWithMultipleSpaces(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{"5k lít", "5 k lít", "5  k lít", "5\u200bk lít", "5\u00a0\u00a0k lít", "5 \u200b k lít", "5 k  lít", "5k\u200blít"} {
		q := quantities(e.Normalize("cấp "+in, Options{Now: now}))
		if len(q) != 1 || q[0].Value.Number != "5000" || q[0].Value.Unit != "L" {
			t.Errorf("%q: muốn đúng một lượng 5000 L, được %+v", in, q)
		}
	}
	for _, in := range []string{"cấp 5  kg", "cấp 5 khối"} {
		for _, sp := range quantities(e.Normalize(in, Options{Now: now})) {
			if sp.Value.Number == "5000" {
				t.Errorf("%q: đọc nhầm \"k\" của từ khác thành hậu tố nhân: %+v", in, sp)
			}
		}
	}
}

func TestStandaloneScaleWord(t *testing.T) {
	e, err := Compile(Lexicon{})
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range []string{"tỷ lệ pha 1:1", "tỉ lệ trộn", "bọt li ti", "ti le tron", "chiếm 87 phần trăm", "87 phan tram"} {
		for _, sp := range e.Normalize(s, Options{}).Spans {
			if sp.Value.Number == "1000000000" || sp.Value.Number == "100" {
				t.Errorf("%q: từ chỉ hàng một mình thành số %s", s, sp.Raw)
			}
		}
	}
	for s, want := range map[string]string{"hai tỷ đồng": "2000000000", "nghìn rưỡi": "1500", "ba triệu": "3000000", "hai trăm": "200"} {
		got := ""
		for _, sp := range e.Normalize(s, Options{}).Spans {
			if sp.Value.Number != "" {
				got = sp.Value.Number
			}
		}
		if got != want {
			t.Errorf("%q: muốn số %s, được %q", s, want, got)
		}
	}
}

func TestRawMatchesNormalizeOutput(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct{ in, want string }{
		{"ｓｋ－ａｂｃ１２３", "sk-abc123"},
		{"Bearer\u2028abcdefghij0123456789", "Bearer abcdefghij0123456789"},
		{"Bearer\u3000x", "Bearer x"},
		{"a\u00a0b", "a b"},
		{"sk-0123456789\u200b0123456789", "sk-01234567890123456789"},
		{"5ℓ", "5l"},
		{"Tie\u0302\u0301ng Vie\u0323\u0302t", "Tiếng Việt"},
		{"chữ thường 4 lít", "chữ thường 4 lít"},
	} {
		if got := Raw(c.in); got != c.want {
			t.Errorf("Raw(%q) = %q, muốn %q", c.in, got, c.want)
		}
		if got := e.Normalize(c.in, Options{}).Raw; got != Raw(c.in) {
			t.Errorf("Normalize(%q).Raw = %q, Raw = %q: hai nơi gấp lệch nhau", c.in, got, Raw(c.in))
		}
	}
}

func TestFoldAndHasDiacriticHandleNFDInput(t *testing.T) {
	nfd := norm.NFD.String("Tiếng Việt đĐ hoá")
	if got := Fold(nfd); got != "tieng viet dd hoa" {
		t.Fatalf("Fold(NFD) = %q; muốn %q", got, "tieng viet dd hoa")
	}
	if !HasDiacritic(norm.NFD.String("a\u0301")) {
		t.Fatal("HasDiacritic(NFD 'á') phải trả true")
	}
	if HasDiacritic("hello 123") {
		t.Fatal("HasDiacritic('hello 123') phải trả false")
	}
}
