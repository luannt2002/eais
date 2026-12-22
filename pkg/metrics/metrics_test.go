package metrics

import (
	"fmt"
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

func TestMetricsEdgeBranchesAndFormatPrometheusAll(t *testing.T) {
	var nilAgg *Aggregator
	nilAgg.Record("OK", time.Millisecond, false)
	if snap := nilAgg.Snapshot(); snap.TotalRequests != 0 || snap.ByOutcome == nil {
		t.Fatalf("nil Aggregator snapshot mismatch: %+v", snap)
	}

	agg := NewAggregator(0)
	agg.Record("NEG", -5*time.Millisecond, true)
	if snap := agg.Snapshot(); snap.P50LatencyMs != 0 || snap.ErrorRate != 1 {
		t.Fatalf("negative latency should clamp to 0: %+v", snap)
	}

	if got := percentile(nil, 0.5); got != 0 {
		t.Fatalf("empty percentile=%v want 0", got)
	}
	if got := percentile([]float64{10, 20, 30}, 0); got != 10 {
		t.Fatalf("p<=0 got %v want 10", got)
	}
	if got := percentile([]float64{10, 20, 30}, 1.5); got != 30 {
		t.Fatalf("p>=1 got %v want 30", got)
	}

	var nilReg *TenantRegistry
	nilReg.Record("t1", "OK", time.Millisecond, false)
	if len(nilReg.SnapshotAll()) != 0 || nilReg.Snapshot("t1").TotalRequests != 0 {
		t.Fatal("nil TenantRegistry must return empty snapshots")
	}

	reg := NewTenantRegistry(0)
	reg.Record("", "OK", time.Millisecond, false)
	if reg.Snapshot("missing").TotalRequests != 0 {
		t.Fatal("missing tenant must return zero snapshot")
	}
	reg.Record("t-b", "RESOLVED", 20*time.Millisecond, false)
	reg.Record("t-a", "BLOCKED", 10*time.Millisecond, true)
	all := reg.SnapshotAll()
	if len(all) != 2 || all["t-a"].ErrorCount != 1 || all["t-b"].TotalRequests != 1 {
		t.Fatalf("SnapshotAll mismatch: %+v", all)
	}
	promAll := FormatPrometheusAll(all)
	if !strings.Contains(promAll, `eais_requests_total{tenant="t-a"} 1`) ||
		!strings.Contains(promAll, `eais_outcomes_total{tenant="t-b",outcome="RESOLVED"} 1`) {
		t.Fatalf("unexpected FormatPrometheusAll:\n%s", promAll)
	}

	capReg := NewTenantRegistry(2)
	for i := 0; i < maxTrackedTenants+5; i++ {
		capReg.Record(fmt.Sprintf("tenant-%04d", i), "OK", time.Millisecond, false)
	}
	if got := len(capReg.SnapshotAll()); got != maxTrackedTenants {
		t.Fatalf("expected tenant cap %d, got %d", maxTrackedTenants, got)
	}
}
