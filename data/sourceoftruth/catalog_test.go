package sourceoftruth

import (
	"context"
	"github.com/luannt2002/eais/core/contracts"
	"slices"
	"testing"
	"time"
)

func TestSourceOfTruthCatalogAndErrorEdgeCases(t *testing.T) {
	var nilCat *Catalog
	if got := nilCat.SourceLabel("fuel", "erp"); got != "erp" {
		t.Fatalf("nil Catalog.SourceLabel = %q", got)
	}

	cat, err := Compile(
		[]MetricDef{
			{
				ID: "fuel_issued", Label: "Dầu cấp", Unit: "L", EntityTypes: []string{"equipment"}, Min: "0", Max: "10000",
				Sources: []SourceRank{{Type: "warehouse", Authority: 1, Label: "Phiếu kho"}},
			},
			{
				ID: "hours_worked", Label: "Giờ chạy", Unit: "h", EntityTypes: []string{"equipment"},
				Sources: []SourceRank{{Type: "sensor", Authority: 1}},
			},
		},
		nil,
		func(u string) bool { return u == "L" || u == "h" },
	)
	if err != nil {
		t.Fatal(err)
	}
	if ids := cat.MetricIDs(); !slices.Equal(ids, []string{"fuel_issued", "hours_worked"}) {
		t.Fatalf("MetricIDs = %v", ids)
	}
	if lbl := cat.SourceLabel("fuel_issued", "warehouse"); lbl != "Phiếu kho" {
		t.Fatalf("SourceLabel = %q", lbl)
	}
	if lbl := cat.SourceLabel("fuel_issued", "unknown"); lbl != "unknown" {
		t.Fatalf("SourceLabel fallback = %q", lbl)
	}

	def, _ := cat.Metric("fuel_issued")
	if err := def.InRange("500"); err != nil {
		t.Fatalf("InRange valid = %v", err)
	}
	if err := def.InRange("-1"); err == nil {
		t.Error("InRange below min should error")
	}
	if err := def.InRange("10001"); err == nil {
		t.Error("InRange above max should error")
	}
	if err := def.InRange("not-a-num"); err == nil {
		t.Error("InRange non-numeric should error")
	}

	now := time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC)
	if _, err := cat.Derive(context.Background(), MemoryStore{}, "missing", nil, now, now); err == nil {
		t.Error("Derive unknown metric should error")
	}
	if _, err := cat.Compare(context.Background(), MemoryStore{}, "fuel_issued", "hours_worked", nil, now, now); err == nil {
		t.Error("Compare different units should error")
	}
	if _, err := cat.Compare(context.Background(), MemoryStore{}, "fuel_issued", "missing", nil, now, now); err == nil {
		t.Error("Compare unknown metric should error")
	}
}

