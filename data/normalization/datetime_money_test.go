package normalization

import (
	"testing"
	"time"
)

func TestParseMoneyVND(t *testing.T) {
	cases := []struct {
		in      string
		want    int64
		hadUnit bool
	}{
		{"10 củ", 10_000_000, true},
		{"12tr", 12_000_000, true},
		{"12 triệu", 12_000_000, true},
		{"1tr2", 1_200_000, true},
		{"1,5 triệu", 1_500_000, true},
		{"1.5 tỷ", 1_500_000_000, true},
		{"2 tỷ rưỡi", 2_500_000_000, true},
		{"2 triệu rưỡi", 2_500_000, true},
		{"500k", 500_000, true},
		{"500 nghìn", 500_000, true},
		{"10.000.000đ", 10_000_000, true},
		{"10.000.000", 10_000_000, false},
		{"tối đa 12 triệu", 12_000_000, true},
		{"500", 500, false},
	}
	for _, c := range cases {
		got, err := ParseMoneyVND(c.in)
		if err != nil || got.VND != c.want || got.HadUnit != c.hadUnit {
			t.Errorf("%q → %+v err=%v; want %d unit=%v", c.in, got, err, c.want, c.hadUnit)
		}
	}
	for _, bad := range []string{"", "không biết", "1.000,5 triệu"} {
		if _, err := ParseMoneyVND(bad); err == nil {
			t.Errorf("%q phải lỗi", bad)
		}
	}
}

func TestParseMoneyRange(t *testing.T) {
	lo, hi, err := ParseMoneyRange("từ 10 đến 12 triệu")
	if err != nil || lo != 10_000_000 || hi != 12_000_000 {
		t.Fatalf("got %d %d %v", lo, hi, err)
	}
	lo, hi, err = ParseMoneyRange("8tr-10tr")
	if err != nil || lo != 8_000_000 || hi != 10_000_000 {
		t.Fatalf("got %d %d %v", lo, hi, err)
	}
	if _, _, err = ParseMoneyRange("12 triệu tới 10 triệu"); err != ErrBadRange {
		t.Fatalf("ngược khoảng phải ErrBadRange, got %v", err)
	}
}

func TestParseIntRange(t *testing.T) {
	for in, want := range map[string][2]int{"1 tới 2": {1, 2}, "2-3": {2, 3}, "từ 1 đến 2 phòng": {1, 2}, "2": {2, 2}} {
		lo, hi, err := ParseIntRange(in)
		if err != nil || lo != want[0] || hi != want[1] {
			t.Errorf("%q → %d %d %v", in, lo, hi, err)
		}
	}
	if _, _, err := ParseIntRange("3 tới 1"); err != ErrBadRange {
		t.Fatal("phải ErrBadRange")
	}
}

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

func TestFindMoneySkipsUnitlessNumbers(t *testing.T) {
	m, ok := FindMoney("thứ 7 tuần sau tối đa 12 triệu", 1000)
	if !ok || m.VND != 12_000_000 {
		t.Fatalf("%+v %v", m, ok)
	}
	if _, ok := FindMoney("10 đồng nghiệp hỏi 2 phương án", 1000); ok {
		t.Fatal("không được nhận nhiễu")
	}
}
