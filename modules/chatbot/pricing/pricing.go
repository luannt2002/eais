package pricing

import (
	"fmt"
	"math/big"
	"sort"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/decimal"
	"github.com/luannt2002/eais/data/normalization"
)

type PriceEntry struct {
	DocumentID    string
	Version       int
	SKU           string
	ProductName   string
	PriceRaw      string
	EffectiveFrom time.Time
	EffectiveTo   time.Time
	RowRef        string
	RolledBack    bool
}

type Conflict struct {
	SKU        string
	LeftDoc    string
	LeftPrice  string
	RightDoc   string
	RightPrice string
	Detail     string
}

type Resolution struct {
	Found     bool
	Entry     PriceEntry
	Conflicts []Conflict
}

func normalizeKey(s string) string {
	return strings.ToLower(strings.TrimSpace(normalization.Fold(s)))
}

func isActiveOn(e PriceEntry, asOf time.Time) bool {
	if e.RolledBack {
		return false
	}
	if !e.EffectiveFrom.IsZero() && asOf.Before(e.EffectiveFrom) {
		return false
	}
	if !e.EffectiveTo.IsZero() && !asOf.Before(e.EffectiveTo) {
		return false
	}
	return true
}

func parseVNDecimal(raw string) (*big.Rat, bool) {
	s := strings.ToLower(strings.TrimSpace(raw))
	s = strings.TrimSuffix(s, "vnđ")
	s = strings.TrimSuffix(s, "vnd")
	s = strings.TrimSuffix(s, "đ")
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, false
	}
	mult := big.NewRat(1, 1)
	switch {
	case strings.HasSuffix(s, "triệu"):
		mult = big.NewRat(1_000_000, 1)
		s = strings.TrimSpace(strings.TrimSuffix(s, "triệu"))
	case strings.HasSuffix(s, "trieu"):
		mult = big.NewRat(1_000_000, 1)
		s = strings.TrimSpace(strings.TrimSuffix(s, "trieu"))
	case strings.HasSuffix(s, "tr"):
		mult = big.NewRat(1_000_000, 1)
		s = strings.TrimSpace(strings.TrimSuffix(s, "tr"))
	case strings.HasSuffix(s, "củ"):
		mult = big.NewRat(1_000_000, 1)
		s = strings.TrimSpace(strings.TrimSuffix(s, "củ"))
	case strings.HasSuffix(s, "k"):
		mult = big.NewRat(1_000, 1)
		s = strings.TrimSpace(strings.TrimSuffix(s, "k"))
	}
	s = strings.ReplaceAll(s, " ", "")
	if strings.Count(s, ".") >= 2 || (strings.Count(s, ".") == 1 && len(s)-strings.LastIndex(s, ".")-1 == 3) {
		s = strings.ReplaceAll(s, ".", "")
	}
	if strings.Count(s, ",") >= 2 || (strings.Count(s, ",") == 1 && len(s)-strings.LastIndex(s, ",")-1 == 3) {
		s = strings.ReplaceAll(s, ",", "")
	} else if strings.Count(s, ",") == 1 && !strings.Contains(s, ".") {
		s = strings.ReplaceAll(s, ",", ".")
	}
	r, ok := decimal.Parse(s)
	if !ok {
		return nil, false
	}
	return new(big.Rat).Mul(r, mult), true
}

func equalPrice(a, b string) bool {
	ra, okA := parseVNDecimal(a)
	rb, okB := parseVNDecimal(b)
	if okA && okB {
		return ra.Cmp(rb) == 0
	}
	return strings.TrimSpace(a) == strings.TrimSpace(b)
}

func ResolveAsOf(entries []PriceEntry, skuOrName string, asOf time.Time) Resolution {
	target := normalizeKey(skuOrName)
	if target == "" {
		return Resolution{}
	}
	byDoc := make(map[string]PriceEntry)
	for _, e := range entries {
		if !isActiveOn(e, asOf) {
			continue
		}
		if normalizeKey(e.SKU) != target && normalizeKey(e.ProductName) != target {
			continue
		}
		cur, exists := byDoc[e.DocumentID]
		if !exists || e.Version > cur.Version || (e.Version == cur.Version && e.EffectiveFrom.After(cur.EffectiveFrom)) {
			byDoc[e.DocumentID] = e
		}
	}
	if len(byDoc) == 0 {
		return Resolution{}
	}
	active := make([]PriceEntry, 0, len(byDoc))
	for _, e := range byDoc {
		active = append(active, e)
	}
	sort.Slice(active, func(i, j int) bool {
		if !active[i].EffectiveFrom.Equal(active[j].EffectiveFrom) {
			return active[i].EffectiveFrom.After(active[j].EffectiveFrom)
		}
		if active[i].Version != active[j].Version {
			return active[i].Version > active[j].Version
		}
		return active[i].DocumentID < active[j].DocumentID
	})

	var conflicts []Conflict
	base := active[0]
	for i := 1; i < len(active); i++ {
		other := active[i]
		if !equalPrice(base.PriceRaw, other.PriceRaw) {
			conflicts = append(conflicts, Conflict{
				SKU:        base.SKU,
				LeftDoc:    fmt.Sprintf("%s@v%d", base.DocumentID, base.Version),
				LeftPrice:  base.PriceRaw,
				RightDoc:   fmt.Sprintf("%s@v%d", other.DocumentID, other.Version),
				RightPrice: other.PriceRaw,
				Detail:     fmt.Sprintf("Xung đột giá %s: %s@v%d ghi %s nhưng %s@v%d ghi %s", base.SKU, base.DocumentID, base.Version, base.PriceRaw, other.DocumentID, other.Version, other.PriceRaw),
			})
		}
	}
	return Resolution{
		Found:     len(conflicts) == 0,
		Entry:     base,
		Conflicts: conflicts,
	}
}

