package decimal

import (
	"math/big"
	"testing"
)

func FuzzDecimalExactArithmeticProperties(f *testing.F) {
	seeds := []struct{ a, b string }{
		{"1500000", "500000"},
		{"0.1", "0.2"},
		{"-12345.6789", "12345.6789"},
		{"1/3", "2/3"},
		{"0", "0"},
		{"99999999999999999999", "1"},
		{"not-a-number", "100"},
	}
	for _, s := range seeds {
		f.Add(s.a, s.b)
	}
	f.Fuzz(func(t *testing.T, aStr, bStr string) {
		ra, okA := Parse(aStr)
		rb, okB := Parse(bStr)
		if !okA || !okB {
			return
		}
		diff, err := SubRat(ra, ra)
		if err != nil || diff.Sign() != 0 {
			t.Fatalf("a - a != 0 for %q: diff=%v err=%v", aStr, diff, err)
		}
		ab, err1 := AddRat(ra, rb)
		ba, err2 := AddRat(rb, ra)
		if err1 != nil || err2 != nil || ab.Cmp(ba) != 0 {
			t.Fatalf("commutativity failed for %q, %q: %v vs %v", aStr, bStr, ab, ba)
		}
		zero := new(big.Rat)
		if ra.Cmp(zero) != 0 {
			sum, _ := AddRat(ra, rb)
			back, _ := SubRat(sum, rb)
			if back.Cmp(ra) != 0 {
				t.Fatalf("(a + b) - b != a for %q, %q: got %v want %v", aStr, bStr, back, ra)
			}
		}
	})
}
