package chunk

import (
	"strings"
	"sync"
	"testing"
	"time"
)

func TestCellsAndTableSeparator(t *testing.T) {
	cells := Cells(`| Col A | Val \| 1 | Col C |`)
	if len(cells) != 3 || cells[0] != "Col A" || cells[1] != "Val | 1" || cells[2] != "Col C" {
		t.Fatalf("Cells = %#v", cells)
	}
	if !IsTableSeparator("|---|:---:|---:|") {
		t.Fatal("expected valid markdown separator")
	}
	if IsTableSeparator("not a table") || IsTableSeparator("| a | b |") {
		t.Fatal("unexpected table separator match")
	}
	if got := ColumnName("  Total   Amount "); got != "Total Amount" {
		t.Fatalf("ColumnName = %q", got)
	}
}

func TestParseBodyHeadingsListsAndTables(t *testing.T) {
	body := strings.Join([]string{
		"# Policy",
		"---",
		"## Leave Rules",
		"Eligibility criteria:",
		"- Full-time employees after probation",
		"- Part-time employees prorated",
		"Summary table:",
		"| Role | Days |",
		"|---|---|",
		"| Staff | 12 |",
		"| Lead | 15 |",
		"### Empty Heading",
		"## Final Note",
		"Short orphan",
		"This is a detailed closing paragraph explaining the escalation path clearly.",
	}, "\n")

	items := ParseBody(body)
	if len(items) == 0 {
		t.Fatal("ParseBody returned zero items")
	}
	var foundList, foundLeadIn, foundTable, foundMergedOrphan bool
	for _, it := range items {
		if strings.Contains(it.Text, "Eligibility criteria:") && strings.Contains(it.Text, "Full-time employees") {
			foundList = true
		}
		if strings.Contains(it.Text, "Summary table:") && strings.Contains(it.Tail, "| Staff | 12 |") {
			foundLeadIn = true
		}
		if it.Table && strings.Contains(it.Text, "| Lead | 15 |") {
			foundTable = true
		}
		if strings.Contains(it.Text, "Short orphan") && strings.Contains(it.Text, "detailed closing paragraph") {
			foundMergedOrphan = true
		}
	}
	if !foundList || !foundLeadIn || !foundTable || !foundMergedOrphan {
		t.Fatalf("missing expected parsed items: list=%v leadIn=%v table=%v orphan=%v items=%+v",
			foundList, foundLeadIn, foundTable, foundMergedOrphan, items)
	}
}

func TestCoalesceTinyParagraphs(t *testing.T) {
	var in []Item
	for i := 0; i < 12; i++ {
		in = append(in, Item{Seq: i, Path: "Sec", Text: "short line."})
	}
	out := coalesceTinyParagraphs(in)
	if len(out) >= len(in) {
		t.Fatalf("expected tiny paragraphs to coalesce, in=%d out=%d", len(in), len(out))
	}
}

func TestTemporalFactStoreSupersedeAndQueryAt(t *testing.T) {
	store := NewTemporalFactStore()
	t1 := time.Date(2025, 1, 1, 0, 0, 0, 0, time.UTC)
	t2 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	tMid := time.Date(2025, 6, 1, 0, 0, 0, 0, time.UTC)
	tAfter := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)

	store.Supersede(TemporalFact{
		ID:        "f1",
		TenantID:  "t1",
		Subject:   "leave",
		Predicate: "annual_days",
		Value:     "12",
		ValidFrom: t1,
	})
	store.Supersede(TemporalFact{
		ID:         "f2",
		TenantID:   "t1",
		Subject:    "leave",
		Predicate:  "annual_days",
		Value:      "15",
		ValidFrom:  t2,
		RecordedAt: t2.Add(time.Hour),
	})

	if got := store.QueryAt("t1", "leave", "annual_days", t1.Add(-time.Second)); len(got) != 0 {
		t.Fatalf("before t1 expected 0 facts, got %+v", got)
	}
	if got := store.QueryAt("t1", "leave", "annual_days", tMid); len(got) != 1 || got[0].Value != "12" {
		t.Fatalf("at tMid expected f1=12, got %+v", got)
	}
	if got := store.QueryAt("t1", "leave", "annual_days", tAfter); len(got) != 1 || got[0].Value != "15" {
		t.Fatalf("at tAfter expected f2=15, got %+v", got)
	}
	if got := store.QueryAt("t2", "leave", "annual_days", tAfter); len(got) != 0 {
		t.Fatalf("cross-tenant query leaked facts: %+v", got)
	}

	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			store.Supersede(TemporalFact{
				ID:        "conc",
				TenantID:  "t-conc",
				Subject:   "s",
				Predicate: "p",
				Value:     "v",
				ValidFrom: t1.Add(time.Duration(idx) * time.Hour),
			})
			_ = store.QueryAt("t-conc", "s", "p", tAfter)
		}(i)
	}
	wg.Wait()
}
