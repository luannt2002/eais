package rolemask

import (
	"strings"
	"testing"
)

func TestMaskFormats(t *testing.T) {
	cases := map[string]string{
		"gọi 0901234567 nhé":              "gọi 090****567 nhé",
		"lh 090 123 4567":                 "lh 090****567",
		"lh 090.123.4567 gấp":             "lh 090****567 gấp",
		"lh 090-123-4567":                 "lh 090****567",
		"zalo +84901234567":               "zalo 090****567",
		"zalo 84901234567.":               "zalo 090****567.",
		"+84 90 123 4567":                 "090****567",
		"hai số 0901234567 và 0351112223": "hai số 090****567 và 035****223",
	}
	for in, want := range cases {
		if got := Mask(in, false); got != want {
			t.Errorf("%q\n got  %q\n want %q", in, got, want)
		}
	}
}

func TestNoFalsePositives(t *testing.T) {
	for _, s := range []string{
		"giá 10.000.000 đ cọc 20.000.000",
		"mã đơn 012345678901 giao hôm nay",
		"ngày 2026-12-21 lúc 09:00",
		"diện tích 62 m2, 2 phòng ngủ",
		"giá 10 000 000",
		"ID0901234567X",
		"12345678901234567890",
	} {
		if got := Mask(s, false); got != s {
			t.Errorf("che nhầm: %q → %q", s, got)
		}
	}
}

func TestPriceNextToPhone(t *testing.T) {
	in := "giá 10.000.000 lh 0901234567"
	want := "giá 10.000.000 lh 090****567"
	if got := Mask(in, false); got != want {
		t.Fatalf("got %q", got)
	}
}

func TestRoleRules(t *testing.T) {
	txt := "chủ nhà: 0901234567"
	if got := MaskForRole(txt, Owner, "U1", "U1", false); got != txt {
		t.Fatal("owner đúng chủ phải thấy đủ")
	}
	for name, got := range map[string]string{
		"guest":         MaskForRole(txt, Guest, "", "U1", false),
		"renter":        MaskForRole(txt, Renter, "U2", "U1", false),
		"owner khác":    MaskForRole(txt, Owner, "U2", "U1", false),
		"owner cho LLM": MaskForRole(txt, Owner, "U1", "U1", true),
	} {
		if strings.Contains(got, "0901234567") || !strings.Contains(got, "090****567") {
			t.Errorf("%s lộ số: %q", name, got)
		}
	}
}

func TestMaskedOutputIsIdempotent(t *testing.T) {
	once := Mask("lh 090 123 4567", false)
	if Mask(once, false) != once {
		t.Fatal("mask hai lần phải ổn định")
	}
}

func FuzzMaskNeverLeaks(f *testing.F) {
	f.Add("lh 0901234567")
	f.Add("+84 901 234 567")
	f.Fuzz(func(t *testing.T, s string) {
		if strings.Contains(Mask(s+"\n0901234567\n"+s, false), "\n0901234567\n") {
			t.Fatalf("lộ số với đầu vào %q", s)
		}
	})
}
