package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestGapReportAggregatesByDayTopicAndHeld(t *testing.T) {
	rows := []gapRow{
		{day: "2026-12-21", outcome: string(contracts.OutcomeInsufficientEvidence), intent: "faq", question: "chính sách hoàn tiền?", held: false},
		{day: "2026-12-21", outcome: string(contracts.OutcomeInsufficientEvidence), intent: "faq", question: "chính sách hoàn tiền?", held: false},
		{day: "2026-12-22", outcome: string(contracts.OutcomeOutOfScope), intent: "", question: "giá vàng hôm nay?", held: true},
	}
	report := gapReport("tenant-a", 10, rows)
	for _, want := range []string{
		"tenant tenant-a · 3 / 10 lượt hỏi",
		"1 lượt có bản tài liệu bị cổng nạp giữ",
		"2026-12-21",
		"2026-12-22",
		"2\t" + string(contracts.OutcomeInsufficientEvidence) + "\tfaq\tchính sách hoàn tiền?",
		"1\t" + string(contracts.OutcomeOutOfScope) + " · " + heldColumn + "\t-\tgiá vàng hôm nay?",
	} {
		if !strings.Contains(report, want) {
			t.Errorf("gapReport missing %q in:\n%s", want, report)
		}
	}
}

func TestCmdGapsRejectsMissingOrInvalidTenant(t *testing.T) {
	var out, errBuf bytes.Buffer
	if code := CmdGaps(context.Background(), nil, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 without tenant, got %d", code)
	}
	errBuf.Reset()
	if code := CmdGaps(context.Background(), []string{"-tenant", "BAD TENANT!"}, &out, &errBuf); code != 2 {
		t.Fatalf("expected exit 2 on invalid tenant, got %d", code)
	}
}
