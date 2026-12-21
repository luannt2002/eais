package sqlagent

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/execution/nl2sql"
)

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
			snap, err := cache.getOrLoad("EAIS_WORKGPT_RO_DSN|bot,user", time.Now(), func() (nl2sql.SchemaSnapshot, error) {
				calls.Add(1)
				<-gate
				return nl2sql.SchemaSnapshot{CatalogName: "workgpt"}, nil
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
	snap, err := cache.getOrLoad("EAIS_WORKGPT_RO_DSN|bot,user", time.Now(), func() (nl2sql.SchemaSnapshot, error) {
		calls.Add(1)
		return nl2sql.SchemaSnapshot{}, nil
	})
	if err != nil || snap.CatalogName != "workgpt" || calls.Load() != 1 {
		t.Fatalf("expected TTL cache hit without reload, got calls=%d snap=%+v err=%v", calls.Load(), snap, err)
	}
}
