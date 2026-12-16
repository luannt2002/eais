package pgstore

import (
	"context"
	"os"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/execution/sqlguard"
)

func TestIntrospectSchemaRejectsInvalidEnvNameAndSuperuser(t *testing.T) {
	if _, err := IntrospectSchemaFromEnv(context.Background(), "postgres://user:pass@localhost/db", []string{"orders"}); err == nil {
		t.Fatalf("expected error when raw DSN is passed instead of ENV name")
	}
	if adminDSN := strings.TrimSpace(os.Getenv("EAIS_PG_ADMIN_DSN")); adminDSN != "" {
		t.Setenv("EAIS_TEST_ADMIN_NL2SQL_DSN", adminDSN)
		if _, err := IntrospectSchemaFromEnv(context.Background(), "EAIS_TEST_ADMIN_NL2SQL_DSN", []string{"eais_documents"}); err == nil {
			t.Fatalf("expected rolsuper/BYPASSRLS role to be rejected")
		}
	}
}

func TestIntrospectSchemaAndReadOnlyRunnerLivePG(t *testing.T) {
	appDSN := strings.TrimSpace(os.Getenv("EAIS_PG_DSN"))
	if appDSN == "" {
		t.Skip("EAIS_PG_DSN not set")
	}
	t.Setenv("EAIS_TEST_RO_NL2SQL_DSN", appDSN)

	snap, err := IntrospectSchemaFromEnv(context.Background(), "EAIS_TEST_RO_NL2SQL_DSN", []string{"eais_tenants", "eais_documents"})
	if err != nil {
		t.Fatalf("IntrospectSchemaFromEnv: %v", err)
	}
	if len(snap.Tables) == 0 {
		t.Fatalf("expected introspected tables from live PG, got 0")
	}

	merged := sqlguard.MergeSchemaSemantic(snap, sqlguard.SchemaSnapshot{
		CatalogName:   "EAIS Core",
		BusinessRules: []string{"Count active documents only"},
	})
	if merged.CatalogName != "EAIS Core" || len(merged.BusinessRules) != 1 {
		t.Fatalf("unexpected merged semantic snapshot: %+v", merged)
	}

	runner := ReadOnlySQLRunner{DSNEnv: "EAIS_TEST_RO_NL2SQL_DSN"}
	cols, rows, err := runner.QueryReadOnly(context.Background(), "SELECT COUNT(*) AS doc_count FROM eais_documents")
	if err != nil {
		t.Fatalf("QueryReadOnly SELECT: %v", err)
	}
	if len(cols) != 1 || cols[0] != "doc_count" || len(rows) != 1 {
		t.Fatalf("unexpected QueryReadOnly result: cols=%v rows=%v", cols, rows)
	}

	if _, _, err := runner.QueryReadOnly(context.Background(), "DELETE FROM eais_documents"); err == nil {
		t.Fatalf("expected pgx.ReadOnly transaction to reject DELETE")
	}
}

func TestIntrospectSchemaCacheCoalescesConcurrentCalls(t *testing.T) {
	cache := &schemaSingleflightCache{
		items:    map[string]cachedSchema{},
		inflight: map[string]*inflightSchema{},
	}
	var calls atomic.Int32
	gate := make(chan struct{})
	const workers = 12
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			snap, err := cache.getOrLoad("EAIS_WORKGPT_RO_DSN|bot,user", time.Now(), func() (sqlguard.SchemaSnapshot, error) {
				calls.Add(1)
				<-gate
				return sqlguard.SchemaSnapshot{CatalogName: "workgpt"}, nil
			})
			if err != nil || snap.CatalogName != "workgpt" {
				t.Errorf("unexpected result: snap=%+v err=%v", snap, err)
			}
		}()
	}
	time.Sleep(15 * time.Millisecond)
	close(gate)
	wg.Wait()

	if got := calls.Load(); got != 1 {
		t.Fatalf("expected singleflight to coalesce 12 concurrent calls into 1, got %d", got)
	}
	snap, err := cache.getOrLoad("EAIS_WORKGPT_RO_DSN|bot,user", time.Now(), func() (sqlguard.SchemaSnapshot, error) {
		calls.Add(1)
		return sqlguard.SchemaSnapshot{}, nil
	})
	if err != nil || snap.CatalogName != "workgpt" || calls.Load() != 1 {
		t.Fatalf("expected TTL cache hit without reload, got calls=%d snap=%+v err=%v", calls.Load(), snap, err)
	}
}
