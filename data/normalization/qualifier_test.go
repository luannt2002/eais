package normalization

import (
	"math/rand/v2"
	"strings"
	"testing"
)

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return 0
}

func TestPeriodQualifier(t *testing.T) {
	type q = Qualifier
	for _, c := range []struct {
		in   string
		num  string
		want *q
	}{
		{"EX-03 tuần 43 được cấp", "43", &q{QualifierWeek, 43, "tuần 43", [2]int{6, 12}}},
		{"Tuần 43 EX-03", "43", &q{QualifierWeek, 43, "Tuần 43", [2]int{0, 6}}},
		{"quý 3", "3", &q{QualifierQuarter, 3, "quý 3", [2]int{0, 4}}},
		{"năm 2025", "2025", &q{QualifierYear, 2025, "năm 2025", [2]int{0, 4}}},
		{"ngày 12", "12", &q{QualifierDay, 12, "ngày 12", [2]int{0, 5}}},
		{"mồng 5", "5", &q{QualifierDay, 5, "mồng 5", [2]int{0, 6}}},
		{"hôm 15", "15", &q{QualifierDay, 15, "hôm 15", [2]int{0, 4}}},
		{"mùng 5", "5", &q{QualifierDay, 5, "mùng 5", [2]int{0, 5}}},
		{"tháng 13", "13", &q{QualifierMonth, 13, "tháng 13", [2]int{0, 6}}},
		{"7 ngày qua", "7", &q{QualifierSpan, 7, "7 ngày", [2]int{2, 7}}},
		{"2 tuần trước", "2", &q{QualifierSpan, 2, "2 tuần", [2]int{2, 8}}},
		{"3 tháng gần đây", "3", &q{QualifierSpan, 3, "3 tháng", [2]int{2, 8}}},
		{"2 quý qua", "2", &q{QualifierSpan, 2, "2 quý", [2]int{2, 6}}},
		{"3 năm qua", "3", &q{QualifierSpan, 3, "3 năm", [2]int{2, 6}}},
		{"15 tháng 9", "15", &q{QualifierDay, 15, "15 tháng 9", [2]int{3, 9}}},
		{"hôm 15 tháng 9", "15", &q{QualifierDay, 15, "hôm 15", [2]int{0, 4}}},
		{"tuan 41", "41", &q{QualifierWeek, 41, "tuan 41", [2]int{0, 4}}},
		{"mỗi ngày 3 chuyến", "3", nil},
		{"hàng tuần 2 lần", "2", nil},
		{"mỗi 2 ngày", "2", nil},
		{"cứ 2 ngày một lần", "2", nil},
		{"phiếu 912 tháng 9", "912", nil},
		{"2 ngày 15/09", "2", nil},
		{"ca 2", "2", nil},
		{"3.850 L", "3.850", nil},
		{"năm 12345", "12345", nil},
		{"tuần 1.5", "1.5", nil},
		{"ngày 2,5 tấn", "2,5", nil},
		{"3850 tuần này", "3850", nil},
		{"3850 tháng 9", "3850", nil},
		{"EX-03", "03", nil},
	} {
		start := indexOf(c.in, c.num)
		got, ok := PeriodQualifier(c.in, start, start+len(c.num))
		if (c.want == nil) == ok || (ok && got != *c.want) {
			t.Errorf("PeriodQualifier(%q, %q) = %+v, %v; muốn %+v", c.in, c.num, got, ok, c.want)
		}
	}
}

func TestLabelContext(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in, num string
		want    bool
	}{
		{"theo phiếu số 912", "912", true}, {"ca 2", "2", true}, {"Đội 3 báo", "3", true}, {"xe số 7", "7", true}, {"khối 2", "2", true}, {"L 5", "5", true},
		{"lô 7", "7", true}, {"mỗi ngày 3 bể", "3", true}, {"hàng tuần 2 bể", "2", true}, {"đổ 3-4 chuyến", "3", true}, {"đổ 3–4 chuyến", "3", true}, {"đổ 3-4 lần 4000", "4000", false}, {"cho 2 máy", "2", true}, {"đổ 3 lần", "3", true}, {"mỗi ngày 3-4 chuyến", "3", true}, {"mỗi ngày 3-4 chuyến", "4", true},
		{"mỗi ngày 10-12 xe tải", "10", true}, {"hàng tuần 2 lần", "2", true}, {"trong 2 phút", "2", true}, {"1 xe", "1", true},
		{"được cấp 3850", "3850", false}, {"nhận 4000", "4000", false}, {"3850 L 19 tháng 10", "19", false}, {"3-4 chuyến 4000", "4000", false},
		{"EX-03 hôm nay 3850", "3850", false}, {"3850", "3850", false}, {"tuần 43", "43", false}, {"năm 2025", "2025", false},
	} {
		start := indexOf(c.in, c.num)
		if c.in == "mỗi ngày 3-4 chuyến" && c.num == "4" {
			start = indexOf(c.in, "-4") + 1
		}
		if got := e.LabelContext(c.in, start, start+len(c.num)); got != c.want {
			t.Errorf("LabelContext(%q, %q) = %v, muốn %v", c.in, c.num, got, c.want)
		}
	}
}

