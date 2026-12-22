package normalization

import (
	"testing"
	"time"
)

func TestResolveRelative(t *testing.T) {
	clk := FixedClock{T: time.Date(2026, 12, 21, 10, 0, 0, 0, VNZone)}
	d := func(y int, m time.Month, day int) time.Time { return time.Date(y, m, day, 0, 0, 0, 0, VNZone) }
	cases := []struct {
		in   string
		from time.Time
		kind string
	}{
		{"thứ 7 này", d(2026, 12, 26), "day"},
		{"thứ 2", d(2026, 12, 21), "day"},
		{"thứ 7 tuần sau", d(2027, 1, 2), "day"},
		{"thứ 7 tuần trước", d(2026, 12, 19), "day"},
		{"chủ nhật tuần sau", d(2027, 1, 3), "day"},
		{"hôm qua", d(2026, 12, 20), "day"},
		{"ngày mai", d(2026, 12, 22), "day"},
		{"tuần này", d(2026, 12, 21), "week"},
		{"tuần trước", d(2026, 12, 14), "week"},
		{"tháng trước", d(2026, 11, 1), "month"},
		{"tháng sau", d(2027, 1, 1), "month"},
	}
	for _, c := range cases {
		got, err := ResolveRelative(c.in, clk)
		if err != nil || !got.From.Equal(c.from) || got.Kind != c.kind {
			t.Errorf("%q → %v %s err=%v; want %v %s", c.in, got.From, got.Kind, err, c.from, c.kind)
		}
	}
	if _, err := ResolveRelative("hôm nào đó", clk); err != ErrUnknownDate {
		t.Fatal("phải ErrUnknownDate")
	}

	sun := FixedClock{T: time.Date(2026, 12, 27, 23, 30, 0, 0, VNZone)}
	got, _ := ResolveRelative("thứ 7 này", sun)
	if !got.From.Equal(d(2027, 1, 2)) {
		t.Errorf("Chủ nhật hỏi 'thứ 7 này' phải ra 2027-01-02, got %v", got.From)
	}
}
