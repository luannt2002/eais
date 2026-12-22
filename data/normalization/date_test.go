package normalization

import (
	"math/rand/v2"
	"slices"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func dateSpans(in contracts.NormalizedInput) (raws, values []string) {
	for _, sp := range in.SpansOf(contracts.ValueDate, contracts.ValuePeriod) {
		raws, values = append(raws, sp.Raw), append(values, sp.Value.Text)
	}
	return raws, values
}

func TestInvalidDatesRecorded(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"31/2", []string{"31/2"}},
		{"EX-03 ngày 31/02 được cấp bao nhiêu", []string{"31/02"}},
		{"ngày 32/10", []string{"32/10"}},
		{"ngày 0/10", []string{"0/10"}},
		{"ngày 15/13", []string{"15/13"}},
		{"ngày 31/04/2026", []string{"31/04/2026"}},
		{"ngày 29/02/2026", []string{"29/02/2026"}},
		{"ngày 31-04-2026", []string{"31-04-2026"}},
		{"ngày 2026-02-30", []string{"2026-02-30"}},
		{"ngày 2026-13-01", []string{"2026-13-01"}},
		{"ngày 32/10/2026", []string{"32/10/2026"}},
		{"ngày 31/09/26", []string{"31/09/26"}},
		{"từ 31/02 đến 05/03", []string{"31/02"}},
		{"ngày 31/02 và 30/02", []string{"31/02", "30/02"}},
		{"hôm nay và ngày 31/02", []string{"31/02"}},
	} {
		got := e.Normalize(c.in, Options{Now: now}).InvalidDates
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: InvalidDates = %q, muốn %q", c.in, got, c.want)
		}
	}
}

func TestValidDatesAndNumbersNotFlaggedInvalid(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"16/9", "16/09/2026", "16-9-2026", "2025-11-28", "31/12/2026", "1/1/2026", "28/2",
		"29/02/2028", "29/02/2024",
		"hôm nay", "tháng 9", "tháng 9/2026",
		"205/55R16", "205 55 r16",
		"18-20 lít", "4.000 L", "máy 03 hôm nay", "3.850L", "dầu 4k",
		"100/10", "02/2026", "1.5/2", "31/02R", "dầu 15/13b", "TK-01-02-03", "mã 10-20-30",
	} {
		if got := e.Normalize(in, Options{Now: now}).InvalidDates; len(got) != 0 {
			t.Errorf("%q: không phải ngày hỏng nhưng InvalidDates = %q", in, got)
		}
	}
}

func TestInvalidDateDoesNotMutateSpans(t *testing.T) {
	e := mustEngine(t)
	got := e.Normalize("ngày 31/02", Options{Now: now})
	if len(got.SpansOf(contracts.ValueDate, contracts.ValuePeriod)) != 0 {
		t.Errorf("ngày hỏng không được sinh span ngày: %s", dump(got.Spans))
	}
	if n := len(got.SpansOf(contracts.ValueNumber)); n != 2 {
		t.Errorf("31 và 02 vẫn là hai số trần như trước, được %d số: %s", n, dump(got.Spans))
	}
	if len(got.Ambiguities) != 0 {
		t.Errorf("ngày hỏng không phải viết tắt mơ hồ: %+v", got.Ambiguities)
	}
}

func TestTwoDigitYearAndDotDashDates(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct{ in, raw, want string }{
		{"19/10/26", "19/10/26", "2026-10-19"},
		{"16/9/26", "16/9/26", "2026-09-16"},
		{"cấp ngày 16/09/26 là", "16/09/26", "2026-09-16"},
		{"19.10.26", "19.10.26", "2026-10-19"},
		{"19.10.2026", "19.10.2026", "2026-10-19"},
		{"1.2.26", "1.2.26", "2026-02-01"},
		{"ngày 19.10", "19.10", "2026-10-19"},
		{"ngày 19-10", "19-10", "2026-10-19"},
		{"ngày 19-10-26", "19-10-26", "2026-10-19"},
		{"ngày 19 / 10", "19 / 10", "2026-10-19"},
		{"ngày 19/ 10", "19/ 10", "2026-10-19"},
		{"Ngày 19.10.26", "19.10.26", "2026-10-19"},
		{"ngày 25.12", "25.12", "2025-12-25"},
		{"ngày 19/10", "19/10", "2026-10-19"},
		{"ngày 19-10-2026", "19-10-2026", "2026-10-19"},
		{"2025-11-28", "2025-11-28", "2025-11-28"},
	} {
		got := e.Normalize(c.in, Options{Now: now})
		raws, values := dateSpans(got)
		if !slices.Equal(raws, []string{c.raw}) || !slices.Equal(values, []string{c.want}) || len(got.InvalidDates) != 0 {
			t.Errorf("%q: span ngày = %q → %q, ngày hỏng = %q; muốn %q → %q và không có ngày hỏng", c.in, raws, values, got.InvalidDates, c.raw, c.want)
		}
	}
}

