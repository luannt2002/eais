package intent

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestValidSignalAndSignalHitBranches(t *testing.T) {
	dimKnown := func(d string) bool { return d == "currency" || d == "volume" }

	for _, okSig := range []string{
		SignalStatedValue,
		"span:money",
		"span:quantity",
		"span:number",
		"asked_unit:currency",
		"asked_unit:volume",
	} {
		if err := ValidSignal(okSig, dimKnown); err != nil {
			t.Errorf("ValidSignal(%q) unexpected err: %v", okSig, err)
		}
	}
	for _, badSig := range []string{"", "span:date", "asked_unit:", "asked_unit:unknown", "other:foo"} {
		if err := ValidSignal(badSig, dimKnown); err == nil {
			t.Errorf("ValidSignal(%q) must fail", badSig)
		}
	}

	s := &Set{
		opt: Options{
			QuantityMarkers:       []string{"bao nhiêu", "mấy"},
			ConditionMarkers:      []string{"nếu"},
			ConditionCloseMarkers: []string{"thì"},
			UnitAliases: func(dim string) []string {
				if dim == "currency" {
					return []string{"đồng", "triệu đồng", "vnđ"}
				}
				return nil
			},
		},
		askMarkers: []string{"bao nhiêu", "không"},
	}

	in := contracts.NormalizedInput{
		Raw: "chi phí bao nhiêu triệu đồng",
		Spans: []contracts.Span{
			{Kind: contracts.ValueMoney, Start: 0, End: 7},
		},
	}
	if !s.signalHit("span:money", in, 0, len(in.Raw)) {
		t.Fatal("expected span:money hit")
	}
	if !s.signalHit("asked_unit:currency", in, 0, len(in.Raw)) {
		t.Fatal("expected asked_unit:currency hit")
	}
	if s.signalHit("asked_unit:unknown", in, 0, len(in.Raw)) {
		t.Fatal("unknown dimension must not hit")
	}
	if s.signalHit("bogus:x", in, 0, len(in.Raw)) {
		t.Fatal("unknown signal kind must not hit")
	}

	if !s.conditional("nếu vượt hạn mức thì báo cáo", 5, false) {
		t.Fatal("expected position before 'thì' to be conditional")
	}
	if s.conditional("nếu vượt hạn mức thì báo cáo", len("nếu vượt hạn mức thì ")+2, false) {
		t.Fatal("expected position after 'thì' not to be conditional")
	}
	if !s.conditional("nếu vượt hạn mức", 5, true) {
		t.Fatal("expected conditional without close marker when others=true")
	}
	if !s.dataIn(in, contracts.Resolution{}, in.Raw, 0, len(in.Raw)) {
		t.Fatal("expected dataIn=true when asking marker present")
	}
	if !s.consequent(in, contracts.Resolution{}, in.Raw, 0, len(in.Raw)) {
		t.Fatal("expected consequent=true when asking marker present")
	}
}