func TestSourceOfTruthBoundsDerivedCollisionsCalendarAndTieBreak(t *testing.T) {
	unitOK := func(u string) bool { return u == "L" || u == "kg" }
	baseMetrics := []MetricDef{
		{ID: "plan", Label: "Plan", Unit: "L", Aggregate: AggSum, EntityTypes: []string{"equipment"}, Sources: []SourceRank{{Type: "erp", Authority: 1}}},
		{ID: "actual", Label: "Actual", Unit: "L", Aggregate: AggSum, EntityTypes: []string{"equipment"}, Sources: []SourceRank{{Type: "iot", Authority: 1}}},
	}

	if _, err := Compile([]MetricDef{{ID: "m1", Unit: "L", Aggregate: AggSum, EntityTypes: []string{"equipment"}, Sources: []SourceRank{{Type: "erp", Authority: 1}}}}, nil, unitOK); err == nil {
		t.Fatal("missing label must be rejected")
	}
	if _, err := Compile([]MetricDef{{ID: "m1", Label: "M1", Unit: "L", Aggregate: AggSum, Sources: []SourceRank{{Type: "erp", Authority: 1}}}}, nil, unitOK); err == nil {
		t.Fatal("missing entity_types must be rejected")
	}
	if _, err := Compile([]MetricDef{{ID: "m1", Label: "M1", Unit: "L", Aggregate: AggSum, EntityTypes: []string{"equipment"}, Tolerance: "-1", Sources: []SourceRank{{Type: "erp", Authority: 1}}}}, nil, unitOK); err == nil {
		t.Fatal("negative tolerance must be rejected")
	}
	if _, err := Compile([]MetricDef{{ID: "m1", Label: "M1", Unit: "L", Aggregate: AggSum, EntityTypes: []string{"equipment"}, Min: "100", Max: "10", Sources: []SourceRank{{Type: "erp", Authority: 1}}}}, nil, unitOK); err == nil {
		t.Fatal("min > max must be rejected")
	}
	if _, err := Compile(baseMetrics, []DerivedDef{{ID: "plan", Left: "actual", Right: "plan", Op: OpSubtract}}, unitOK); err == nil {
		t.Fatal("derived ID colliding with metric ID must be rejected")
	}
	if _, err := Compile(baseMetrics, []DerivedDef{
		{ID: "diff", Left: "actual", Right: "plan", Op: OpSubtract},
		{ID: "diff", Left: "actual", Right: "plan", Op: OpSubtract},
	}, unitOK); err == nil {
		t.Fatal("duplicate derived ID must be rejected")
	}

	cat, err := Compile(baseMetrics, []DerivedDef{{ID: "diff", Label: "Diff", Left: "actual", Right: "plan", Op: OpSubtract}}, unitOK)
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	if d, ok := cat.Derived("diff"); !ok || d.ID != "diff" {
		t.Fatalf("Derived('diff') = %+v, %v", d, ok)
	}
	uncompiled := MetricDef{Sources: []SourceRank{{Type: "erp", Authority: 2}}}
	if got := uncompiled.authorityOf("erp"); got != 2 {
		t.Fatalf("uncompiled authorityOf(erp) = %d, want 2", got)
	}
	if got := uncompiled.authorityOf("unknown"); got != unknownAuthority {
		t.Fatalf("uncompiled authorityOf(unknown) = %d, want %d", got, unknownAuthority)
	}

	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	sameObs := time.Date(2026, 12, 11, 14, 30, 0, 0, time.UTC)
	store := MemoryStore{
		{ID: "f-2", Metric: "actual", EntityID: "E-1", OccurredOn: sameObs, Value: contracts.Value{Kind: contracts.ValueQuantity, Number: "120", Unit: "L"}, Source: Observation{ID: "s2", SourceType: "iot", ObservedAt: sameObs}},
		{ID: "f-1", Metric: "plan", EntityID: "E-1", OccurredOn: sameObs, Value: contracts.Value{Kind: contracts.ValueQuantity, Number: "100", Unit: "L"}, Source: Observation{ID: "s1", SourceType: "erp", ObservedAt: sameObs}},
	}
	res, err := cat.Derive(context.Background(), store, "diff", []string{"E-1"}, day, day)
	if err != nil {
		t.Fatalf("Derive: %v", err)
	}
	if res.Total == nil || res.Total.Number != "20" {
		t.Fatalf("expected Derive total 20 on same calendar day with 14:30 timestamp, got %+v", res.Total)
	}
	if len(res.UsedSources) != 2 {
		t.Fatalf("expected merged UsedSources from both operands, got %v", res.UsedSources)
	}
}

func TestReconcileGroupApproxDoesNotPolluteHigherAuthorityExact(t *testing.T) {
	cat, err := Compile([]MetricDef{
		{ID: "rev", Label: "Revenue", Unit: "VND", Aggregate: AggSum, EntityTypes: []string{"branch"}, Tolerance: "0", Sources: []SourceRank{{Type: "erp", Authority: 1}, {Type: "draft", Authority: 2}}},
	}, nil, func(string) bool { return true })
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	day := time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)
	store := MemoryStore{
		{ID: "f-erp", Metric: "rev", EntityID: "e1", OccurredOn: day, Value: contracts.Value{Number: "100", Unit: "VND", Approx: false}, Source: Observation{SourceType: "erp"}},
		{ID: "f-draft", Metric: "rev", EntityID: "e1", OccurredOn: day, Value: contracts.Value{Number: "100", Unit: "VND", Approx: true}, Source: Observation{SourceType: "draft"}},
	}
	res, err := cat.Query(context.Background(), store, MetricQuery{Metric: "rev", EntityIDs: []string{"e1"}, From: day, To: day})
	if err != nil {
		t.Fatalf("Query: %v", err)
	}
	if res.Approx {
		t.Fatal("lower-authority approximate source must not mark authoritative exact result as Approx")
	}
}

func TestNilCatalogFailClosedGuards(t *testing.T) {
	var c *Catalog
	if ids := c.MetricIDs(); ids != nil {
		t.Fatalf("expected nil MetricIDs, got %v", ids)
	}
	if _, ok := c.Metric("m"); ok {
		t.Fatalf("expected Metric=false on nil catalog")
	}
	if _, ok := c.Derived("d"); ok {
		t.Fatalf("expected Derived=false on nil catalog")
	}
	if _, err := c.Query(context.Background(), MemoryStore{}, MetricQuery{Metric: "m"}); err == nil {
		t.Fatalf("expected error on nil catalog Query")
	}
	if _, err := c.Derive(context.Background(), MemoryStore{}, "d", nil, time.Now(), time.Now()); err == nil {
		t.Fatalf("expected error on nil catalog Derive")
	}
	if _, err := c.Compare(context.Background(), MemoryStore{}, "a", "b", nil, time.Now(), time.Now()); err == nil {
		t.Fatalf("expected error on nil catalog Compare")
	}
}
