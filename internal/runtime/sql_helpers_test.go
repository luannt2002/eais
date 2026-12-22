package runtime

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/execution/nl2sql"
)

func TestIntrospectSchemaFromEnvCoalescesAndExpiresTTL(t *testing.T) {
	origFn := introspectFromEnvFunc
	origNow := defaultSchemaCache.now
	t.Cleanup(func() {
		introspectFromEnvFunc = origFn
		defaultSchemaCache.now = origNow
		ResetSchemaIntrospectCache()
	})
	ResetSchemaIntrospectCache()

	now := time.Date(2026, 12, 22, 10, 0, 0, 0, time.UTC)
	var nowMu sync.Mutex
	defaultSchemaCache.now = func() time.Time {
		nowMu.Lock()
		defer nowMu.Unlock()
		return now
	}

	var calls atomic.Int32
	gate := make(chan struct{})
	introspectFromEnvFunc = func(_ context.Context, envName string, tables []string) (nl2sql.SchemaSnapshot, error) {
		n := calls.Add(1)
		if n == 1 {
			<-gate
		}
		return nl2sql.SchemaSnapshot{CatalogName: envName, Tables: []nl2sql.TableSchema{{Name: tables[0]}}}, nil
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			tbls := []string{"orders", "customers"}
			if idx%2 == 1 {
				tbls = []string{" CUSTOMERS ", "orders"}
			}
			snap, err := IntrospectSchemaFromEnv(context.Background(), "TEST_SQL_DSN", tbls)
			if err != nil || snap.CatalogName != "TEST_SQL_DSN" {
				t.Errorf("unexpected result: snap=%+v err=%v", snap, err)
			}
		}(i)
	}
	time.Sleep(15 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 8 concurrent calls into 1, got %d", got)
	}

	if _, err := IntrospectSchemaFromEnv(context.Background(), "TEST_SQL_DSN", []string{"orders", "customers"}); err != nil {
		t.Fatalf("cached hit failed: %v", err)
	}
	if got := calls.Load(); got != 1 {
		t.Fatalf("expected TTL cache hit, got %d calls", got)
	}

	nowMu.Lock()
	now = now.Add(defaultSchemaIntrospectTTL + time.Second)
	nowMu.Unlock()

	if _, err := IntrospectSchemaFromEnv(context.Background(), "TEST_SQL_DSN", []string{"orders", "customers"}); err != nil {
		t.Fatalf("post-TTL reload failed: %v", err)
	}
	if got := calls.Load(); got != 2 {
		t.Fatalf("expected reload after TTL expiry, got %d calls", got)
	}
}

func TestIntrospectSchemaDoesNotCacheErrors(t *testing.T) {
	origFn := introspectFromEnvFunc
	t.Cleanup(func() {
		introspectFromEnvFunc = origFn
		ResetSchemaIntrospectCache()
	})
	ResetSchemaIntrospectCache()

	var calls atomic.Int32
	introspectFromEnvFunc = func(_ context.Context, _ string, _ []string) (nl2sql.SchemaSnapshot, error) {
		if calls.Add(1) == 1 {
			return nl2sql.SchemaSnapshot{}, errors.New("db unavailable")
		}
		return nl2sql.SchemaSnapshot{CatalogName: "recovered"}, nil
	}

	if _, err := IntrospectSchemaFromEnv(context.Background(), "ERR_DSN", []string{"orders"}); err == nil {
		t.Fatal("expected initial error")
	}
	snap, err := IntrospectSchemaFromEnv(context.Background(), "ERR_DSN", []string{"orders"})
	if err != nil || snap.CatalogName != "recovered" {
		t.Fatalf("expected retry after error without negative caching, got snap=%+v err=%v", snap, err)
	}
}
