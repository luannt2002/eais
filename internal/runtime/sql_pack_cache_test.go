package runtime

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
)

type countingSQLPackStore struct {
	packCalls     atomic.Int32
	templateCalls atomic.Int32
	pack          nl2sql.SQLPack
	templates     []nl2sql.SQLReportTemplate
	templateErr   error
}

func (s *countingSQLPackStore) GetSQLPack(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID) (nl2sql.SQLPack, bool, error) {
	s.packCalls.Add(1)
	return s.pack, true, nil
}

func (s *countingSQLPackStore) ListSQLTemplates(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error) {
	s.templateCalls.Add(1)
	if s.templateErr != nil {
		return nil, s.templateErr
	}
	return s.templates, nil
}

func (s *countingSQLPackStore) GetSQLSession(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID, _ string) (nl2sql.SQLSessionState, bool, error) {
	return nl2sql.SQLSessionState{}, false, nil
}

func (s *countingSQLPackStore) SaveSQLSession(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID, _ nl2sql.SQLSessionState) error {
	return nil
}

func TestProjectDBExecutorReusesPackAndTemplatesAcrossPreferAndTry(t *testing.T) {
	st := &countingSQLPackStore{
		pack: nl2sql.SQLPack{
			AllowedTables: []string{"orders"},
		},
		templates: []nl2sql.SQLReportTemplate{
			{
				ID:            "tpl-orders",
				Name:          "dem don hang",
				AllowedTables: []string{"orders"},
				SQLTemplate:   "SELECT COUNT(*) AS cnt FROM orders",
			},
		},
	}
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	exec := &ProjectDBExecutor{
		st:          st,
		runner:      &stubExecRunner{rows: []map[string]any{{"cnt": 7}}},
		packCache:   newSQLPackCache(15 * time.Second),
		resultCache: nl2sql.NewTemplateResultCache(time.Minute),
		now:         func() time.Time { return now },
	}
	pr := contracts.Principal{ID: "u1", TenantID: "t1", WorkspaceID: "ws1"}

	if !exec.ShouldPreferStructuredQuery(context.Background(), pr, "dem don hang") {
		t.Fatal("expected ShouldPreferStructuredQuery to match template")
	}
	handled, ans, err := exec.TryStructuredQuery(context.Background(), pr, "s1", "dem don hang")
	if err != nil || !handled || ans == "" {
		t.Fatalf("expected TryStructuredQuery handled, got handled=%v ans=%q err=%v", handled, ans, err)
	}
	if st.packCalls.Load() != 1 || st.templateCalls.Load() != 1 {
		t.Fatalf("expected 1 GetSQLPack and 1 ListSQLTemplates call across Prefer+Try, got pack=%d tpl=%d",
			st.packCalls.Load(), st.templateCalls.Load())
	}

	exec.InvalidateScopeCache("t1", "ws1")
	if !exec.ShouldPreferStructuredQuery(context.Background(), pr, "dem don hang") {
		t.Fatal("expected reload after InvalidateScopeCache")
	}
	if st.packCalls.Load() != 2 || st.templateCalls.Load() != 2 {
		t.Fatalf("expected cache reload after invalidation, got pack=%d tpl=%d",
			st.packCalls.Load(), st.templateCalls.Load())
	}
}

func TestSQLPackCacheDoesNotCacheTemplateListError(t *testing.T) {
	st := &countingSQLPackStore{
		pack:        nl2sql.SQLPack{AllowedTables: []string{"orders"}},
		templateErr: errors.New("pg transient error"),
	}
	cache := newSQLPackCache(15 * time.Second)
	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)

	if _, _, _, err := cache.load(context.Background(), st, "t1", "ws1", now); err == nil {
		t.Fatal("expected error when ListSQLTemplates fails")
	}
	st.templateErr = nil
	st.templates = []nl2sql.SQLReportTemplate{{ID: "tpl-1", Name: "dem don"}}

	_, found, tpls, err := cache.load(context.Background(), st, "t1", "ws1", now.Add(time.Second))
	if err != nil || !found || len(tpls) != 1 {
		t.Fatalf("expected fresh load after transient error, got found=%v len=%d err=%v", found, len(tpls), err)
	}
	if st.templateCalls.Load() != 2 {
		t.Fatalf("expected 2 ListSQLTemplates calls (error must not be cached), got %d", st.templateCalls.Load())
	}
}