func TestDashDateAt(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in   string
		want string
		n    int
	}{
		{"EX-03 19-10 được cấp", "19-10", 2},
		{"EX-03 19-10-26 được cấp", "19-10-26", 3},
		{"EX-03 19–10 được cấp", "19–10", 2},
		{"được cấp 3850 L 19-10", "19-10", 2},
		{"EX-03 19-10-2026", "", 0},
		{"chạy 10-12 giờ", "", 0},
		{"mỗi ngày 10-12 xe tải", "", 0},
		{"EX-03 40-10", "", 0},
		{"EX-03 19-10-5", "", 0},
		{"được cấp 5", "", 0},
		{"EX-03 19-10-2026-1", "", 0},
		{"EX-03 19-13", "", 0},
		{"TK-01-02-03", "", 0},
		{"3800-3900", "", 0},
	} {
		in := e.Normalize(c.in, Options{Now: now})
		var got string
		var n int
		for i := range in.Spans {
			if text, k := e.DashDateAt(in.Raw, in.Spans, i); k > 0 {
				got, n = text, k
				break
			}
		}
		if got != c.want || n != c.n {
			t.Errorf("%q: DashDateAt = %q (%d span), muốn %q (%d span); spans: %s", c.in, got, n, c.want, c.n, dump(in.Spans))
		}
	}
}

func TestPeriodWordBefore(t *testing.T) {
	for _, c := range []struct {
		raw  string
		at   int
		want string
	}{
		{"EX-03 ngày 13/10 cấp", len("EX-03 ngày "), "ngày"},
		{"hôm 15/9", len("hôm "), "hôm"},
		{"tuần  43", len("tuần  "), ""},
		{"tuần 15/9", len("tuần "), ""},
		{"mồng 5/10", len("mồng "), "mồng"},
		{"EX-03 13/10", len("EX-03 "), ""},
		{"phiếu 13/10", len("phiếu "), ""},
		{"ngày, 13/10", len("ngày, "), ""},
		{"13/10", 0, ""},
	} {
		ws, we, ok := PeriodWordBefore(c.raw, c.at)
		got := ""
		if ok {
			got = c.raw[ws:we]
		}
		if got != c.want {
			t.Errorf("PeriodWordBefore(%q, %d) = %q, muốn %q", c.raw, c.at, got, c.want)
		}
	}
}

func TestQualifierAndDashDateNoPanicOnFuzz(t *testing.T) {
	e := mustEngine(t)
	pieces := []string{
		"ngày", "Ngày", "hôm", "mùng", "tuần", "tháng", "quý", "năm", "qua", "trước", "này", "mỗi", "hàng", "cứ", "phiếu", "số", "ca", "đội", "khối", "L", "lít", "máy", "lần",
		"chuyến", "xe", "0", "1", "5", "10", "12", "19", "31", "32", "999", "2025", "12345", "3.850", "3,5", "19.10", "-", "–", "/", ".", ",", ":", "(", ")", " ", "  ",
		"\u00a0", "\u200b", "\n", "EX-03", "TK-", "k", "ℓ", "５", "é", "\u0301",
	}
	rng := rand.New(rand.NewPCG(20261021, 35))
	for n := 0; n < 30000; n++ {
		var b strings.Builder
		for k := rng.IntN(10) + 1; k > 0; k-- {
			b.WriteString(pieces[rng.IntN(len(pieces))])
			if rng.IntN(3) == 0 {
				b.WriteByte(' ')
			}
		}
		in := e.Normalize(b.String(), Options{Now: now})
		for i, sp := range in.Spans {
			if q, ok := PeriodQualifier(in.Raw, sp.Start, sp.End); ok {
				if q.Raw == "" || !strings.Contains(in.Raw, q.Raw) || q.Word[0] < 0 || q.Word[1] > len(in.Raw) || q.Word[0] >= q.Word[1] {
					t.Fatalf("%q: mốc %+v không nằm trong chuỗi", in.Raw, q)
				}
			}
			e.LabelContext(in.Raw, sp.Start, sp.End)
			if text, k := e.DashDateAt(in.Raw, in.Spans, i); k > 0 && (text == "" || !strings.Contains(in.Raw, text) || i+k > len(in.Spans)) {
				t.Fatalf("%q: DashDateAt = %q (%d span) không khớp chuỗi", in.Raw, text, k)
			}
		}
		PeriodQualifier(in.Raw, -1, 2)
		PeriodQualifier(in.Raw, 0, len(in.Raw)+5)
		e.LabelContext(in.Raw, len(in.Raw), len(in.Raw))
	}
}
