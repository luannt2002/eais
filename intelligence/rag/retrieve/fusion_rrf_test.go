package retrieve

import (
	"math"
	"testing"
)

func TestRRFScore(t *testing.T) {
	if math.Abs(RRFScore(0, 0)-1.0/61.0) > 1e-9 {
		t.Fatalf("unexpected default RRFScore(0,0): %f", RRFScore(0, 0))
	}
	if math.Abs(RRFScore(1, 10)-1.0/12.0) > 1e-9 {
		t.Fatalf("unexpected RRFScore(1,10): %f", RRFScore(1, 10))
	}
}
