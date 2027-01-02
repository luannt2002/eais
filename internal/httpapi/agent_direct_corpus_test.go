package httpapi

import (
	"context"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type stubDirectCorpusStore struct {
	runtime.Store
	summaries []storecontracts.DocumentSummary
	docs      map[string]documents.Document
}

func (s *stubDirectCorpusStore) ListDocuments(_ context.Context) ([]storecontracts.DocumentSummary, error) {
	return s.summaries, nil
}

func (s *stubDirectCorpusStore) GetDocument(_ context.Context, id string) (documents.Document, bool, error) {
	d, ok := s.docs[id]
	return d, ok, nil
}

func TestEstimatePlainTextTokensRuleOfThumb(t *testing.T) {
	if got := pipeline.EstimatePlainTextTokens(0); got != 0 {
		t.Fatalf("0 bytes => %d tokens, want 0", got)
	}
	if got := pipeline.EstimatePlainTextTokens(4000); got != 1000 {
		t.Fatalf("4000 bytes => %d tokens, want 1000", got)
	}
	if got := pipeline.EstimatePlainTextTokens(800 * 1024); got != 204800 {
		t.Fatalf("800 KB => %d tokens, want 204800", got)
	}
}

func TestBuildBotDirectCorpusDeterministicSortAnd200KCap(t *testing.T) {
	bigBody := strings.Repeat("a", 500*1024)
	st := &stubDirectCorpusStore{
		summaries: []storecontracts.DocumentSummary{
			{ID: "doc-b", Title: "B", Status: "active", ACL: []string{"admin"}, Scope: []string{documents.WorkspaceScopePrefix + "ws-1", "bot:bot-1"}},
			{ID: "doc-a", Title: "A", Status: "active", ACL: []string{"admin"}, Scope: []string{documents.WorkspaceScopePrefix + "ws-1", "bot:bot-1"}},
			{ID: "doc-inactive", Title: "Old", Status: "archived", ACL: []string{"admin"}, Scope: []string{documents.WorkspaceScopePrefix + "ws-1", "bot:bot-1"}},
			{ID: "doc-other", Title: "Other", Status: "active", ACL: []string{"admin"}, Scope: []string{documents.WorkspaceScopePrefix + "ws-1", "bot:bot-2"}},
		},
		docs: map[string]documents.Document{
			"doc-a":        {ID: "doc-a", Title: "Bảng giá A", Body: "Dòng 1\r\nDòng 2\r\n" + bigBody},
			"doc-b":        {ID: "doc-b", Title: "Bảng giá B", Body: bigBody},
			"doc-inactive": {ID: "doc-inactive", Title: "Cũ", Body: "không được nạp"},
			"doc-other":    {ID: "doc-other", Title: "Bot khác", Body: "không được nạp"},
		},
	}
	srv := &server{}
	srv.st = st
	pr := contracts.Principal{
		TenantID:    "t1",
		WorkspaceID: "ws-1",
		Roles:       []string{"admin"},
	}
	ctx := documents.WithAgentID(context.Background(), "bot-1")
	ev := srv.buildBotDirectCorpus(ctx, pr)
	if len(ev) != 2 {
		t.Fatalf("expected 2 docs capped at 800KB (no RAG fallback), got %d", len(ev))
	}
	if ev[0].ID != "doc:doc-a" || ev[1].ID != "doc:doc-b" {
		t.Fatalf("expected deterministic sort doc-a then doc-b, got %s, %s", ev[0].ID, ev[1].ID)
	}
	if strings.Contains(ev[0].Text, "\r\n") {
		t.Fatalf("expected CRLF normalized to LF for KV-cache prefix stability")
	}
	total := len(ev[0].Text) + len(ev[1].Text)
	if total > pipeline.DirectCorpusMaxBytes {
		t.Fatalf("total bytes %d exceeded DirectCorpusMaxBytes %d", total, pipeline.DirectCorpusMaxBytes)
	}
}

func TestCanReadDocumentACL_FailClosedOnEmptyACL(t *testing.T) {
	member := contracts.Principal{TenantID: "t1", WorkspaceID: "ws-1", Roles: []string{"member"}}
	if canReadDocumentACL(member, nil, false) {
		t.Fatalf("empty ACL must fail-closed for non-admin principal")
	}
	if canReadDocumentACL(member, []string{"admin"}, false) {
		t.Fatalf("admin-only ACL must deny member principal")
	}
	if !canReadDocumentACL(member, []string{"admin", "member"}, false) {
		t.Fatalf("matching role ACL must allow member principal")
	}
	if !canReadDocumentACL(member, nil, true) {
		t.Fatalf("full-access admin principal must still read empty ACL docs")
	}
}