func RollbackDocumentVersion(entries []PriceEntry, docID string, version int) []PriceEntry {
	out := make([]PriceEntry, len(entries))
	copy(out, entries)
	for i := range out {
		if out[i].DocumentID == docID && out[i].Version == version {
			out[i].RolledBack = true
		}
	}
	return out
}

func FormatCitation(e PriceEntry) string {
	ref := e.DocumentID
	if e.Version > 0 {
		ref = fmt.Sprintf("%s@v%d", ref, e.Version)
	}
	if strings.TrimSpace(e.RowRef) != "" {
		ref += "#" + strings.TrimSpace(e.RowRef)
	}
	var parsed *big.Rat
	if r, ok := parseVNDecimal(e.PriceRaw); ok {
		parsed = r
	}
	if parsed != nil {
		return fmt.Sprintf("[%s | giá=%s]", ref, parsed.FloatString(0))
	}
	return fmt.Sprintf("[%s | giá=%s]", ref, strings.TrimSpace(e.PriceRaw))
}

type DiffKind string

const (
	DiffAdded    DiffKind = "ADDED"
	DiffRemoved  DiffKind = "REMOVED"
	DiffChanged  DiffKind = "CHANGED"
	DiffConflict DiffKind = "CONFLICT"
)

type DiffItem struct {
	SKU      string
	Kind     DiffKind
	OldPrice string
	NewPrice string
	Detail   string
}

func DryRunDiff(current, candidate []PriceEntry, asOf time.Time) []DiffItem {
	skus := make(map[string]string)
	for _, e := range current {
		if k := normalizeKey(e.SKU); k != "" {
			skus[k] = e.SKU
		}
	}
	for _, e := range candidate {
		if k := normalizeKey(e.SKU); k != "" {
			skus[k] = e.SKU
		}
	}
	keys := make([]string, 0, len(skus))
	for k := range skus {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	var out []DiffItem
	for _, k := range keys {
		sku := skus[k]
		cur := ResolveAsOf(current, sku, asOf)
		cand := ResolveAsOf(candidate, sku, asOf)
		if len(cand.Conflicts) > 0 {
			out = append(out, DiffItem{
				SKU:      sku,
				Kind:     DiffConflict,
				OldPrice: cur.Entry.PriceRaw,
				NewPrice: cand.Entry.PriceRaw,
				Detail:   cand.Conflicts[0].Detail,
			})
			continue
		}
		switch {
		case !cur.Found && cand.Found:
			out = append(out, DiffItem{SKU: sku, Kind: DiffAdded, NewPrice: cand.Entry.PriceRaw})
		case cur.Found && !cand.Found:
			out = append(out, DiffItem{SKU: sku, Kind: DiffRemoved, OldPrice: cur.Entry.PriceRaw})
		case cur.Found && cand.Found && !equalPrice(cur.Entry.PriceRaw, cand.Entry.PriceRaw):
			out = append(out, DiffItem{
				SKU:      sku,
				Kind:     DiffChanged,
				OldPrice: cur.Entry.PriceRaw,
				NewPrice: cand.Entry.PriceRaw,
			})
		}
	}
	return out
}

type OrderLine struct {
	SKU             string
	UnitPriceRaw    string
	Quantity        int64
	FreeQty         int64
	LineDiscountPct string
}

type OrderTotal struct {
	Subtotal      *big.Rat
	OrderDiscount *big.Rat
	GrandTotal    *big.Rat
}

func CalculateOrderTotal(lines []OrderLine, orderDiscountPct string) (OrderTotal, error) {
	hundred := big.NewRat(100, 1)
	one := big.NewRat(1, 1)
	subtotal := new(big.Rat)

	for _, ln := range lines {
		if ln.Quantity < 0 || ln.FreeQty < 0 || ln.FreeQty > ln.Quantity {
			return OrderTotal{}, fmt.Errorf("invalid quantities for %s", ln.SKU)
		}
		unit, ok := parseVNDecimal(ln.UnitPriceRaw)
		if !ok {
			return OrderTotal{}, fmt.Errorf("invalid unit price %q for %s", ln.UnitPriceRaw, ln.SKU)
		}
		billable := big.NewRat(ln.Quantity-ln.FreeQty, 1)
		lineGross := new(big.Rat).Mul(unit, billable)
		if strings.TrimSpace(ln.LineDiscountPct) != "" {
			pct, ok := parseVNDecimal(strings.TrimSuffix(strings.TrimSpace(ln.LineDiscountPct), "%"))
			if !ok || pct.Sign() < 0 || pct.Cmp(hundred) > 0 {
				return OrderTotal{}, fmt.Errorf("invalid line discount %q for %s", ln.LineDiscountPct, ln.SKU)
			}
			factor := new(big.Rat).Sub(one, new(big.Rat).Quo(pct, hundred))
			lineGross.Mul(lineGross, factor)
		}
		subtotal.Add(subtotal, lineGross)
	}

	orderDisc := new(big.Rat)
	if strings.TrimSpace(orderDiscountPct) != "" {
		pct, ok := parseVNDecimal(strings.TrimSuffix(strings.TrimSpace(orderDiscountPct), "%"))
		if !ok || pct.Sign() < 0 || pct.Cmp(hundred) > 0 {
			return OrderTotal{}, fmt.Errorf("invalid order discount %q", orderDiscountPct)
		}
		orderDisc = new(big.Rat).Mul(subtotal, new(big.Rat).Quo(pct, hundred))
	}
	grand := new(big.Rat).Sub(subtotal, orderDisc)
	return OrderTotal{
		Subtotal:      subtotal,
		OrderDiscount: orderDisc,
		GrandTotal:    grand,
	}, nil
}
