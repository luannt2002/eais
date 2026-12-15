package decimal

import (
	"testing"
)

func TestExactDecimalArithmetic(t *testing.T) {
	sum, _ := Add("0.1", "0.2")
	if sum != "0.3" {
		t.Fatalf("0.1 + 0.2 = %s — float64 sẽ ra 0.30000000000000004", sum)
	}
	if d, _ := Sub("3850", "3782"); d != "68" {
		t.Fatalf("3850 − 3782 = %s", d)
	}
	if p, _ := Mul("4", "1000"); p != "4000" {
		t.Fatalf("4 × 1000 = %s", p)
	}
	if q, _ := Quo("350", "1000"); q != "0.35" {
		t.Fatalf("350 / 1000 = %s", q)
	}
	if _, err := Quo("1", "0"); err == nil {
		t.Fatal("chia cho 0 phải lỗi")
	}
	if !Equal("4000", "4000.000") {
		t.Fatal("4000 phải bằng 4000.000")
	}
	if ok, _ := Within("3850", "3900", "50"); !ok {
		t.Fatal("|3850−3900| = 50 phải nằm trong dung sai 50")
	}
	if ok, _ := Within("3850", "4000", "50"); ok {
		t.Fatal("|3850−4000| = 150 không được nằm trong dung sai 50")
	}
	if _, err := Add("abc", "1"); err == nil {
		t.Fatal("số hỏng phải lỗi")
	}
}

func TestExactRatArithmeticAndFormatDisplay(t *testing.T) {
	a, ok := Parse("0.1")
	if !ok {
		t.Fatal("Parse 0.1 failed")
	}
	b, ok := Parse("0.2")
	if !ok {
		t.Fatal("Parse 0.2 failed")
	}
	zero, _ := Parse("0")
	sum, err := AddRat(a, b)
	if err != nil || FormatDisplay(sum) != "0.3" {
		t.Fatalf("AddRat got %v %v", sum, err)
	}
	diff, err := SubRat(b, a)
	if err != nil || FormatDisplay(diff) != "0.1" {
		t.Fatalf("SubRat got %v %v", diff, err)
	}
	prod, err := MulRat(a, b)
	if err != nil || FormatDisplay(prod) != "0.02" {
		t.Fatalf("MulRat got %v %v", prod, err)
	}
	q, err := QuoRat(b, a)
	if err != nil || FormatDisplay(q) != "2" {
		t.Fatalf("QuoRat got %v %v", q, err)
	}
	if _, err := QuoRat(a, zero); err == nil {
		t.Fatal("QuoRat by zero must fail")
	}
	if _, err := QuoRat(a, nil); err == nil {
		t.Fatal("QuoRat by nil must fail")
	}
	if _, err := AddRat(nil, b); err == nil {
		t.Fatal("AddRat nil input must fail")
	}
	if _, err := SubRat(a, nil); err == nil {
		t.Fatal("SubRat nil input must fail")
	}
	if _, err := MulRat(nil, b); err == nil {
		t.Fatal("MulRat nil input must fail")
	}
	if FormatDisplay(a) != "0.1" || FormatDisplay(b) != "0.2" || FormatDisplay(nil) != "" {
		t.Fatal("FormatDisplay mismatch")
	}
}

func TestDecimalEdgeCases(t *testing.T) {
	if _, ok := Parse(""); ok {
		t.Error("Parse empty should return false")
	}
	if Format(nil) != "" {
		t.Error("Format(nil) should return empty string")
	}
	if c, ok := Canonical("0012.3400"); !ok || c != "12.34" {
		t.Errorf("Canonical = %q %v, want 12.34 true", c, ok)
	}
	if _, ok := Canonical("not-a-number"); ok {
		t.Error("Canonical invalid should return false")
	}
	if cmp, err := Cmp("10.5", "10.50"); err != nil || cmp != 0 {
		t.Errorf("Cmp equal = %d %v", cmp, err)
	}
	if cmp, err := Cmp("-5", "2"); err != nil || cmp >= 0 {
		t.Errorf("Cmp less = %d %v", cmp, err)
	}
	if _, err := Cmp("bad", "1"); err == nil {
		t.Error("Cmp invalid should error")
	}
	if _, err := Within("1", "2", "-0.5"); err == nil {
		t.Error("Within negative tol should error")
	}
	if _, err := Within("bad", "2", "1"); err == nil {
		t.Error("Within invalid input should error")
	}
	if _, err := Quo("bad", "2"); err == nil {
		t.Error("Quo invalid numerator should error")
	}
}
