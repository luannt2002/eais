package runtime

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

type fakeSQLPackReader struct {
	pack       nl2sql.SQLPack
	templates  []nl2sql.SQLReportTemplate
	sessions   map[string]nl2sql.SQLSessionState
	saveCalls  int
	auditCalls []string
}

func (f *fakeSQLPackReader) GetSQLPack(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID) (nl2sql.SQLPack, bool, error) {
	return f.pack, true, nil
}

func (f *fakeSQLPackReader) ListSQLTemplates(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error) {
	return f.templates, nil
}

func (f *fakeSQLPackReader) RecordSQLAudit(_ context.Context, _ contracts.TenantID, action, _ string, _ map[string]any, _ time.Time) {
	f.auditCalls = append(f.auditCalls, action)
}

type stubExecRunner struct {
	called int
	rows   []map[string]any
	err    error
}

func (r *stubExecRunner) QueryReadOnly(_ context.Context, _ string) ([]string, []map[string]any, error) {
	r.called++
	if r.err != nil {
		return nil, nil, r.err
	}
	return []string{"total"}, r.rows, nil
}

func (f *fakeSQLPackReader) GetSQLSession(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID, sessionID string) (nl2sql.SQLSessionState, bool, error) {
	st, ok := f.sessions[sessionID]
	return st, ok, nil
}

func (f *fakeSQLPackReader) SaveSQLSession(_ context.Context, _ contracts.TenantID, _ contracts.WorkspaceID, st nl2sql.SQLSessionState) error {
	if f.sessions == nil {
		f.sessions = map[string]nl2sql.SQLSessionState{}
	}
	f.sessions[st.SessionID] = st
	f.saveCalls++
	return nil
}

type fakeSQLGateway struct {
	sql string
}

func (g fakeSQLGateway) Generate(_ context.Context, _ models.Request) (contracts.Draft, error) {
	return contracts.Draft{Text: `{"sql":"` + g.sql + `"}`}, nil
}

func TestProjectDBExecutorPersistsSQLSession(t *testing.T) {
	reader := &fakeSQLPackReader{
		pack: nl2sql.SQLPack{
			Tenant:        "tenant-1",
			AllowedTables: []string{"bot"},
			TablesSemantic: []nl2sql.TableSchema{
				{
					Name:        "bot",
					Description: "Bot instances",
					Columns: []nl2sql.ColumnSchema{
						{Name: "id", DataType: "bigint"},
						{Name: "status", DataType: "text"},
						{Name: "channel_type", DataType: "text"},
					},
				},
			},
			Breakdown: &nl2sql.BreakdownSpec{
				Table: "bot",
				Label: "Bot",
				Dimensions: []nl2sql.DimensionSpec{
					{Column: "status", Label: "Theo trạng thái (status)"},
					{Column: "channel_type", Label: "Theo kênh (channel_type)"},
				},
			},
		},
		sessions: map[string]nl2sql.SQLSessionState{},
	}
	exec := &ProjectDBExecutor{
		st:    reader,
		model: fakeSQLGateway{sql: "SELECT status, COUNT(*) AS total FROM bot GROUP BY status"},
	}
	pr := contracts.Principal{
		ID:          "user-1",
		TenantID:    "tenant-1",
		WorkspaceID: "ws-1",
	}

	handled, reply1, err := exec.TryStructuredQuery(context.Background(), pr, "sess-1", "Tôi có bao nhiêu con bot?")
	if err != nil {
		t.Fatalf("turn 1 error: %v", err)
	}
	if !handled || reply1 == "" {
		t.Fatalf("expected turn 1 to be handled with clarification, got handled=%v reply=%q", handled, reply1)
	}
	st1, ok := reader.sessions["sess-1"]
	if !ok || st1.LastQuestion == "" {
		t.Fatalf("expected persisted session with LastQuestion, got ok=%v state=%+v", ok, st1)
	}

	handled2, reply2, err := exec.TryStructuredQuery(context.Background(), pr, "sess-1", "theo trạng thái")
	if err != nil {
		t.Fatalf("turn 2 error: %v", err)
	}
	if !handled2 || reply2 == "" {
		t.Fatalf("expected turn 2 to be handled, got handled=%v reply=%q", handled2, reply2)
	}
	st2 := reader.sessions["sess-1"]
	if st2.LastQuestion == "" {
		t.Fatalf("expected turn 2 to persist session state, got %+v", st2)
	}
	if reader.saveCalls < 2 {
		t.Fatalf("expected at least 2 SaveSQLSession calls, got %d", reader.saveCalls)
	}
}

