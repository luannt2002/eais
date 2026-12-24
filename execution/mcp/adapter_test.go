package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/execution/pipeline"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestMCPAdapterListsBuiltinsAndEnforcesPrincipalValidation(t *testing.T) {
	ad := NewAdapter(nil, nil)
	tools := ad.ListTools()
	if len(tools) != 3 {
		t.Fatalf("expected 3 builtin tools, got %d", len(tools))
	}
	if _, err := ad.CallTool(context.Background(), contracts.Principal{}, "eais_search_knowledge", map[string]any{"query": "hi"}); err == nil {
		t.Fatal("expected fail-closed error for invalid principal")
	}
}

func TestMCPAdapterSearchAndExactTableCalculationRespectACL(t *testing.T) {
	docs := []documents.Document{
		{
			ID:      "PRICE-1",
			Tenant:  "t1",
			Version: 1,
			Status:  documents.StatusApproved,
			ACL:     []string{"sales"},
			Title:   "Price Sheet",
			Body:    "| Item | Region | Price |\n| --- | --- | --- |\n| A | North | 1.500.000 |\n| B | North | 2.500.000 |\n| C | South | 9.000.000 |",
		},
		{
			ID:      "SECRET-1",
			Tenant:  "t1",
			Version: 1,
			Status:  documents.StatusApproved,
			ACL:     []string{"exec"},
			Title:   "Exec Bonus",
			Body:    "| Name | Bonus |\n| --- | --- |\n| CEO | 500.000.000 |",
		},
	}
	ix := documents.NewCorpusIndex("t1", docs)
	ix.Now = func() time.Time { return time.Date(2026, 12, 10, 0, 0, 0, 0, time.UTC) }

	ad := NewAdapter(ix, nil)
	sales := contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"sales"}}

	res, err := ad.CallTool(context.Background(), sales, "eais_calculate_table", map[string]any{
		"query":           "Price Sheet North",
		"column":          "Price",
		"operation":       "SUM",
		"filter_column":   "Region",
		"filter_contains": "north",
	})
	if err != nil {
		t.Fatalf("calculate_table error: %v", err)
	}
	if res["value"] != "4000000" || res["matched_rows"] != 2 {
		t.Fatalf("unexpected table calc result: %+v", res)
	}

	if _, err := ad.CallTool(context.Background(), sales, "eais_calculate_table", map[string]any{
		"query":  "Exec Bonus",
		"column": "Bonus",
	}); err == nil {
		t.Fatal("sales principal must not calculate over exec-only document")
	}
}

type stubRetriever struct {
	ev  []contracts.Evidence
	err error
}

func (s *stubRetriever) Retrieve(_ context.Context, _ contracts.Principal, _ string, _ int) ([]contracts.Evidence, error) {
	return s.ev, s.err
}

func TestMCPAdapterSearchAskAndClampingHardening(t *testing.T) {
	pr := contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"user"}}

	empty := NewAdapter(nil, nil)
	if _, err := empty.CallTool(context.Background(), pr, "eais_search_knowledge", map[string]any{"query": "test"}); err == nil {
		t.Fatalf("expected error when retriever is nil")
	}
	if _, err := empty.CallTool(context.Background(), pr, "eais_ask_grounded", map[string]any{"question": "hello"}); err == nil {
		t.Fatalf("expected error when asker is nil")
	}
	if _, err := empty.CallTool(context.Background(), pr, "eais_calculate_table", map[string]any{}); err == nil {
		t.Fatalf("expected error when column is missing")
	}
	if _, err := empty.CallTool(context.Background(), pr, "eais_calculate_table", map[string]any{"column": "Price"}); err == nil {
		t.Fatalf("expected error when both markdown and retriever are missing")
	}

	ret := &stubRetriever{ev: []contracts.Evidence{{ID: "D1#0", Text: "| Item | Price |\n|---|---|\n| A | 100 |"}}}
	asker := func(_ context.Context, _ contracts.Principal, req contracts.AskRequest) (pipeline.Outcome, error) {
		if req.Text == "fail" {
			return pipeline.Outcome{}, errors.New("pipeline failure")
		}
		return pipeline.Outcome{
			Response: contracts.AskResponse{
				Outcome: contracts.OutcomeResolved,
				Answer:  "Answer for " + req.Text,
				TraceID: "tr-1",
			},
		}, nil
	}
	ad := NewAdapter(ret, asker)

	if _, err := ad.CallTool(context.Background(), pr, "eais_search_knowledge", map[string]any{}); err == nil {
		t.Fatalf("empty query must fail")
	}
	resSearch, err := ad.CallTool(context.Background(), pr, "eais_search_knowledge", map[string]any{"query": "price", "top_k": float64(999)})
	if err != nil || resSearch["count"] != 1 {
		t.Fatalf("search failed: %+v err=%v", resSearch, err)
	}

	if _, err := ad.CallTool(context.Background(), pr, "eais_ask_grounded", map[string]any{}); err == nil {
		t.Fatalf("empty question must fail")
	}
	if _, err := ad.CallTool(context.Background(), pr, "eais_ask_grounded", map[string]any{"question": "fail"}); err == nil {
		t.Fatalf("expected asker error propagation")
	}
	resAsk, err := ad.CallTool(context.Background(), pr, "eais_ask_grounded", map[string]any{"question": "how much"})
	if err != nil || resAsk["outcome"] != contracts.OutcomeResolved || resAsk["trace_id"] != "tr-1" {
		t.Fatalf("ask failed: %+v err=%v", resAsk, err)
	}

	if got := clampIntArg(nil, "k", 5, 1, 20); got != 5 {
		t.Fatalf("nil args clamp = %d, want 5", got)
	}
	if got := clampIntArg(map[string]any{"k": -5}, "k", 5, 1, 20); got != 1 {
		t.Fatalf("below min clamp = %d, want 1", got)
	}
	if got := clampIntArg(map[string]any{"k": int64(50)}, "k", 5, 1, 20); got != 20 {
		t.Fatalf("above max clamp = %d, want 20", got)
	}
	if got := stringArg(nil, "q"); got != "" {
		t.Fatalf("nil stringArg = %q", got)
	}

	badRPC, _ := ad.HandleJSONRPC(context.Background(), pr, json.RawMessage(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":""}}`))
	if !strings.Contains(string(badRPC), `"error"`) {
		t.Fatalf("empty tool name in JSON-RPC must return error: %s", badRPC)
	}
	badParams, _ := ad.HandleJSONRPC(context.Background(), pr, json.RawMessage(`{"jsonrpc":"2.0","id":2,"method":"tools/call","params":"not-an-object"}`))
	if !strings.Contains(string(badParams), `"error"`) {
		t.Fatalf("invalid params JSON-RPC must return error: %s", badParams)
	}

	var wg sync.WaitGroup
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			out, err := ad.CallTool(context.Background(), pr, "eais_ask_grounded", map[string]any{"question": "concurrent"})
			if err != nil || !strings.Contains(out["answer"].(string), "concurrent") {
				t.Errorf("concurrent CallTool failed: %v %v", out, err)
			}
		}()
	}
	wg.Wait()
}