func TestExtendedDateRequiresLeadingDayWord(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"19.10", "19-10", "31.02", "31-02", "cấp 19.10 lít", "chạy 10-12 giờ", "TK-01-02-03", "mã 10-12-20", "mã 10-20-30", "18-20 lít",
		"19/10-26", "1.602.000đ", "3.850.000", "ngày 3.850 L",
	} {
		got := e.Normalize(in, Options{Now: now})
		if raws, _ := dateSpans(got); len(raws) != 0 || len(got.InvalidDates) != 0 {
			t.Errorf("%q: không phải ngày nhưng span ngày = %q, ngày hỏng = %q", in, raws, got.InvalidDates)
		}
	}
}

func TestInvalidDotDashDatesRecorded(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"ngày 31.02", []string{"31.02"}},
		{"ngày 31-02", []string{"31-02"}},
		{"ngày 31 / 02", []string{"31 / 02"}},
		{"ngày 31.02.2026", []string{"31.02.2026"}},
		{"ngày 31/02/26", []string{"31/02/26"}},
		{"ngày 31.02.26", []string{"31.02.26"}},
		{"ngày 31/09/26", []string{"31/09/26"}},
		{"ngày 29.02.2026", []string{"29.02.2026"}},
		{"ngày 32.10", []string{"32.10"}},
		{"ngày 31-02-26", []string{"31-02-26"}},
		{"2026-13-01", []string{"2026-13-01"}},
		{"32/10/2026", []string{"32/10/2026"}},
		{"ngày 16/9/26", nil},
	} {
		got := e.Normalize(c.in, Options{Now: now}).InvalidDates
		if !slices.Equal(got, c.want) {
			t.Errorf("%q: InvalidDates = %q, muốn %q", c.in, got, c.want)
		}
	}
}

func TestNonDateNumberGroupsNotFlaggedInvalid(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"24/24", "60/40", "12/34", "30/60", "45/50", "99/99", "12/34/56", "24/24/24", "1/2/3", "3/4/5", "chạy 24/24 được cấp",
		"tỷ lệ 60/40", "(30/60)", "theo hợp đồng 12/34/56", "hợp đồng 1/2/3 được cấp", "100/10", "02/2026", "205/55",
	} {
		got := e.Normalize(in, Options{Now: now})
		if raws, _ := dateSpans(got); len(got.InvalidDates) != 0 || len(raws) != 0 {
			t.Errorf("%q: không phải ngày nhưng ngày hỏng = %q, span ngày = %q", in, got.InvalidDates, raws)
		}
	}
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"31/2", []string{"31/2"}},
		{"31/04", []string{"31/04"}},
		{"ngày 24/24", []string{"24/24"}},
		{"ngày 12/34/56", []string{"12/34/56"}},
		{"ngày 60/40", []string{"60/40"}},
	} {
		if got := e.Normalize(c.in, Options{Now: now}).InvalidDates; !slices.Equal(got, c.want) {
			t.Errorf("%q: InvalidDates = %q, muốn %q", c.in, got, c.want)
		}
	}
}