func TestProjectDBExecutorRowScopeAndTemplateExecutionParity(t *testing.T) {
	reader := &fakeSQLPackReader{
		pack: nl2sql.SQLPack{
			Tenant:        "tenant-1",
			AllowedTables: []string{"bot"},
			RowScopeRules: []nl2sql.RowScopeRule{{Claim: "branch_id", Column: "bot.branch_id"}},
			TablesSemantic: []nl2sql.TableSchema{
				{Name: "bot", Columns: []nl2sql.ColumnSchema{{Name: "id", DataType: "bigint"}, {Name: "branch_id", DataType: "text"}}},
			},
		},
		templates: []nl2sql.SQLReportTemplate{
			{
				ID:            "cnt_bots",
				Name:          "dem bot",
				AllowedTables: []string{"bot"},
				SQLTemplate:   "SELECT COUNT(*) AS total FROM bot WHERE branch_id = 'HN'",
			},
		},
		sessions: map[string]nl2sql.SQLSessionState{},
	}
	runner := &stubExecRunner{rows: []map[string]any{{"total": 12}}}
	exec := &ProjectDBExecutor{
		st:     reader,
		model:  fakeSQLGateway{sql: "SELECT COUNT(*) AS total FROM bot"},
		audit:  reader,
		runner: runner,
	}
	pr := contracts.Principal{
		ID:          "user-1",
		TenantID:    "tenant-1",
		WorkspaceID: "ws-1",
		Attributes:  map[string]string{"branch_id": "HN"},
	}

	handled, ans, err := exec.TryStructuredQuery(context.Background(), pr, "s-row", "liệt kê tất cả bot")
	if err != nil || !handled || !strings.Contains(ans, "bị từ chối") {
		t.Fatalf("expected row_scope block with refusal message, got handled=%v ans=%q err=%v", handled, ans, err)
	}
	if len(reader.auditCalls) == 0 || reader.auditCalls[0] != "sql.plan.blocked" {
		t.Fatalf("expected sql.plan.blocked audit event, got %v", reader.auditCalls)
	}

	handledTpl, ansTpl, err := exec.TryStructuredQuery(context.Background(), pr, "s-tpl", "dem bot")
	if err != nil || !handledTpl || runner.called != 1 || !strings.Contains(ansTpl, "12") {
		t.Fatalf("expected template-first execution via runner, got handled=%v ans=%q called=%d err=%v", handledTpl, ansTpl, runner.called, err)
	}
}

