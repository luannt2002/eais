package retrieve

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestRetrievalFlightCoalescesStampede(t *testing.T) {
	cache := NewRetrievalCache(time.Minute, 64)
	var flight RetrievalFlight
	var calls atomic.Int32

	const workers = 16
	var wg sync.WaitGroup
	wg.Add(workers)
	for range workers {
		go func() {
			defer wg.Done()
			ev, rep, err := flight.Do(cache, "t1", "k-hot", func() ([]contracts.Evidence, contracts.RetrievalReport, error) {
				calls.Add(1)
				time.Sleep(15 * time.Millisecond)
				return []contracts.Evidence{{ID: "e1", Text: "policy"}}, contracts.RetrievalReport{Path: "hybrid"}, nil
			})
			if err != nil || len(ev) != 1 || ev[0].ID != "e1" || rep.Path != "hybrid" {
				t.Errorf("unexpected result: ev=%+v rep=%+v err=%v", ev, rep, err)
			}
		}()
	}
	wg.Wait()
	if calls.Load() != 1 {
		t.Fatalf("expected 1 coalesced retrieval call, got %d", calls.Load())
	}
}
