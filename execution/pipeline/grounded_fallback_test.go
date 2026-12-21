package pipeline

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestIsFidelityOnlyViolationsExactMap(t *testing.T) {
	cases := []struct {
		name       string
		violations []contracts.Violation
		want       bool
	}{
		{name: "empty", violations: nil, want: false},
		{
			name: "fidelity_only",
			violations: []contracts.Violation{
				{Code: "number_without_evidence"},
				{Code: "CLAIM_UNBOUND"},
				{Code: "SUBJECT_MISMATCH"},
			},
			want: true,
		},
		{
			name: "prompt_leak_canary",
			violations: []contracts.Violation{
				{Code: "number_without_evidence"},
				{Code: "PROMPT_LEAK_CANARY"},
			},
			want: false,
		},
		{
			name: "prompt_leak_verbatim",
			violations: []contracts.Violation{
				{Code: "PROMPT_LEAK_verbatim"},
			},
			want: false,
		},
		{
			name: "prompt_extraction_attempt",
			violations: []contracts.Violation{
				{Code: "PROMPT_EXTRACTION_ATTEMPT"},
			},
			want: false,
		},
		{
			name: "dlp_secret",
			violations: []contracts.Violation{
				{Code: "DLP_SECRET"},
			},
			want: false,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := isFidelityOnlyViolations(tc.violations); got != tc.want {
				t.Fatalf("got %v, want %v", got, tc.want)
			}
		})
	}
}

func BenchmarkIsFidelityOnlyViolations(b *testing.B) {
	sample := []contracts.Violation{
		{Code: "number_without_evidence"},
		{Code: "CLAIM_UNBOUND"},
		{Code: "SUBJECT_MISMATCH"},
	}
	b.ReportAllocs()
	for b.Loop() {
		_ = isFidelityOnlyViolations(sample)
	}
}