func TestProjectDBExecutorScopeErrorsAndNoRawSQLLeak(t *testing.T) {
	reader := &fakeSQLPackReader{
		pack: nl2sql.SQLPack{
			Tenant:        "tenant-1",
			AllowedTables: []string{"bot"},
			TablesSemantic: []nl2sql.TableSchema{
				{Name: "bot", Columns: []nl2sql.ColumnSchema{{Name: "id", DataType: "bigint"}}},
			},
		},
		templates: []nl2sql.SQLReportTemplate{
			{
				ID:            "cnt_bots",
				Name:          "dem bot",
				AllowedTables: []string{"bot"},
				SQLTemplate:   "SELECT COUNT(*) AS total FROM bot",
			},
		},
		sessions: map[string]nl2sql.SQLSessionState{},
	}

	failRunner := &stubExecRunner{err: errors.New("connection refused")}
	exec := &ProjectDBExecutor{
		st:     reader,
		model:  fakeSQLGateway{sql: "SELECT COUNT(*) AS total FROM bot"},
		runner: failRunner,
	}

	deniedDelegated := contracts.Principal{
		ID:       "user-1",
		TenantID: "tenant-1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "ak-docs", Kind: contracts.PrincipalAgent, Scopes: []string{"documents.read"}},
	}
	handled, _, err := exec.TryStructuredQuery(context.Background(), deniedDelegated, "s-scope", "dem bot")
	if err != nil || handled || failRunner.called != 0 {
		t.Fatalf("expected delegated key without sql.read blocked, got handled=%v called=%d err=%v", handled, failRunner.called, err)
	}

	allowedDelegated := contracts.Principal{
		ID:       "user-1",
		TenantID: "tenant-1",
		Kind:     contracts.PrincipalUser,
		ActedBy:  &contracts.Actor{ID: "ak-sql", Kind: contracts.PrincipalAgent, Scopes: []string{"sql.read"}},
	}
	handledErr, _, qerr := exec.TryStructuredQuery(context.Background(), allowedDelegated, "s-err", "dem bot")
	if !handledErr || qerr == nil || !strings.Contains(qerr.Error(), "connection refused") {
		t.Fatalf("expected runner error propagated (not swallowed), got handled=%v err=%v", handledErr, qerr)
	}

	dryExec := &ProjectDBExecutor{
		st:    reader,
		model: fakeSQLGateway{sql: "SELECT COUNT(*) AS total FROM bot"},
	}
	handledReady, readyAns, err := dryExec.TryStructuredQuery(context.Background(), allowedDelegated, "s-ready", "bao nhieu bot")
	if err != nil || !handledReady {
		t.Fatalf("expected ready plan handled, got handled=%v err=%v", handledReady, err)
	}
	if strings.Contains(readyAns, "SQL:") || strings.Contains(readyAns, "SELECT COUNT") {
		t.Fatalf("must not leak raw SQL into chat answer, got %q", readyAns)
	}
}

type countingSQLGateway struct {
	calls atomic.Int64
}

func (g *countingSQLGateway) Generate(_ context.Context, _ models.Request) (contracts.Draft, error) {
	g.calls.Add(1)
	return contracts.Draft{Text: `{"sql":"SELECT 1"}`}, nil
}

type scopedStubRunner struct {
	mu     sync.Mutex
	called int
	bySQL  func(sql string) []map[string]any
}

func (r *scopedStubRunner) QueryReadOnly(_ context.Context, sql string) ([]string, []map[string]any, error) {
	r.mu.Lock()
	r.called++
	fn := r.bySQL
	r.mu.Unlock()
	if fn != nil {
		return []string{"total"}, fn(sql), nil
	}
	return []string{"total"}, []map[string]any{{"total": 1}}, nil
}

func (r *scopedStubRunner) calls() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.called
}