func TestDigitsAfterCodeNotParsedAsDate(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"PX-12/10", "phiếu PX-12/10 của máy", "BB-24/50", "theo biên bản BB-24/50", "TK-19/10", "tk-12/10", "A/12/10", "hợp đồng 1/2/3",
		"BB.24/50", "PX_12/10",
	} {
		got := e.Normalize(in, Options{Now: now})
		if raws, _ := dateSpans(got); len(raws) != 0 || len(got.InvalidDates) != 0 {
			t.Errorf("%q: không phải ngày nhưng span ngày = %q, ngày hỏng = %q", in, raws, got.InvalidDates)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"máy 03 12/10", "2026-10-12"}, {"phiếu (12/10)", "2026-10-12"}, {"phiếu: 12/10", "2026-10-12"}, {"PX 12/10", "2026-10-12"},
	} {
		if _, values := dateSpans(e.Normalize(c.in, Options{Now: now})); !slices.Equal(values, []string{c.want}) {
			t.Errorf("%q: span ngày = %q, muốn %q", c.in, values, c.want)
		}
	}
}

func TestDailyRateNotParsedAsSpecificDate(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"mỗi ngày 3-4 chuyến", "mỗi ngày 10-12 xe tải", "mỗi ngày 2.5 chuyến", "hàng ngày 3-4 chuyến", "một ngày 3-4 chuyến", "từng ngày 3-4 chuyến",
		"mọi ngày 3-4 chuyến", "cứ ngày 3-4 chuyến", "Mỗi ngày 3-4 chuyến", "moi ngay 3-4 chuyen",
	} {
		got := e.Normalize(in, Options{Now: now})
		if raws, _ := dateSpans(got); len(raws) != 0 || len(got.InvalidDates) != 0 {
			t.Errorf("%q: là tốc độ nhưng span ngày = %q, ngày hỏng = %q", in, raws, got.InvalidDates)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"ngày 3-4", "2026-04-03"}, {"ngày 15-09", "2026-09-15"}, {"ngày 15.09", "2026-09-15"}, {"hôm qua ngày 15-09", "2026-09-15"},
		{"EX-03 ngày 3-4 chuyến", "2026-04-03"},
	} {
		_, values := dateSpans(e.Normalize(c.in, Options{Now: now}))
		if !slices.Contains(values, c.want) {
			t.Errorf("%q: span ngày = %q, muốn có %q", c.in, values, c.want)
		}
	}
}

func TestSwappedOrOutOfRangeDatesFlaggedInvalid(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"EX-03 10/19", []string{"10/19"}},
		{"EX-03 10/19/26", []string{"10/19/26"}},
		{"EX-03 11/30", []string{"11/30"}},
		{"EX-03 1/13", []string{"1/13"}},
		{"EX-03 12/31", []string{"12/31"}},
		{"EX-03 32/10", []string{"32/10"}},
		{"EX-03 35/10", []string{"35/10"}},
		{"EX-03 39/12", []string{"39/12"}},
		{"EX-03 hôm qua 10/19", []string{"10/19"}},
		{"31/2", []string{"31/2"}},
	} {
		if got := e.Normalize(c.in, Options{Now: now}).InvalidDates; !slices.Equal(got, c.want) {
			t.Errorf("%q: InvalidDates = %q, muốn %q", c.in, got, c.want)
		}
	}
	for _, in := range []string{
		"24/24", "60/40", "12/34", "30/60", "45/50", "99/99", "19/13", "24/32", "40/10", "45/12", "12/32", "1/32", "100/10", "12/34/56",
		"chạy 24/24", "Phiếu 12/34", "tỷ lệ 60/40", "10/12", "19/10", "24/7", "12/12",
	} {
		if got := e.Normalize(in, Options{Now: now}).InvalidDates; len(got) != 0 {
			t.Errorf("%q: không phải ngày hỏng nhưng InvalidDates = %q", in, got)
		}
	}
}

