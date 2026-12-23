package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
)

func TestTraceDiffReportCommandCheckQuarantineAndUsageFormat(t *testing.T) {
	cmdRec := traces.Record{Steps: []traces.Step{{Stage: "C1", Name: "cmd"}}}
	askRec := traces.Record{
		Decision: traces.Decision{Question: "tổng doanh thu", PackVersion: "v1", Intent: "faq", Route: string(contracts.RouteRAG)},
		Steps:    []traces.Step{{Stage: "S4", Name: "intent", Reason: "faq"}},
	}
	if !isCommandRecord(cmdRec) || isCommandRecord(askRec) {
		t.Fatal("unexpected isCommandRecord result")
	}
	if orDash("") != "-" || orDash("v1") != "v1" {
		t.Fatal("unexpected orDash result")
	}

	matchOut := diffReport("tr-1", "tr-2", askRec, askRec)
	if !strings.Contains(matchOut, "KHỚP:") {
		t.Fatalf("expected matching diffReport, got:\n%s", matchOut)
	}

	askRecB := traces.Record{
		Decision: traces.Decision{Question: "câu hỏi khác", CodeVersion: "abc", Intent: "sql_query", Route: string(contracts.RouteSQLQuery)},
		Steps:    []traces.Step{{Stage: "S4", Name: "intent", Reason: "sql"}},
	}
	diffOut := diffReport("tr-1", "tr-2", askRec, askRecB)
	if !strings.Contains(diffOut, "CẢNH BÁO:") || !strings.Contains(diffOut, "BƯỚC ĐẦU TIÊN KHÁC:") {
		t.Fatalf("expected warning and first different step, got:\n%s", diffOut)
	}

	qOut := quarantineReport("t1", "load-9", []pgstore.QuarantineRecord{
		{Key: "a.csv#1", Source: "csv", Reason: "duplicate", Detail: "dup row"},
		{Key: "a.csv#2", Source: "csv", Reason: "out_of_range", Detail: "neg"},
		{Key: "a.csv#3", Source: "csv", Reason: "duplicate", Detail: "dup row 2"},
	})
	if !strings.Contains(qOut, "3 bản ghi") || !strings.Contains(qOut, "duplicate: 2") || !strings.Contains(qOut, "out_of_range: 1") {
		t.Fatalf("unexpected quarantineReport:\n%s", qOut)
	}

	if got := formatUsage(nil); !strings.Contains(got, "chưa có bản ghi") {
		t.Fatalf("unexpected empty formatUsage:\n%s", got)
	}
	if got := formatUsage([]pgstore.UsageRecord{
		{Model: "llm-model-v1", Calls: 2, Tokens: contracts.Usage{InputTokens: 100, OutputTokens: 25}},
	}); !strings.Contains(got, "llm-model-v1: 2 lời gọi, 100 token vào, 25 token ra") {
		t.Fatalf("unexpected populated formatUsage:\n%s", got)
	}

	if probes := defaultSmokeProbes(documents.Document{ID: "d1", Title: "Chính sách", Body: "Nghỉ phép năm 12 ngày."}); len(probes) == 0 {
		t.Fatal("defaultSmokeProbes must return non-empty smoke suite")
	}

	var out, errBuf bytes.Buffer
	if code := CmdTrace(context.Background(), []string{"-bad-flag"}, &out, &errBuf); code != 2 {
		t.Fatalf("CmdTrace bad flag want 2, got %d", code)
	}
	if code := CmdTraceDiff(context.Background(), []string{"-tenant", "t1", "only-one"}, &out, &errBuf); code != 2 {
		t.Fatalf("CmdTraceDiff wrong arg count want 2, got %d", code)
	}
	if code := CmdQuarantine(context.Background(), []string{"-tenant", "t1"}, &out, &errBuf); code != 2 {
		t.Fatalf("CmdQuarantine missing load id want 2, got %d", code)
	}
}
