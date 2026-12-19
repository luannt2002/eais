package intent

import (
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func TestDataRouteRequiresCapability(t *testing.T) {
	known := func(string) bool { return true }
	def := func(route, capability string) Def {
		return Def{Name: "x", Route: route, Keywords: []string{"k"}, Capability: capability}
	}
	for _, c := range []struct {
		name    string
		d       Def
		wantErr bool
	}{
		{"SQL thiếu capability", def("SQL_QUERY", ""), true},
		{"RAG thiếu capability", def("RAG", ""), true},
		{"SQL có capability", def("SQL_QUERY", "metrics.read"), false},
		{"chào hỏi (CLARIFICATION) không cần capability", def("CLARIFICATION", ""), false},
		{"từ chối (REJECT) không cần capability", def("REJECT", ""), false},
	} {
		_, err := Compile([]Def{c.d}, known, known)
		if (err != nil) != c.wantErr {
			t.Errorf("%s: lỗi = %v, muốn có lỗi = %v", c.name, err, c.wantErr)
		}
		if c.wantErr && err != nil && !strings.Contains(err.Error(), "không khai capability") {
			t.Errorf("%s: lỗi không nói rõ nguyên nhân: %v", c.name, err)
		}
	}
}

func TestUninstalledRouteRejectedOnCompile(t *testing.T) {
	yes := func(string) bool { return true }
	uninstalled := map[contracts.RouteKind]struct{}{
		contracts.RouteDirectLLM:      {},
		contracts.RouteFullTextSearch: {},
		contracts.RouteWorkflow:       {},
		contracts.RouteAgent:          {},
	}
	for _, r := range contracts.AllRoutes() {
		_, err := Compile([]Def{{Name: "q", Route: string(r), Keywords: []string{"cấp"}, Capability: "metrics.read"}}, yes, yes)
		_, isUninstalled := uninstalled[r]
		switch {
		case isUninstalled && (err == nil || !strings.Contains(err.Error(), "chưa cài")):
			t.Errorf("route %s chưa cài: Compile phải lỗi nói rõ chưa cài, được %v", r, err)
		case !isUninstalled && err != nil:
			t.Errorf("route %s đã cài: Compile phải nạp được, được %v", r, err)
		}
	}
}

func TestSetNilSafetyAndCompileValidation(t *testing.T) {
	var nilSet *Set
	nilSet.SetOptions(Options{})
	if nilSet.MetricKeywords() != nil || nilSet.WeakKeywords() != nil || nilSet.Names() != nil {
		t.Fatal("nil Set accessors should return nil")
	}
	if _, ok := nilSet.Def("any"); ok {
		t.Fatal("nil Set.Def should return false")
	}

	termKnown := func(s string) bool { return s == "fuel" }
	metricKnown := func(s string) bool { return s == "fuel_issued" }

	if _, err := Compile([]Def{
		{Name: ""},
		{Name: "dup", Route: string(contracts.RouteSQLQuery), Capability: "m.read", Keywords: []string{"dầu"}},
		{Name: "dup", Route: "BOGUS", Keywords: nil, Terms: []string{"unknown_term"}, MetricByTerm: map[string]string{"bad_t": "bad_m"}, Derived: "bad_d", Slots: []SlotDef{{Name: "s1", From: "invalid", Default: "bad_def"}}},
	}, termKnown, metricKnown); err == nil {
		t.Fatal("Compile should reject malformed intent definitions")
	}

	set, err := Compile([]Def{
		{Name: "fuel_q", Route: string(contracts.RouteSQLQuery), Capability: "m.read", Keywords: []string{"cấp dầu"}, Terms: []string{"fuel"}, MetricByTerm: map[string]string{"fuel": "fuel_issued"}},
		{Name: "weak_q", Route: string(contracts.RouteClarification), Keywords: []string{"hỏi"}, Weak: true},
	}, termKnown, metricKnown)
	if err != nil {
		t.Fatalf("valid Compile failed: %v", err)
	}
	if !slices.Equal(set.Names(), []string{"fuel_q", "weak_q"}) {
		t.Fatalf("Names = %v", set.Names())
	}
	if !slices.Equal(set.MetricKeywords(), []string{"cấp dầu"}) {
		t.Fatalf("MetricKeywords = %v", set.MetricKeywords())
	}
	if !slices.Equal(set.WeakKeywords(), []string{"hỏi"}) {
		t.Fatalf("WeakKeywords = %v", set.WeakKeywords())
	}
	if d, ok := set.Def("fuel_q"); !ok || d.Name != "fuel_q" {
		t.Fatalf("Def(fuel_q) = %+v %v", d, ok)
	}
}

func TestSetOptionsAdjacentDefaultPeriodAndConcurrency(t *testing.T) {
	defs := []Def{
		{
			Name:         "fuel_total",
			Route:        string(contracts.RouteSQLQuery),
			Template:     "fuel_tpl",
			Capability:   "metrics.read",
			MetricByTerm: map[string]string{"fuel": "fuel"},
			Keywords:     []string{"nhiên liệu", "dầu"},
			Terms:        []string{"fuel"},
			Slots:        []SlotDef{{Name: "entity", From: "entity", Types: []string{"project"}, Required: true}, {Name: "period", From: "period", Default: "this_month", Required: true}},
		},
		{
			Name:       "policy_rag",
			Route:      string(contracts.RouteRAG),
			Template:   "rag_tpl",
			Capability: "knowledge.read",
			Keywords:   []string{"quy định", "chính sách"},
		},
	}
	set, err := Compile(defs, func(term string) bool { return term == "fuel" }, func(m string) bool { return m == "fuel" })
	if err != nil {
		t.Fatalf("Compile: %v", err)
	}
	set.SetOptions(Options{
		Unsupported:           []Unsupported{{Name: "forecast", Template: "unsup_tpl", Cues: []string{"dự báo"}}},
		IgnorePhrases:         []string{"xin chào"},
		DefaultTerms:          []string{"fuel"},
		FocusMarkers:          []string{"đúng không"},
		QuantityMarkers:       []string{"bao nhiêu"},
		ComparisonMarkers:     []string{"so với"},
		DismissMarkers:        []string{"bỏ qua"},
		PurposeMarkers:        []string{"để báo cáo"},
		NegationMarkers:       []string{"không phải"},
		ConditionMarkers:      []string{"nếu"},
		ConditionCloseMarkers: []string{"thì"},
		SourceVerbs:           []string{"ghi nhận"},
		NeutralWords:          []string{"thông tin"},
		QuantityFits:          func(metric string, v contracts.Value) bool { return metric == "fuel" && v.Unit == "L" },
		ValueInRange:          func(metric string, v contracts.Value) bool { return metric == "fuel" && v.Number != "999999" },
		DerivedOperands:       func(id string) (string, string, bool) { return "", "", false },
		UnitAliases:           func(dim string) []string { return []string{"lít"} },
		Measurable:            func(term string) bool { return term == "fuel" },
		SourceNames:           func(metric string) []string { return []string{"ERP"} },
	})

	if adjacent("abc", contracts.Span{Start: -2, End: -1}, contracts.Span{Start: 1, End: 2}) {
		t.Fatal("adjacent must return false for negative span end")
	}
	rawNest := "ngày 1 trong tháng 10"
	if !adjacent(rawNest, contracts.Span{Start: 0, End: len("ngày 1")}, contracts.Span{Start: len("ngày 1 trong "), End: len(rawNest)}) {
		t.Fatal("adjacent must recognize folded nesting word 'trong'")
	}
	rawNoNest := "ngày 1 và tháng 10"
	if adjacent(rawNoNest, contracts.Span{Start: 0, End: len("ngày 1")}, contracts.Span{Start: len("ngày 1 và "), End: len(rawNoNest)}) {
		t.Fatal("adjacent must reject non-nesting word 'và'")
	}

	now := time.Date(2026, 12, 11, 10, 0, 0, 0, time.UTC)
	if v, ok := defaultPeriod("today", now); !ok || v.Text != "2026-12-11" {
		t.Fatalf("defaultPeriod today = %+v, %v", v, ok)
	}
	if v, ok := defaultPeriod("this_month", now); !ok || v.Text != "2026-12-01/2026-12-31" {
		t.Fatalf("defaultPeriod this_month = %+v, %v", v, ok)
	}
	if _, ok := defaultPeriod("unknown", now); ok {
		t.Fatal("unknown defaultPeriod must return ok=false")
	}

	if !set.inRange("fuel", contracts.Value{Kind: contracts.ValueQuantity, Number: "100", Unit: "L"}) {
		t.Fatal("inRange should accept valid fuel value")
	}
	if set.inRange("fuel", contracts.Value{Kind: contracts.ValueQuantity, Number: "999999", Unit: "L"}) {
		t.Fatal("inRange should reject out-of-range fuel value")
	}
	if !set.fitsAnyMetric(contracts.Value{Kind: contracts.ValueQuantity, Number: "100", Unit: "L"}) {
		t.Fatal("fitsAnyMetric should match fuel unit L")
	}
	if set.fitsAnyMetric(contracts.Value{Kind: contracts.ValueQuantity, Number: "100", Unit: "kg"}) {
		t.Fatal("fitsAnyMetric should reject non-matching unit kg")
	}
	if !set.UnsupportedCue("dự báo nhiên liệu tháng sau") {
		t.Fatal("UnsupportedCue should detect 'dự báo'")
	}
	if !requires(defs[0], "fuel") || requires(defs[0], "other") {
		t.Fatal("requires mismatch")
	}

	eng, _ := normalization.Compile(normalization.Lexicon{
		Units: []normalization.UnitDef{{Unit: "L", Kind: "quantity", Dimension: "volume", ToBase: "1", Aliases: []string{"lít"}}},
		Terms: []normalization.TermDef{{Term: "fuel", Label: "nhiên liệu", DefaultUnit: "L", Aliases: []string{"nhiên liệu", "dầu"}}},
	})
	in := eng.Normalize("nhiên liệu PRJ-A 100 lít để báo cáo", normalization.Options{Now: now})
	res := contracts.Resolution{Entities: []contracts.EntityRef{{ID: "PRJ-A", Type: "project", Key: "PRJ-A", Name: "PRJ-A", Start: 11, End: 16}}}
	_ = set.backgroundRanges(in.Raw)
	_ = set.neutralOnly("thông tin", "fuel_total")
	_ = set.volumeFigure(in)
	_ = set.metricWord("nhiên liệu")

	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			got := set.Classify(in, res, now)
			if got.Intent.Name != "fuel_total" {
				t.Errorf("concurrent Classify = %q, want fuel_total", got.Intent.Name)
			}
		}()
	}
	wg.Wait()
}

