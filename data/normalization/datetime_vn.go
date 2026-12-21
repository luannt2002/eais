package normalization

import (
	"errors"
	"strings"
	"time"
)

var VNZone = time.FixedZone("ICT", 7*3600)

var ErrUnknownDate = errors.New("normalizer: không hiểu cụm ngày tương đối")

type Clock interface{ Now() time.Time }

type SystemClock struct{}

func (SystemClock) Now() time.Time { return time.Now().In(VNZone) }

type FixedClock struct{ T time.Time }

func (c FixedClock) Now() time.Time { return c.T.In(VNZone) }

type Span struct {
	From, To time.Time
	Kind     string
}

func startOfDay(t time.Time) time.Time {
	t = t.In(VNZone)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, VNZone)
}

func hasAny(s string, subs ...string) bool {
	for _, x := range subs {
		if strings.Contains(s, x) {
			return true
		}
	}
	return false
}

func weekdayOffset(s string) int {
	if hasAny(s, "chủ nhật", "chu nhat") {
		return 6
	}
	for n := 2; n <= 7; n++ {
		d := string(rune('0' + n))
		if hasAny(s, "thứ "+d, "thu "+d) {
			return n - 2
		}
	}
	return -1
}

func ResolveRelative(text string, clk Clock) (Span, error) {
	t := strings.ToLower(strings.TrimSpace(text))
	today := startOfDay(clk.Now())
	day := func(d time.Time) Span { return Span{From: d, To: d.AddDate(0, 0, 1), Kind: "day"} }
	next := hasAny(t, "tuần sau", "tuần tới", "tuan sau", "tuan toi")
	prev := hasAny(t, "tuần trước", "tuần rồi", "tuan truoc", "tuan roi")

	monday := today.AddDate(0, 0, -((int(today.Weekday()) + 6) % 7))

	if k := weekdayOffset(t); k >= 0 {
		switch {
		case next:
			return day(monday.AddDate(0, 0, 7+k)), nil
		case prev:
			return day(monday.AddDate(0, 0, -7+k)), nil
		}
		d := monday.AddDate(0, 0, k)
		if d.Before(today) {
			d = d.AddDate(0, 0, 7)
		}
		return day(d), nil
	}
	switch {
	case hasAny(t, "hôm kia", "hom kia"):
		return day(today.AddDate(0, 0, -2)), nil
	case hasAny(t, "hôm qua", "hom qua"):
		return day(today.AddDate(0, 0, -1)), nil
	case hasAny(t, "hôm nay", "hom nay"):
		return day(today), nil
	case hasAny(t, "ngày mai", "ngay mai"):
		return day(today.AddDate(0, 0, 1)), nil
	case hasAny(t, "ngày kia", "ngay kia"):
		return day(today.AddDate(0, 0, 2)), nil
	case hasAny(t, "tuần này", "tuan nay"), next, prev:
		w := monday
		if next {
			w = monday.AddDate(0, 0, 7)
		} else if prev {
			w = monday.AddDate(0, 0, -7)
		}
		return Span{From: w, To: w.AddDate(0, 0, 7), Kind: "week"}, nil
	case hasAny(t, "tháng này", "tháng sau", "tháng tới", "tháng trước", "tháng rồi",
		"thang nay", "thang sau", "thang toi", "thang truoc", "thang roi"):
		m := time.Date(today.Year(), today.Month(), 1, 0, 0, 0, 0, VNZone)
		switch {
		case hasAny(t, "tháng sau", "tháng tới", "thang sau", "thang toi"):
			m = m.AddDate(0, 1, 0)
		case hasAny(t, "tháng trước", "tháng rồi", "thang truoc", "thang roi"):
			m = m.AddDate(0, -1, 0)
		}
		return Span{From: m, To: m.AddDate(0, 1, 0), Kind: "month"}, nil
	}
	return Span{}, ErrUnknownDate
}
