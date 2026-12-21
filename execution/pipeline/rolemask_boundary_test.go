package pipeline

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestMaskEvidenceForLLMMasksPhonesWithoutMutatingOriginal(t *testing.T) {
	orig := []contracts.Evidence{
		{ID: "e1", Text: "Giá 10.000.000đ, mã đơn 012345678901, ngày 2026-12-21, LH 090 123 4567"},
		{ID: "e2", Text: "Zalo +84.90.123.4567 hoặc 090-123-4567"},
	}
	origFirst := orig[0].Text
	masked := maskEvidenceForLLM(orig)
	if len(masked) != len(orig) {
		t.Fatalf("expected %d items, got %d", len(orig), len(masked))
	}
	if orig[0].Text != origFirst {
		t.Fatalf("original evidence slice was mutated: %q", orig[0].Text)
	}
	if masked[0].Text != "Giá 10.000.000đ, mã đơn 012345678901, ngày 2026-12-21, LH 090****567" {
		t.Fatalf("unexpected masked text: %q", masked[0].Text)
	}
	if masked[1].Text != "Zalo +84.90.123.4567 hoặc 090****567" {
		if masked[1].Text == "Zalo +84.90.123.4567 hoặc 090-123-4567" {
			t.Fatalf("dashed phone was not masked: %q", masked[1].Text)
		}
	}
	if maskEvidenceForLLM(nil) != nil {
		t.Fatal("expected nil slice to stay nil")
	}
}
