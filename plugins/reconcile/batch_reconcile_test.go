package reconcile

import "testing"

func TestReconcileBatchExactBigRat(t *testing.T) {
	left := []BatchEntry{
		{RefID: "INV-001", Amount: "1500000.50"},
		{RefID: "INV-002", Amount: "2000000"},
		{RefID: "INV-003", Amount: "500000"},
		{RefID: "INV-001", Amount: "500000.50"},
	}
	right := []BatchEntry{
		{RefID: "INV-001", Amount: "2000001"},
		{RefID: "INV-002", Amount: "1990000"},
		{RefID: "INV-004", Amount: "300000"},
	}

	res, err := ReconcileBatch(left, right, "0")
	if err != nil {
		t.Fatalf("ReconcileBatch failed: %v", err)
	}
	if res.Matched != 1 || res.Balanced || len(res.Mismatches) != 3 {
		t.Fatalf("unexpected batch result: %+v", res)
	}
	if res.TotalLeftSum != "4500001" || res.TotalRightSum != "4290001" || res.TotalAbsDiff != "810000" {
		t.Fatalf("unexpected big.Rat sums: %+v", res)
	}
	kinds := map[string]MismatchKind{}
	for _, m := range res.Mismatches {
		kinds[m.RefID] = m.Kind
	}
	if kinds["INV-002"] != MismatchAmount || kinds["INV-003"] != MismatchMissingRight || kinds["INV-004"] != MismatchMissingLeft {
		t.Fatalf("unexpected mismatch kinds: %+v", kinds)
	}
}

func TestReconcileBatchValidationErrors(t *testing.T) {
	if _, err := ReconcileBatch([]BatchEntry{{RefID: "", Amount: "10"}}, nil, "0"); err == nil {
		t.Fatal("expected error for missing ref_id")
	}
	if _, err := ReconcileBatch([]BatchEntry{{RefID: "A", Amount: "abc"}}, nil, "0"); err == nil {
		t.Fatal("expected error for invalid amount")
	}
	if _, err := ReconcileBatch(nil, nil, "-5"); err == nil {
		t.Fatal("expected error for negative tolerance")
	}
}
