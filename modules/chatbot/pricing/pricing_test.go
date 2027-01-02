package pricing

import (
	"strings"
	"testing"
	"time"
)

func TestResolvePriceVersioningRollbackAndConflict(t *testing.T) {
	d1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	d2 := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	dMid := time.Date(2026, 3, 15, 0, 0, 0, 0, time.UTC)
	dLate := time.Date(2026, 8, 1, 0, 0, 0, 0, time.UTC)

	entries := []PriceEntry{
		{DocumentID: "BG-2026", Version: 1, SKU: "CT-3T", ProductName: "Cân Treo 3 Tấn", PriceRaw: "3.500.000", EffectiveFrom: d1, RowRef: "row-4"},
		{DocumentID: "BG-2026", Version: 2, SKU: "CT-3T", ProductName: "Cân Treo 3 Tấn", PriceRaw: "3.800.000", EffectiveFrom: d2, RowRef: "row-4"},
	}

	resEarly := ResolveAsOf(entries, "CT-3T", dMid)
	if !resEarly.Found || resEarly.Entry.Version != 1 || resEarly.Entry.PriceRaw != "3.500.000" {
		t.Fatalf("expected v1 price on %s, got %+v", dMid, resEarly)
	}

	resLate := ResolveAsOf(entries, "can treo 3 tan", dLate)
	if !resLate.Found || resLate.Entry.Version != 2 || resLate.Entry.PriceRaw != "3.800.000" {
		t.Fatalf("expected v2 price on %s, got %+v", dLate, resLate)
	}
	if cite := FormatCitation(resLate.Entry); !strings.Contains(cite, "BG-2026@v2#row-4") {
		t.Fatalf("expected row citation in %q", cite)
	}

	rolled := RollbackDocumentVersion(entries, "BG-2026", 2)
	resRolled := ResolveAsOf(rolled, "CT-3T", dLate)
	if !resRolled.Found || resRolled.Entry.Version != 1 || resRolled.Entry.PriceRaw != "3.500.000" {
		t.Fatalf("expected rollback to v1, got %+v", resRolled)
	}

	conflicting := append(entries, PriceEntry{
		DocumentID: "KM-HE-2026", Version: 1, SKU: "CT-3T", ProductName: "Cân Treo 3 Tấn", PriceRaw: "3.600.000", EffectiveFrom: d2, RowRef: "row-2",
	})
	resConflict := ResolveAsOf(conflicting, "CT-3T", dLate)
	if resConflict.Found || len(resConflict.Conflicts) != 1 {
		t.Fatalf("expected fail-closed PRICE_CONFLICT across 2 active docs, got %+v", resConflict)
	}
}

func TestDryRunDiffDraftPriceSheet(t *testing.T) {
	asOf := time.Date(2026, 7, 1, 0, 0, 0, 0, time.UTC)
	d1 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	current := []PriceEntry{
		{DocumentID: "BG", Version: 1, SKU: "A1", PriceRaw: "100000", EffectiveFrom: d1},
		{DocumentID: "BG", Version: 1, SKU: "A2", PriceRaw: "200000", EffectiveFrom: d1},
		{DocumentID: "BG", Version: 1, SKU: "A3", PriceRaw: "300000", EffectiveFrom: d1},
	}
	candidate := []PriceEntry{
		{DocumentID: "BG", Version: 2, SKU: "A1", PriceRaw: "100000", EffectiveFrom: d1},
		{DocumentID: "BG", Version: 2, SKU: "A2", PriceRaw: "250000", EffectiveFrom: d1},
		{DocumentID: "BG", Version: 2, SKU: "A4", PriceRaw: "400000", EffectiveFrom: d1},
		{DocumentID: "BG", Version: 2, SKU: "A5", PriceRaw: "500000", EffectiveFrom: d1},
		{DocumentID: "KM", Version: 1, SKU: "A5", PriceRaw: "480000", EffectiveFrom: d1},
	}

	diffs := DryRunDiff(current, candidate, asOf)
	got := map[string]DiffKind{}
	for _, d := range diffs {
		got[d.SKU] = d.Kind
	}
	if len(diffs) != 4 || got["A2"] != DiffChanged || got["A3"] != DiffRemoved || got["A4"] != DiffAdded || got["A5"] != DiffConflict {
		t.Fatalf("unexpected dry-run diff: %+v", diffs)
	}
}

func TestCalculateOrderTotalStackedDiscounts(t *testing.T) {
	tot, err := CalculateOrderTotal([]OrderLine{
		{SKU: "CT-1T", UnitPriceRaw: "1.000.000", Quantity: 11, FreeQty: 1},
		{SKU: "CT-2T", UnitPriceRaw: "2.000.000", Quantity: 2, LineDiscountPct: "5%"},
		{SKU: "PIN-6V", UnitPriceRaw: "200.000", Quantity: 5},
	}, "3%")
	if err != nil {
		t.Fatalf("CalculateOrderTotal error: %v", err)
	}
	if tot.Subtotal.FloatString(0) != "14800000" {
		t.Fatalf("subtotal = %s, want 14800000", tot.Subtotal.FloatString(0))
	}
	if tot.OrderDiscount.FloatString(0) != "444000" {
		t.Fatalf("order discount = %s, want 444000", tot.OrderDiscount.FloatString(0))
	}
	if tot.GrandTotal.FloatString(0) != "14356000" {
		t.Fatalf("grand total = %s, want 14356000", tot.GrandTotal.FloatString(0))
	}
}
