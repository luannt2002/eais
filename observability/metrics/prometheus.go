package metrics

import (
	"fmt"
	"slices"
	"strings"
)

var promLabelReplacer = strings.NewReplacer("\\", "\\\\", "\n", " ", "\r", " ", "\"", "\\\"")

func FormatPrometheus(tenantID string, snap Snapshot) string {
	var b strings.Builder
	tid := promLabelReplacer.Replace(tenantID)
	fmt.Fprintf(&b, "# HELP eais_requests_total Total handled requests for tenant.\n")
	fmt.Fprintf(&b, "# TYPE eais_requests_total counter\n")
	fmt.Fprintf(&b, "eais_requests_total{tenant=\"%s\"} %d\n", tid, snap.TotalRequests)
	fmt.Fprintf(&b, "# HELP eais_errors_total Total errored requests for tenant.\n")
	fmt.Fprintf(&b, "# TYPE eais_errors_total counter\n")
	fmt.Fprintf(&b, "eais_errors_total{tenant=\"%s\"} %d\n", tid, snap.ErrorCount)
	fmt.Fprintf(&b, "# HELP eais_latency_ms Request latency percentiles in milliseconds.\n")
	fmt.Fprintf(&b, "# TYPE eais_latency_ms gauge\n")
	fmt.Fprintf(&b, "eais_latency_ms{tenant=\"%s\",quantile=\"0.5\"} %.3f\n", tid, snap.P50LatencyMs)
	fmt.Fprintf(&b, "eais_latency_ms{tenant=\"%s\",quantile=\"0.95\"} %.3f\n", tid, snap.P95LatencyMs)
	if len(snap.ByOutcome) > 0 {
		keys := make([]string, 0, len(snap.ByOutcome))
		for k := range snap.ByOutcome {
			keys = append(keys, k)
		}
		slices.Sort(keys)
		fmt.Fprintf(&b, "# HELP eais_outcomes_total Requests by outcome for tenant.\n")
		fmt.Fprintf(&b, "# TYPE eais_outcomes_total counter\n")
		for _, k := range keys {
			fmt.Fprintf(&b, "eais_outcomes_total{tenant=\"%s\",outcome=\"%s\"} %d\n", tid, promLabelReplacer.Replace(k), snap.ByOutcome[k])
		}
	}
	return b.String()
}

func FormatPrometheusAll(snaps map[string]Snapshot) string {
	var b strings.Builder
	tenants := make([]string, 0, len(snaps))
	for t := range snaps {
		tenants = append(tenants, t)
	}
	slices.Sort(tenants)
	fmt.Fprintf(&b, "# HELP eais_requests_total Total handled requests for tenant.\n")
	fmt.Fprintf(&b, "# TYPE eais_requests_total counter\n")
	for _, t := range tenants {
		fmt.Fprintf(&b, "eais_requests_total{tenant=\"%s\"} %d\n", promLabelReplacer.Replace(t), snaps[t].TotalRequests)
	}
	fmt.Fprintf(&b, "# HELP eais_errors_total Total errored requests for tenant.\n")
	fmt.Fprintf(&b, "# TYPE eais_errors_total counter\n")
	for _, t := range tenants {
		fmt.Fprintf(&b, "eais_errors_total{tenant=\"%s\"} %d\n", promLabelReplacer.Replace(t), snaps[t].ErrorCount)
	}
	fmt.Fprintf(&b, "# HELP eais_latency_ms Request latency percentiles in milliseconds.\n")
	fmt.Fprintf(&b, "# TYPE eais_latency_ms gauge\n")
	for _, t := range tenants {
		tid := promLabelReplacer.Replace(t)
		fmt.Fprintf(&b, "eais_latency_ms{tenant=\"%s\",quantile=\"0.5\"} %.3f\n", tid, snaps[t].P50LatencyMs)
		fmt.Fprintf(&b, "eais_latency_ms{tenant=\"%s\",quantile=\"0.95\"} %.3f\n", tid, snaps[t].P95LatencyMs)
	}
	hasOutcomes := false
	for _, t := range tenants {
		if len(snaps[t].ByOutcome) > 0 {
			hasOutcomes = true
			break
		}
	}
	if hasOutcomes {
		fmt.Fprintf(&b, "# HELP eais_outcomes_total Requests by outcome for tenant.\n")
		fmt.Fprintf(&b, "# TYPE eais_outcomes_total counter\n")
		for _, t := range tenants {
			tid := promLabelReplacer.Replace(t)
			snap := snaps[t]
			keys := make([]string, 0, len(snap.ByOutcome))
			for k := range snap.ByOutcome {
				keys = append(keys, k)
			}
			slices.Sort(keys)
			for _, k := range keys {
				fmt.Fprintf(&b, "eais_outcomes_total{tenant=\"%s\",outcome=\"%s\"} %d\n", tid, promLabelReplacer.Replace(k), snap.ByOutcome[k])
			}
		}
	}
	return b.String()
}
