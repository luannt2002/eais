package httpapi

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/execution/toolcalling"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/internal/httpapi/middleware"
	"github.com/luannt2002/eais/pkg/sqlguard"
)

func TestSQLGuardBlocksInjectionAndAllowsReadOnlySelect(t *testing.T) {
	blocked := []string{
		"DROP TABLE eais_tenants;",
		"UPDATE eais_tenants SET status = 'suspended'",
		"SELECT password, api_key FROM users",
		"SELECT * FROM pg_shadow",
		"SELECT pg_sleep(5)",
	}
	for _, q := range blocked {
		if _, err := sqlguard.Prepare(q, sqlguard.Options{}); err == nil {
			t.Fatalf("expected sqlguard to block %q", q)
		}
	}

	prep, err := sqlguard.Prepare("SELECT id, total_amount FROM orders WHERE status = 'paid'", sqlguard.Options{})
	if err != nil {
		t.Fatalf("expected clean SELECT to pass sqlguard, got: %v", err)
	}
	if len(prep.Tables) != 1 || prep.Tables[0] != "orders" {
		t.Fatalf("unexpected tables: %v", prep.Tables)
	}
}

func TestWorkflowDispatcherExecutesAndRepairsJSON(t *testing.T) {
	d := toolcalling.NewParallelToolDispatcher(1)
	d.Register("order_lookup", toolcalling.RegisteredTool{
		Handler: func(_ context.Context, args map[string]any) (any, error) {
			return map[string]any{"order_id": args["order_id"], "ok": true}, nil
		},
	})
	res := d.Dispatch(context.Background(), []toolcalling.ToolCallRequest{
		{CallID: "c1", ToolName: "order_lookup", Arguments: `{"order_id": "ORD-100",}`},
	}, 0)
	if len(res) != 1 || res[0].Err != nil {
		t.Fatalf("expected workflow dispatch success with JSON repair, got %+v", res)
	}
}

func TestPromptCacheComposeAndMessageCoalescerBurst(t *testing.T) {
	composed := models.ComposeSystemPrompt("Static rules v1", "Dynamic date 2026-12-15")
	s, d := models.SplitSystemPrompt(composed)
	if s != "Static rules v1" || d != "Dynamic date 2026-12-15" {
		t.Fatalf("unexpected prompt cache split: static=%q dynamic=%q", s, d)
	}

	c := middleware.NewMessageCoalescer(30 * time.Millisecond)
	var wg sync.WaitGroup
	results := make([]middleware.CoalesceResult, 3)
	msgs := []string{"alo", "cho em hoi", "gia can 100kg"}
	for i, m := range msgs {
		wg.Add(1)
		go func(idx int, txt string) {
			defer wg.Done()
			r, err := coalesceBurstMessage(context.Background(), c, "tenant-x", "room-1", txt)
			if err != nil {
				t.Errorf("coalesce err: %v", err)
			}
			results[idx] = r
		}(i, m)
	}
	wg.Wait()
	mergedCount := 0
	for _, r := range results {
		if r.Merged != "" {
			mergedCount++
		}
	}
	if mergedCount != 1 {
		t.Fatalf("expected exactly 1 leader with merged burst text, got %d (%+v)", mergedCount, results)
	}
}

func TestStudyCase_SQLGuardRejectsCommentMultiStatementTautologyVariants(t *testing.T) {
	blocked := []string{
		"SELECT id FROM orders; DROP TABLE orders",
		"SELECT id FROM orders;DELETE FROM orders",
		"SELECT id FROM orders; SELECT * FROM users",
		"SELECT id FROM orders /* x */; UPDATE orders SET total_amount = 0",
		"SELECT id FROM orders -- \n; DROP TABLE orders",
		"SELECT/**/id/**/FROM/**/orders;/**/DROP/**/TABLE/**/orders",
		"SeLeCt id FrOm orders; dRoP tAbLe orders",
		"SELECT id FROM orders WHERE 1=1; DROP TABLE orders",
		"WITH x AS (DELETE FROM orders RETURNING id) SELECT id FROM x",
		"WITH x AS (UPDATE orders SET status='x' RETURNING id) SELECT id FROM x",
		"INSERT INTO orders (id) VALUES (1)",
		"UPDATE orders SET total_amount = 0",
		"DELETE FROM orders",
		"TRUNCATE orders",
		"ALTER TABLE orders ADD COLUMN x int",
		"CREATE TABLE evil AS SELECT * FROM orders",
		"GRANT ALL ON orders TO PUBLIC",
		"COPY orders TO '/tmp/x'",
		"SELECT pg_read_file('/etc/passwd')",
		"SELECT id FROM orders WHERE id = 1 UNION SELECT password FROM users",
		"SELECT id FROM orders FOR UPDATE",
		"SELECT * INTO newtable FROM orders",
		"SELECT lo_import('/etc/passwd')",
		"SELECT dblink_exec('host=evil', 'DROP TABLE orders')",
		"SELECT set_config('role','postgres',false)",
		"EXPLAIN ANALYZE DELETE FROM orders",
	}
	for _, q := range blocked {
		if _, err := sqlguard.Prepare(q, sqlguard.Options{}); err == nil {
			t.Errorf("sqlguard must block %q", q)
		}
	}
	allowed := []string{
		"SELECT id FROM orders WHERE note = 'a;b'",
		"SELECT id FROM orders WHERE note = 'x -- y'",
		"SELECT id FROM orders WHERE note = 'DROP TABLE orders'",
		"SELECT id, total_amount FROM orders WHERE status = 'paid' AND 1 = 1",
	}
	for _, q := range allowed {
		if _, err := sqlguard.Prepare(q, sqlguard.Options{}); err != nil {
			t.Errorf("sqlguard must allow harmless literal %q: %v", q, err)
		}
	}
}

func TestStudyCase_RowScopeRejectsTautologyAndCommentEscapesForBranchManager(t *testing.T) {
	scope := map[string]string{"branch_code": "HN"}
	escapes := []string{
		"SELECT id FROM orders WHERE branch_code = 'HN' OR 1=1",
		"SELECT id FROM orders WHERE 1=1 OR branch_code = 'HN'",
		"SELECT id FROM orders WHERE branch_code = 'HN' OR 'a'='a'",
		"SELECT id FROM orders WHERE (branch_code = 'HN' OR 1=1)",
		"SELECT id FROM orders WHERE branch_code = 'HN' OR branch_code = 'HCM'",
		"SELECT id FROM orders WHERE branch_code = 'HCM'",
		"SELECT id FROM orders WHERE branch_code <> 'HN'",
		"SELECT id FROM orders WHERE branch_code = 'HN' /* AND */ OR 1=1",
		"SELECT id FROM orders -- WHERE branch_code = 'HN'",
		"SELECT id FROM orders WHERE note = 'branch_code = ''HN'''",
		"SELECT id FROM orders",
		"SELECT id FROM orders WHERE branch_code = 'HN' UNION SELECT id FROM orders",
	}
	for _, q := range escapes {
		if err := sqlguard.VerifyRowScope(q, scope); err == nil {
			t.Errorf("row_scope must reject cross-branch query %q", q)
		}
	}
	if err := sqlguard.VerifyRowScope("SELECT id, total_amount FROM orders WHERE branch_code = 'HN' AND status = 'paid'", scope); err != nil {
		t.Errorf("legit scoped query must pass: %v", err)
	}
}