func TestHasFigureUsesPackDeclaredLabels(t *testing.T) {
	yes := func(string) bool { return true }
	s, err := Compile(nil, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	eng, err := normalization.Compile(normalization.Lexicon{CountNouns: []string{"máy"}})
	if err != nil {
		t.Fatal(err)
	}
	figure := func(raw, num string) bool {
		at := strings.Index(raw, num)
		in := contracts.NormalizedInput{Raw: raw, Spans: []contracts.Span{{Kind: contracts.ValueNumber, Raw: num, Start: at, End: at + len(num)}}}
		return s.hasFigure(in, contracts.Resolution{}, 0, len(raw))
	}
	for _, c := range []struct {
		raw, num              string
		withoutPack, withPack bool
	}{
		{"cho 2 máy", "2", true, false},
		{"theo phiếu 912", "912", false, false},
		{"đổ 3 lần", "3", false, false},
		{"được cấp 3850", "3850", true, true},
	} {
		s.SetOptions(Options{})
		if got := figure(c.raw, c.num); got != c.withoutPack {
			t.Errorf("Labels không khai: %q có con số = %v, muốn %v", c.raw, got, c.withoutPack)
		}
		s.SetOptions(Options{Labels: eng.LabelContext})
		if got := figure(c.raw, c.num); got != c.withPack {
			t.Errorf("Labels của pack khai \"máy\": %q có con số = %v, muốn %v", c.raw, got, c.withPack)
		}
	}
}

func TestAmbiguousHintUsesPackParentLabel(t *testing.T) {
	yes := func(string) bool { return true }
	s, err := Compile(nil, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	res := contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{alias("may 3", "equipment")}}
	for _, c := range []struct {
		parent, want string
	}{
		{"khách hàng", " — có cụm mơ hồ " + contracts.Quote("may 3") + " (router có thể gỡ ở S5 bằng khách hàng đã nêu hay phạm vi dữ liệu của người hỏi)"},
		{"", " — có cụm mơ hồ " + contracts.Quote("may 3") + " (router có thể gỡ ở S5 bằng phạm vi dữ liệu của người hỏi)"},
	} {
		s.SetOptions(Options{NarrowParentLabel: c.parent})
		if got := s.ambiguousHint(res); got != c.want {
			t.Errorf("kiểu cha %q: gợi ý = %q, muốn %q", c.parent, got, c.want)
		}
		if got := s.ambiguousHint(contracts.Resolution{}); got != "" {
			t.Errorf("kiểu cha %q, không cụm mơ hồ: gợi ý = %q, muốn rỗng", c.parent, got)
		}
	}
}
