package models

import (
	"strings"
	"testing"
)

func TestJSONAnswerStreamExtractor(t *testing.T) {
	chunks := []string{
		`{"action": "answer", "an`,
		`swer": "Xin chào\nGói \"VIP\" giá `,
		`3.000.000đ \u2014 ưu đãi!", "evi`,
		`dence_ids": ["doc-1"]}`,
	}
	var ex jsonAnswerStreamExtractor
	var out strings.Builder
	for _, c := range chunks {
		out.WriteString(ex.Feed(c))
	}
	got := out.String()
	want := "Xin chào\nGói \"VIP\" giá 3.000.000đ — ưu đãi!"
	if got != want {
		t.Fatalf("unexpected extracted stream:\ngot:  %q\nwant: %q", got, want)
	}
	if strings.Contains(got, "evidence_ids") || strings.Contains(got, "action") {
		t.Fatalf("raw JSON keys leaked into stream: %q", got)
	}
}
