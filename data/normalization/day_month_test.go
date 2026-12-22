package normalization

import (
	"slices"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestSpelledDateSingleDay(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct{ in, raw, want string }{
		{"ngày 19 tháng 10 được cấp", "ngày 19 tháng 10", "2026-10-19"},
		{"ngày 19 tháng 10 năm 2026", "ngày 19 tháng 10 năm 2026", "2026-10-19"},
		{"ngày 19 tháng 10/2026", "ngày 19 tháng 10/2026", "2026-10-19"},
		{"ngày 15 tháng 9", "ngày 15 tháng 9", "2026-09-15"},
		{"Ngày 5 tháng 3 năm 2025", "Ngày 5 tháng 3 năm 2025", "2025-03-05"},
		{"ngày 05 tháng 03", "ngày 05 tháng 03", "2026-03-05"},
		{"ngày 25 tháng 12", "ngày 25 tháng 12", "2025-12-25"},
		{"ngày 25 tháng 12 năm 2026", "ngày 25 tháng 12 năm 2026", "2026-12-25"},
	} {
		got := e.Normalize(c.in, Options{Now: now})
		raws, values := dateSpans(got)
		if !slices.Equal(raws, []string{c.raw}) || !slices.Equal(values, []string{c.want}) || len(got.InvalidDates) != 0 {
			t.Errorf("%q: span ngày = %q → %q, ngày hỏng = %q; muốn %q → %q", c.in, raws, values, got.InvalidDates, c.raw, c.want)
		}
		if n := len(got.SpansOf(contracts.ValueNumber)); n != 0 {
			t.Errorf("%q: số của ngày không được thành số trần (%d số): %s", c.in, n, dump(got.Spans))
		}
	}

	if raws, values := dateSpans(e.Normalize("hôm nay, ngày 19 tháng 10, được cấp", Options{Now: now})); !slices.Equal(raws, []string{"hôm nay", "ngày 19 tháng 10"}) ||
		!slices.Equal(values, []string{"2026-10-19", "2026-10-19"}) {
		t.Errorf("hôm nay, ngày 19 tháng 10: %q → %q", raws, values)
	}
	if raws, values := dateSpans(e.Normalize("ngày mai", Options{Now: now})); !slices.Equal(values, []string{"2026-10-20"}) || !slices.Equal(raws, []string{"ngày mai"}) {
		t.Errorf("ngày mai: %q → %q", raws, values)
	}
	if _, values := dateSpans(e.Normalize("tháng 9", Options{Now: now})); !slices.Equal(values, []string{"2026-09-01/2026-09-30"}) {
		t.Errorf("tháng 9: %q", values)
	}
}

func TestSpelledDateRangeHasBothBounds(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in         string
		raws, want []string
	}{
		{"từ ngày 10 đến ngày 15 tháng 10", []string{"ngày 10", "ngày 15 tháng 10"}, []string{"2026-10-10", "2026-10-15"}},
		{"từ ngày 10 tới ngày 15 tháng 10", []string{"ngày 10", "ngày 15 tháng 10"}, []string{"2026-10-10", "2026-10-15"}},
		{"từ ngày 10 đến ngày 15 tháng 9 năm 2025", []string{"ngày 10", "ngày 15 tháng 9 năm 2025"}, []string{"2025-09-10", "2025-09-15"}},
		{"từ ngày 10 tháng 10 đến ngày 15 tháng 10", []string{"ngày 10 tháng 10", "ngày 15 tháng 10"}, []string{"2026-10-10", "2026-10-15"}},
	} {
		got := e.Normalize(c.in, Options{Now: now})
		raws, values := dateSpans(got)
		if !slices.Equal(raws, c.raws) || !slices.Equal(values, c.want) || len(got.InvalidDates) != 0 {
			t.Errorf("%q: span ngày = %q → %q, ngày hỏng = %q; muốn %q → %q", c.in, raws, values, got.InvalidDates, c.raws, c.want)
		}
	}
	if raws, _ := dateSpans(e.Normalize("ngày 10 được cấp", Options{Now: now})); len(raws) != 0 {
		t.Errorf("ngày 10 một mình không phải span ngày: %q", raws)
	}
}

func TestSpelledOutInvalidCalendarDateFlagged(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"ngày 31 tháng 2", []string{"31 tháng 2"}},
		{"ngày 31 tháng 4 năm 2026", []string{"31 tháng 4 năm 2026"}},
		{"ngày 29 tháng 2 năm 2026", []string{"29 tháng 2 năm 2026"}},
		{"ngày 5 tháng 13", []string{"5 tháng 13"}},
		{"ngày 0 tháng 10", []string{"0 tháng 10"}},
		{"từ ngày 31 đến ngày 5 tháng 11", []string{"31"}},
	} {
		got := e.Normalize(c.in, Options{Now: now})
		if !slices.Equal(got.InvalidDates, c.want) {
			t.Errorf("%q: InvalidDates = %q, muốn %q", c.in, got.InvalidDates, c.want)
		}
		for _, sp := range got.SpansOf(contracts.ValuePeriod) {
			t.Errorf("%q: không được để lại kỳ mồ côi %q (%s)", c.in, sp.Raw, sp.Value.Text)
		}
	}
}

func TestSpelledMonthYearPreservesYear(t *testing.T) {
	e := mustEngine(t)
	for _, c := range []struct{ in, raw, want string }{
		{"Dự án A tháng 9 năm 2025", "tháng 9 năm 2025", "2025-09-01/2025-09-30"},
		{"tháng 10 năm 2025", "tháng 10 năm 2025", "2025-10-01/2025-10-31"},
		{"tháng 2 năm 2028", "tháng 2 năm 2028", "2028-02-01/2028-02-29"},
		{"tháng 10 năm 2026", "tháng 10 năm 2026", "2026-10-01/2026-10-31"},
		{"tháng 9/2025", "tháng 9/2025", "2025-09-01/2025-09-30"},
		{"tháng 9", "tháng 9", "2026-09-01/2026-09-30"},
		{"tháng 11", "tháng 11", "2025-11-01/2025-11-30"},
	} {
		raws, values := dateSpans(e.Normalize(c.in, Options{Now: now}))
		if !slices.Equal(raws, []string{c.raw}) || !slices.Equal(values, []string{c.want}) {
			t.Errorf("%q: span kỳ = %q → %q, muốn %q → %q", c.in, raws, values, c.raw, c.want)
		}
	}
	for _, c := range []struct {
		in   string
		want []string
	}{
		{"tháng 10 năm nay", []string{"tháng 10", "năm nay"}},
		{"tháng 13 năm 2025", nil},
		{"tháng 9 năm ngoái", []string{"tháng 9"}},
	} {
		if raws, _ := dateSpans(e.Normalize(c.in, Options{Now: now})); !slices.Equal(raws, c.want) {
			t.Errorf("%q: span kỳ = %q, muốn %q", c.in, raws, c.want)
		}
	}
}