func TestDateLikeTruthTable(t *testing.T) {
	for _, c := range []struct {
		d, m, yd int
		ctx      bool
		want     bool
		note     string
	}{
		{31, 2, 0, false, true, "sai vì lịch"},
		{1, 12, 0, false, true, "hợp lệ trong khoảng"},
		{10, 19, 0, false, true, "đảo vế: ngày 1–12, tháng 13–31"},
		{12, 31, 0, false, true, "đảo vế, biên trên"},
		{1, 13, 0, false, true, "đảo vế, biên dưới"},
		{13, 19, 0, false, false, "ngày > 12 nên không đảo vế được"},
		{12, 32, 0, false, false, "phần sau > 31"},
		{32, 10, 0, false, true, "ngày lố một chút"},
		{39, 12, 0, false, true, "ngày lố, biên trên"},
		{40, 10, 0, false, false, "lố quá xa"},
		{31, 13, 0, false, false, "19/13-kiểu: tháng 13 không có chữ ngày"},
		{19, 13, 0, true, true, "có chữ ngày thì lỏng hơn"},
		{24, 24, 0, false, false, "tỉ lệ"},
		{24, 24, 0, true, true, "có chữ ngày thì lỏng hơn"},
		{15, 13, 4, false, true, "năm bốn chữ số"},
		{60, 40, 0, false, false, "tỉ lệ"},
		{100, 10, 0, false, false, "ba chữ số"},
	} {
		if got := dateLike(c.d, c.m, c.yd, c.ctx); got != c.want {
			t.Errorf("dateLike(%d, %d, %d, %v) = %v, muốn %v (%s)", c.d, c.m, c.yd, c.ctx, got, c.want, c.note)
		}
	}
}

func TestDayWordBeforeQuantityKeepsQuantity(t *testing.T) {
	e := mustEngine(t)
	for _, in := range []string{
		"mỗi ngày 4.000 lít", "một ngày 5.000 L", "ngày 4.000", "ngày 12.345 lít", "ngày 1.500", "mỗi ngày 10-12 giờ", "mỗi ngày 2.5 người",
		"ngày 2-3 người", "ngày 12.50 L", "mỗi ngày 10 - 12 giờ", "ngày 10 / 12 giờ",
	} {
		got := e.Normalize(in, Options{Now: now})
		if raws, _ := dateSpans(got); len(raws) != 0 || len(got.InvalidDates) != 0 {
			t.Errorf("%q: là lượng nhưng span ngày = %q, ngày hỏng = %q", in, raws, got.InvalidDates)
		}
	}
	for _, c := range []struct{ in, want string }{
		{"ngày 19.10", "2026-10-19"}, {"ngày 19-10", "2026-10-19"}, {"ngày 19.10 lúc 14h", "2026-10-19"}, {"ngày 19-10, được cấp", "2026-10-19"},
		{"ngày 19/10 ca đêm", "2026-10-19"}, {"ngày 19.10.26", "2026-10-19"},
	} {
		if _, values := dateSpans(e.Normalize(c.in, Options{Now: now})); !slices.Equal(values, []string{c.want}) {
			t.Errorf("%q: span ngày = %q, muốn %q", c.in, values, c.want)
		}
	}
}

func TestNormalizeRandomDatesNoPanicAndValidSpans(t *testing.T) {
	e := mustEngine(t)
	pieces := []string{
		"ngày", "Ngày", "tháng", "năm", "đến", "tới", "từ", "hôm nay", "hôm qua", "tuần này", "ngay", "thang",
		"0", "1", "5", "10", "12", "19", "26", "31", "32", "99", "100", "2026", "205", "4.000", "3,5", "19.10", "19.10.26",
		"/", "-", ".", ",", ":", "(", ")", " ", "  ", "\u00a0", "\u200b", "\n", "PX", "TK-", "k", "lít", "ca", "đ", "ℓ", "５", "é", "́",
	}
	rng := rand.New(rand.NewPCG(20261021, 7))
	for n := 0; n < 30000; n++ {
		var b strings.Builder
		for k := rng.IntN(12) + 1; k > 0; k-- {
			b.WriteString(pieces[rng.IntN(len(pieces))])
			if rng.IntN(3) == 0 {
				b.WriteByte(' ')
			}
		}
		text := b.String()
		for _, layout := range []bool{false, true} {
			got := e.Normalize(text, Options{Now: now, Layout: layout})
			for _, sp := range got.Spans {
				if sp.Start < 0 || sp.End < sp.Start || sp.End > len(got.Raw) || got.Raw[sp.Start:sp.End] != sp.Raw {
					t.Fatalf("%q (layout=%v): span %q lệch vị trí [%d,%d) trong Raw %q", text, layout, sp.Raw, sp.Start, sp.End, got.Raw)
				}
			}
			for _, bad := range got.InvalidDates {
				if bad == "" || !strings.Contains(got.Raw, bad) {
					t.Fatalf("%q (layout=%v): ngày hỏng %q rỗng hoặc không nằm trong Raw %q", text, layout, bad, got.Raw)
				}
			}
		}
	}
}