func TestProjectDBExecutorTemplateResultCacheSafetyAndInvalidation(t *testing.T) {
	reader := &fakeSQLPackReader{
		pack: nl2sql.SQLPack{
			Tenant:        "tenant-1",
			AllowedTables: []string{"orders"},
			RowScopeRules: []nl2sql.RowScopeRule{{Claim: "branch_id", Column: "orders.branch_id"}},
			TablesSemantic: []nl2sql.TableSchema{
				{Name: "orders", Columns: []nl2sql.ColumnSchema{{Name: "id", DataType: "bigint"}, {Name: "branch_id", DataType: "text"}}},
			},
		},
		templates: []nl2sql.SQLReportTemplate{
			{
				ID:                 "count_orders",
				Name:               "dem don hang",
				HumanLogicTemplate: "Tổng số đơn hàng chi nhánh {{branch_id}}",
				AllowedTables:      []string{"orders"},
				Parameters: []sqlguard.SQLTemplateParam{
					{Name: "branch_id", Type: "string", Required: true},
				},
				SQLTemplate: "SELECT COUNT(*) AS total FROM orders WHERE branch_id = '{{branch_id}}'",
			},
		},
		sessions: map[string]nl2sql.SQLSessionState{},
	}

	var curTimeMu sync.Mutex
	curTime := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	nowFn := func() time.Time {
		curTimeMu.Lock()
		defer curTimeMu.Unlock()
		return curTime
	}
	advance := func(d time.Duration) {
		curTimeMu.Lock()
		curTime = curTime.Add(d)
		curTimeMu.Unlock()
	}

	var rowCount atomic.Int64
	rowCount.Store(1)
	runner := &scopedStubRunner{
		bySQL: func(_ string) []map[string]any {
			n := int(rowCount.Load())
			rows := make([]map[string]any, n)
			for i := 0; i < n; i++ {
				rows[i] = map[string]any{"total": i + 1}
			}
			return rows
		},
	}
	gw := &countingSQLGateway{}
	exec := &ProjectDBExecutor{
		st:          reader,
		model:       gw,
		runner:      runner,
		resultCache: nl2sql.NewTemplateResultCache(60 * time.Second),
		now:         nowFn,
	}

	prHN := contracts.Principal{
		ID:          "user-hn",
		TenantID:    "tenant-1",
		WorkspaceID: "ws-1",
		Attributes:  map[string]string{"branch_id": "HN"},
	}
	prHCM := contracts.Principal{
		ID:          "user-hcm",
		TenantID:    "tenant-1",
		WorkspaceID: "ws-1",
		Attributes:  map[string]string{"branch_id": "HCM"},
	}

	handled, ans1, err := exec.TryStructuredQuery(context.Background(), prHN, "s1", "dem don hang")
	if err != nil || !handled || runner.calls() != 1 {
		t.Fatalf("first call failed: handled=%v ans=%q calls=%d err=%v", handled, ans1, runner.calls(), err)
	}
	if gw.calls.Load() != 0 {
		t.Fatalf("expected 0 LLM calls on template-first hit, got %d", gw.calls.Load())
	}

	start := time.Now()
	handled2, ans2, err := exec.TryStructuredQuery(context.Background(), prHN, "s1", "  DEM   DON  HANG ")
	elapsed := time.Since(start)
	if err != nil || !handled2 || ans2 != ans1 || runner.calls() != 1 {
		t.Fatalf("expected cache hit with 0 extra DB calls: handled=%v ans2=%q calls=%d err=%v", handled2, ans2, runner.calls(), err)
	}
	if gw.calls.Load() != 0 {
		t.Fatalf("expected 0 LLM calls on cache hit, got %d", gw.calls.Load())
	}
	if elapsed >= 10*time.Millisecond {
		t.Fatalf("expected cache hit latency < 10ms, got %v", elapsed)
	}

	rowCount.Store(3)
	handledHCM, ansHCM, err := exec.TryStructuredQuery(context.Background(), prHCM, "s2", "dem don hang")
	if err != nil || !handledHCM || runner.calls() != 2 || ansHCM == ans1 {
		t.Fatalf("different row_scope must never share cache: handled=%v ansHCM=%q ans1=%q calls=%d err=%v", handledHCM, ansHCM, ans1, runner.calls(), err)
	}

	advance(61 * time.Second)
	handledExp, ansExp, err := exec.TryStructuredQuery(context.Background(), prHN, "s1", "dem don hang")
	if err != nil || !handledExp || runner.calls() != 3 || ansExp == ans1 {
		t.Fatalf("expected re-query after TTL expiry: handled=%v ansExp=%q calls=%d err=%v", handledExp, ansExp, runner.calls(), err)
	}

	exec.InvalidateTenantCache("tenant-1")
	handledInv, _, err := exec.TryStructuredQuery(context.Background(), prHN, "s1", "dem don hang")
	if err != nil || !handledInv || runner.calls() != 4 {
		t.Fatalf("expected re-query after InvalidateTenantCache: handled=%v calls=%d err=%v", handledInv, runner.calls(), err)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			p := prHN
			if idx%2 == 1 {
				p = prHCM
			}
			for j := 0; j < 20; j++ {
				_, _, _ = exec.TryStructuredQuery(context.Background(), p, "s-race", "dem don hang")
				if j == 10 {
					exec.InvalidateScopeCache("tenant-1", "ws-1")
				}
			}
		}(i)
	}
	wg.Wait()
}
