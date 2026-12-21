package metrics

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestAggregatorPercentilesAndErrorRate(t *testing.T) {
	agg := NewAggregator(10)
	for i := 1; i <= 10; i++ {
		agg.Record("ANSWERED", time.Duration(i*10)*time.Millisecond, i > 8)
	}
	snap := agg.Snapshot()
	if snap.TotalRequests != 10 || snap.ErrorCount != 2 {
		t.Fatalf("unexpected totals: %+v", snap)
	}
	if snap.P50LatencyMs != 50 || snap.P95LatencyMs != 100 {
		t.Fatalf("unexpected percentiles: p50=%.1f p95=%.1f", snap.P50LatencyMs, snap.P95LatencyMs)
	}
	if snap.ByOutcome["ANSWERED"] != 10 {
		t.Fatalf("unexpected by_outcome: %+v", snap.ByOutcome)
	}
}

func TestAggregatorRingBufferAndConcurrency(t *testing.T) {
	agg := NewAggregator(4)
	var wg sync.WaitGroup
	for g := 0; g < 8; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 20; i++ {
				agg.Record("OK", 5*time.Millisecond, false)
			}
		}()
	}
	wg.Wait()
	snap := agg.Snapshot()
	if snap.TotalRequests != 160 || snap.P95LatencyMs != 5 {
		t.Fatalf("unexpected concurrent ring snapshot: %+v", snap)
	}
}

func TestTenantRegistryAndPrometheusEscape(t *testing.T) {
	reg := NewTenantRegistry(8)
	reg.Record(`acme\ops`, "RESOLVED", 15*time.Millisecond, false)
	reg.Record(`acme\ops`, `ERR"1`, 45*time.Millisecond, true)
	snap := reg.Snapshot(`acme\ops`)
	if snap.TotalRequests != 2 || snap.ErrorCount != 1 {
		t.Fatalf("unexpected tenant metrics snapshot: %+v", snap)
	}
	prom := FormatPrometheus(`acme\ops`, snap)
	if !strings.Contains(prom, `tenant="acme\\ops"`) {
		t.Fatalf("expected single-escaped backslash in Prometheus label, got:\n%s", prom)
	}
	if strings.Contains(prom, `acme\\\\ops`) {
		t.Fatalf("unexpected double-escaped backslash in Prometheus output:\n%s", prom)
	}
	if !strings.Contains(prom, `outcome="ERR\"1"`) {
		t.Fatalf("expected escaped quote in Prometheus outcome label, got:\n%s", prom)
	}
}
