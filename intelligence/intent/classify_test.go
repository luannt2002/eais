package intent

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

var testNow = time.Date(2026, 10, 19, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600))

func slotSet(t *testing.T) *Set {
	t.Helper()
	yes := func(string) bool { return true }
	s, err := Compile([]Def{{
		Name: "q", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Capability: "metrics.read",
		Slots: []SlotDef{
			{Name: "subject", From: "entity", Types: []string{"equipment", "project"}, Required: true},
			{Name: "period", From: "period", Default: "today"},
		},
	}}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func ent(id, typ string) contracts.EntityRef {
	return contracts.EntityRef{ID: id, Type: typ, Key: id, Name: id}
}

func alias(mention, typ string, cands ...contracts.EntityRef) contracts.AmbiguousMention {
	return contracts.AmbiguousMention{Mention: mention, Type: typ, Candidates: cands}
}

func day(raw, iso string) contracts.Span {
	kind := contracts.ValueDate
	if strings.Contains(iso, "/") {
		kind = contracts.ValuePeriod
	}
	return contracts.Span{Kind: kind, Raw: raw, Value: contracts.Value{Kind: kind, Text: iso}, Confidence: 1}
}

func spanIn(raw, text, iso string) contracts.Span {
	i := strings.Index(raw, text)
	sp := day(text, iso)
	sp.Start, sp.End = i, i+len(text)
	return sp
}

func classifyRes(t *testing.T, res contracts.Resolution, spans ...contracts.Span) Result {
	t.Helper()
	in := contracts.NormalizedInput{Raw: "được cấp bao nhiêu", Spans: spans}
	return slotSet(t).Classify(in, res, testNow)
}

func slotText(it contracts.Intent, name string) string {
	s, ok := it.Slots[name]
	switch {
	case !ok:
		return ""
	case s.Entity != nil:
		return s.Entity.ID
	case s.Value != nil:
		return s.Value.Text
	}
	return s.Text
}

func ids(es []contracts.EntityRef) []string {
	out := make([]string, len(es))
	for i, e := range es {
		out[i] = e.ID
	}
	return out
}

func raws(sp []contracts.Span) []string {
	out := make([]string, len(sp))
	for i, s := range sp {
		out[i] = s.Raw
	}
	return out
}

func TestFocusClause(t *testing.T) {
	markers := []string{"đúng không"}
	for _, c := range []struct {
		text, want string
		ok         bool
	}{
		{"Hôm qua cả đội báo 4k, báo cáo ghi 4 m3, vậy máy 03 được cấp 4k dầu đúng không?", " vậy máy 03 được cấp 4k dầu đúng không", true},
		{"Máy 03 được cấp 3.850 lít dầu, đúng không?", " đúng không", true},
		{"Máy 03 được cấp 0,5 khối dầu đúng không?", "", false},
		{"Máy 03 được cấp bao nhiêu dầu?", "", false},
	} {
		s, e, ok := FocusClause(c.text, markers)
		if ok != c.ok || (ok && c.text[s:e] != c.want) {
			t.Errorf("%q: được %q (ok=%v), muốn %q (ok=%v)", c.text, c.text[s:e], ok, c.want, c.ok)
		}
	}
}

func TestClauseSpans(t *testing.T) {
	for _, c := range []struct {
		text string
		want []string
	}{
		{"a, b. c? d", []string{"a", " b", " c", " d"}},
		{"được cấp 3.850 lít, 0,5 khối", []string{"được cấp 3.850 lít", " 0,5 khối"}},
		{"một mệnh đề", []string{"một mệnh đề"}},
		{"hết câu.", []string{"hết câu", ""}},
		{"a,\nb", []string{"a", "\nb"}},
	} {
		spans := clauseSpans(c.text)
		got := make([]string, len(spans))
		for i, sp := range spans {
			got[i] = c.text[sp[0]:sp[1]]
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("clauseSpans(%q) = %q, muốn %q", c.text, got, c.want)
		}
	}
}

func TestGenericIntentMissingRequiresClarification(t *testing.T) {
	yes := func(string) bool { return true }
	s, err := Compile([]Def{{
		Name: "q", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Terms: []string{"fuel"}, Capability: "metrics.read",
		MetricByTerm: map[string]string{"fuel": "issued"},
		Slots:        []SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}, {Name: "period", From: "period", Default: "today"}},
	}}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	s.SetOptions(Options{FocusMarkers: []string{"đúng không"}})
	in := contracts.NormalizedInput{Raw: "EX-03 dầu đúng không", Spans: []contracts.Span{
		{Kind: contracts.ValueTerm, Raw: "dầu", Start: 6, End: 11, Value: contracts.Value{Kind: contracts.ValueTerm, Text: "fuel"}}}}
	r := s.Classify(in, contracts.Resolution{Entities: []contracts.EntityRef{ent("EX-03", "equipment")}}, testNow)
	if r.Intent.Name != "" || !slices.Equal(r.NeedMeaning, []string{"q"}) {
		t.Errorf("muốn hỏi lại nghĩa số liệu [q], được intent=%q needMeaning=%v", r.Intent.Name, r.NeedMeaning)
	}
}

func TestGenericIntentWithoutMetricRequiresClarification(t *testing.T) {
	yes := func(string) bool { return true }
	slots := []SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}, {Name: "period", From: "period", Default: "today"}}
	s, err := Compile([]Def{
		{Name: "g", Route: "SQL_QUERY", Weak: true, Keywords: []string{"bao nhiêu"}, Terms: []string{"fuel"}, Capability: "metrics.read", Slots: slots},
		{Name: "q", Route: "SQL_QUERY", Keywords: []string{"hao hụt"}, Terms: []string{"fuel"}, Capability: "metrics.read", Slots: slots},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	s.SetOptions(Options{FocusMarkers: []string{"đúng không"}})
	in := contracts.NormalizedInput{Raw: "EX-03 dầu hao đúng không", Spans: []contracts.Span{
		{Kind: contracts.ValueTerm, Raw: "dầu", Start: 6, End: 11, Value: contracts.Value{Kind: contracts.ValueTerm, Text: "fuel"}}}}
	e := ent("EX-03", "equipment")
	e.Start, e.End = 0, 5
	r := s.Classify(in, contracts.Resolution{Entities: []contracts.EntityRef{e}}, testNow)
	if r.Intent.Name != "" || !slices.Equal(r.NeedMeaning, []string{"q"}) {
		t.Errorf("muốn hỏi lại nghĩa số liệu [q], được intent=%q needMeaning=%v", r.Intent.Name, r.NeedMeaning)
	}
}

func TestTiedIntentAndMissingTermKeepAliasCandidates(t *testing.T) {
	yes := func(string) bool { return true }
	slots := []SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}, {Name: "period", From: "period", Default: "today"}}
	s, err := Compile([]Def{
		{Name: "a", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Terms: []string{"fuel"}, Capability: "metrics.read", Slots: slots},
		{Name: "b", Route: "SQL_QUERY", Keywords: []string{"báo"}, Terms: []string{"fuel"}, Capability: "metrics.read", Slots: slots},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	ex, dz := ent("EX-03", "equipment"), ent("DZ-03", "equipment")
	m3 := alias("máy 03", "equipment", ex, dz)
	fuel := contracts.Span{Kind: contracts.ValueTerm, Raw: "dầu", Value: contracts.Value{Kind: contracts.ValueTerm, Text: "fuel"}}
	for _, c := range []struct {
		name   string
		raw    string
		spans  []contracts.Span
		res    contracts.Resolution
		tie    bool
		wantID []string
	}{
		{"hoà ý định + bí danh mơ hồ", "máy 03 cấp báo dầu", []contracts.Span{fuel}, contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{m3}}, true, []string{"EX-03", "DZ-03"}},
		{"thiếu thuật ngữ + bí danh mơ hồ", "máy 03 cấp bao nhiêu", nil, contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{m3}}, false, []string{"EX-03", "DZ-03"}},
		{"hoà ý định, máy đã rõ: không có ứng viên", "EX-03 cấp báo dầu", []contracts.Span{fuel}, contracts.Resolution{Entities: []contracts.EntityRef{ex}}, true, nil},
		{"thiếu thuật ngữ, máy đã rõ: không có ứng viên", "EX-03 cấp bao nhiêu", nil, contracts.Resolution{Entities: []contracts.EntityRef{ex}}, false, nil},
	} {
		r := s.Classify(contracts.NormalizedInput{Raw: c.raw, Spans: c.spans}, c.res, testNow)
		if c.tie && len(r.Ambiguous) != 2 || !c.tie && len(r.NeedTerm) == 0 {
			t.Errorf("%s: không phải kết quả muốn thử: Ambiguous = %v, NeedTerm = %v", c.name, r.Ambiguous, r.NeedTerm)
			continue
		}
		if got := ids(r.Candidates); !slices.Equal(got, c.wantID) {
			t.Errorf("%s: Candidates = %v, muốn %v", c.name, got, c.wantID)
		}
	}
}

func TestPremiseClauseDoesNotOverrideIntent(t *testing.T) {
	yes := func(string) bool { return true }
	slots := []SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}, {Name: "period", From: "period", Default: "today"}}
	def := func(name string, weak bool, kw ...string) Def {
		prio := 2
		if weak {
			prio = 1
		}
		return Def{Name: name, Route: "SQL_QUERY", Weak: weak, Keywords: kw, Terms: []string{"fuel"}, Capability: "metrics.read", Slots: slots,
			MetricByTerm: map[string]string{"fuel": name}, Priority: prio}
	}
	s, err := Compile([]Def{def("dung", false, "dùng"), def("phieu", false, "phiếu kho", "xuất kho"), def("chung", true, "bao nhiêu")}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	s.SetOptions(Options{FocusMarkers: []string{"đúng không"}, QuantityMarkers: []string{"bao nhiêu"}, NeutralWords: []string{"vậy", "nhưng", "rồi"}})
	ex := ent("EX-03", "equipment")
	for _, c := range []struct {
		name, raw, nums string
		wantIntent      string
	}{
		{"con số ở mệnh đề trước + chỉ số riêng ở mệnh đề hỏi: mệnh đề hỏi quyết định",
			"phiếu kho ghi 3850 rồi, nhưng hôm nay EX-03 dùng hết bao nhiêu dầu", "3850", "dung"},
		{"đối chứng: mệnh đề trước KHÔNG có con số — dẫn đề vẫn nói chỉ số, hai chỉ số hoà nhau",
			"phiếu kho rồi, nhưng hôm nay EX-03 dùng hết bao nhiêu dầu", "", ""},
		{"đối chứng: mệnh đề hỏi không có chỉ số riêng (chỉ 'bao nhiêu') — chỉ số của mệnh đề trước còn tác dụng",
			"phiếu kho ghi 3850 rồi, nhưng hôm nay EX-03 hết bao nhiêu dầu", "3850", "phieu"},
		{"đối chứng: mệnh đề hỏi chỉ là cái đuôi có nhãn ('phiếu số 912', không con số) — câu hỏi nằm ở mệnh đề trước",
			"EX-03 hôm nay dùng 3850 L dầu, theo phiếu số 912 đúng không", "3850", "dung"},
		{"mệnh đề hỏi chỉ còn cụm xác nhận: câu hỏi áp cho mệnh đề liền trước nó, mệnh đề xa hơn là ngữ cảnh",
			"phiếu kho ghi 3850 rồi, vậy EX-03 hôm nay dùng 3850 L dầu, đúng không", "3850 3850", "dung"},
		{"một mệnh đề: không đổi", "EX-03 hôm nay dùng bao nhiêu dầu, theo phiếu kho", "", ""},
	} {
		in := contracts.NormalizedInput{Raw: c.raw, Spans: []contracts.Span{{Kind: contracts.ValueTerm, Raw: "dầu", Value: contracts.Value{Kind: contracts.ValueTerm, Text: "fuel"}}}}
		from := 0
		for _, n := range strings.Fields(c.nums) {
			i := from + strings.Index(c.raw[from:], n)
			in.Spans = append(in.Spans, contracts.Span{Kind: contracts.ValueNumber, Raw: n, Start: i, End: i + len(n), Value: contracts.Value{Kind: contracts.ValueNumber, Number: n}})
			from = i + len(n)
		}
		e := ex
		e.Start, e.End = strings.Index(c.raw, "EX-03"), strings.Index(c.raw, "EX-03")+5
		if e.Start < 0 {
			e.Start, e.End = 0, 0
		}
		r := s.Classify(in, contracts.Resolution{Entities: []contracts.EntityRef{e}}, testNow)
		if r.Intent.Name != c.wantIntent {
			t.Errorf("%s: ý định = %q (hoà %v), muốn %q", c.name, r.Intent.Name, r.Ambiguous, c.wantIntent)
		}
	}
}

func TestComparisonUsesUserMentionedPair(t *testing.T) {
	yes := func(string) bool { return true }
	slots := []SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}, {Name: "period", From: "period", Default: "today"}}
	metricDef := func(name, metric string, kw ...string) Def {
		return Def{Name: name, Route: "SQL_QUERY", Keywords: kw, Terms: []string{"fuel"}, MetricByTerm: map[string]string{"fuel": metric},
			Capability: "metrics.read", Slots: slots, Priority: 20}
	}
	s, err := Compile([]Def{
		metricDef("a", "ma", "cấp"), metricDef("b", "mb", "báo", "cảm biến"), metricDef("c", "mc", "hoá đơn"),
		{Name: "v", Route: "CALCULATION", Keywords: []string{"chênh"}, Terms: []string{"fuel"}, Derived: "d_ab", Capability: "metrics.read", Slots: slots, Priority: 30},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	s.SetOptions(Options{ComparisonMarkers: []string{"nhiều hơn"}, DerivedOperands: func(d string) (string, string, bool) { return "ma", "mb", d == "d_ab" }})
	ex := ent("EX-03", "equipment")
	for _, c := range []struct {
		name, raw string
		intent    string
		compare   string
	}{
		{"cặp mặc định (đúng thứ tự)", "cấp báo chênh", "v", ""},
		{"cặp mặc định (ngược thứ tự)", "báo cấp chênh", "v", ""},
		{"một chỉ số trong cặp mặc định", "báo chênh", "v", ""},
		{"không nêu chỉ số nào: cặp mặc định", "chênh", "v", ""},
		{"cặp KHÁC cặp mặc định: so đúng cặp, vế nhắc trước đứng trước", "hoá đơn báo chênh", "c", "b"},
		{"cặp khác cặp mặc định (một chỉ số trong, một ngoài)", "cấp hoá đơn chênh", "a", "c"},
		{"một chỉ số ngoài cặp mặc định: không có cặp để trả thay người hỏi", "hoá đơn chênh", "", ""},
		{"ba chỉ số: không có cặp để trả thay người hỏi", "cấp báo hoá đơn chênh", "", ""},
		{"cụm so sánh, số cụm khớp không quyết định: 'cảm biến … báo' (2 cụm) không thắng 'cấp' (1 cụm)", "cấp nhiều hơn cảm biến báo", "a", "b"},
		{"hai chỉ số không dấu hiệu so sánh: hoà, hỏi lại", "cấp báo", "", ""},
		{"cụm so sánh mà chỉ một chỉ số: như thường", "cấp nhiều hơn", "a", ""},
	} {
		in := contracts.NormalizedInput{Raw: c.raw, Spans: []contracts.Span{{Kind: contracts.ValueTerm, Raw: "dầu", Value: contracts.Value{Kind: contracts.ValueTerm, Text: "fuel"}}}}
		r := s.Classify(in, contracts.Resolution{Entities: []contracts.EntityRef{ex}}, testNow)
		if r.Intent.Name != c.intent || r.Compare != c.compare || (c.intent == "" && len(r.Ambiguous) == 0) {
			t.Errorf("%s: ý định = %q, so sánh với %q, hỏi lại %v; muốn ý định %q, so sánh với %q", c.name, r.Intent.Name, r.Compare, r.Ambiguous, c.intent, c.compare)
		}
	}
}

func TestUnsupportedMeaningDetection(t *testing.T) {
	yes := func(string) bool { return true }
	slots := []SlotDef{{Name: "subject", From: "entity", Types: []string{"equipment"}, Required: true}, {Name: "period", From: "period", Default: "today"}}
	s, err := Compile([]Def{
		{Name: "q", Route: "SQL_QUERY", Keywords: []string{"nhận"}, Terms: []string{"fuel"}, MetricByTerm: map[string]string{"fuel": "m"}, Capability: "metrics.read", Slots: slots, Priority: 2},
		{Name: "sop", Route: "RAG", Keywords: []string{"quy trình"}, Capability: "documents.read"},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	s.SetOptions(Options{FocusMarkers: []string{"đúng không"}, QuantityMarkers: []string{"bao nhiêu"}, Unsupported: []Unsupported{
		{Name: "warning", Template: "t1", Cues: []string{"cảnh báo"}},
		{Name: "write", Template: "t2", Cues: []string{"ghi nhận"}, NeedsValue: true},
	}})
	ex := ent("EX-03", "equipment")
	for _, c := range []struct {
		name, raw string
		noEntity  bool
		want      []string
		intent    string
	}{
		{"cụm cảnh báo", "cảnh báo nhận dầu", false, []string{"warning"}, ""},
		{"lệnh ghi: có con số, không phải câu hỏi", "ghi nhận 3850 dầu", false, []string{"write"}, ""},
		{"ghi nhận không có con số: câu hỏi như thường, 'nhận' của 'ghi nhận' không phải từ khoá", "ghi nhận dầu", false, nil, ""},
		{"ghi nhận có con số nhưng là câu xác nhận", "ghi nhận 3850 dầu đúng không", false, nil, ""},
		{"ghi nhận có con số nhưng hỏi lượng", "ghi nhận 3850 bao nhiêu dầu", false, nil, ""},
		{"câu hỏi quy trình về cảnh báo: tri thức trả lời được", "quy trình cảnh báo nhận dầu", false, nil, "q"},
		{"không thực thể: không phải nghĩa chưa hỗ trợ, phân loại như cũ", "cảnh báo nhận dầu", true, nil, "q"},
		{"cụm cảnh báo ở mệnh đề ngữ cảnh nêu con số: vẫn tính", "cảnh báo ghi 3850, vậy nhận bao nhiêu dầu", false, []string{"warning"}, ""},
		{"lệnh ghi đứng đầu mệnh đề ngữ cảnh: vẫn tính", "ghi nhận 3850 dầu, vậy nhận bao nhiêu dầu", false, []string{"write"}, ""},
		{"nguồn + động từ ở mệnh đề ngữ cảnh: không phải lệnh", "phiếu kho ghi nhận 3850, vậy nhận bao nhiêu dầu", false, nil, "q"},
		{"cụm đuôi hỏi áp cho mệnh đề trước: câu xác nhận, không phải lệnh", "ghi nhận 3850 dầu, đúng không", false, nil, ""},
	} {
		in := contracts.NormalizedInput{Raw: c.raw, Spans: []contracts.Span{{Kind: contracts.ValueTerm, Raw: "dầu", Value: contracts.Value{Kind: contracts.ValueTerm, Text: "fuel"}}}}
		if i := strings.Index(c.raw, "3850"); i >= 0 {
			in.Spans = append(in.Spans, contracts.Span{Kind: contracts.ValueNumber, Raw: "3850", Start: i, End: i + 4, Value: contracts.Value{Kind: contracts.ValueNumber, Number: "3850"}})
		}
		res := contracts.Resolution{Entities: []contracts.EntityRef{ex}}
		if c.noEntity {
			res = contracts.Resolution{}
		}
		r := s.Classify(in, res, testNow)
		var got []string
		for _, u := range r.Unsupported {
			got = append(got, u.Name)
		}
		if !slices.Equal(got, c.want) {
			t.Errorf("%s: nghĩa chưa hỗ trợ = %v, muốn %v", c.name, got, c.want)
		}
		if len(c.want) > 0 && (r.Intent.Name != "" || len(r.NeedMeaning) == 0) {
			t.Errorf("%s: muốn hỏi lại, được ý định %q, NeedMeaning %v", c.name, r.Intent.Name, r.NeedMeaning)
		}
		if len(c.want) == 0 && r.Intent.Name != c.intent {
			t.Errorf("%s: ý định = %q, muốn %q", c.name, r.Intent.Name, c.intent)
		}
	}
}

func TestCompoundMetricAndProcedureKeepsMetricOnConflictOrInvalidDate(t *testing.T) {
	yes := func(string) bool { return true }
	set, err := Compile([]Def{
		{Name: "q", Route: "SQL_QUERY", Keywords: []string{"cấp"}, Capability: "metrics.read",
			Slots: []SlotDef{
				{Name: "subject", From: "entity", Types: []string{"equipment", "project"}, Required: true},
				{Name: "period", From: "period", Default: "today"},
			}},
		{Name: "sop", Route: "RAG", Keywords: []string{"quy trình"}, Capability: "documents.read"},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	ex, rl, dz := ent("EX-03", "equipment"), ent("RL-02", "equipment"), ent("DZ-03", "equipment")
	const raw = "cấp bao nhiêu và quy trình thế nào"
	for _, c := range []struct {
		name         string
		res          contracts.Resolution
		spans        []contracts.Span
		invalid      []string
		wantIntent   string
		wantMissing  []string
		wantKnowl    string
		wantEntities []string
	}{
		{"hai máy, không ngày", contracts.Resolution{Entities: []contracts.EntityRef{ex, rl}}, nil, nil, "q", []string{"subject"}, "", []string{"EX-03", "RL-02"}},
		{"một máy rõ và một bí danh mơ hồ khác máy đó", contracts.Resolution{Entities: []contracts.EntityRef{rl}, Ambiguous: []contracts.AmbiguousMention{alias("máy 03", "equipment", ex, dz)}},
			nil, nil, "q", []string{"subject"}, "", []string{"EX-03", "DZ-03"}},
		{"hai máy và ngày hỏng", contracts.Resolution{Entities: []contracts.EntityRef{ex, rl}}, nil, []string{"31/02"}, "q", []string{"subject", "period"}, "", []string{"EX-03", "RL-02"}},
		{"không máy, có ngày hỏng", contracts.Resolution{}, nil, []string{"31/02"}, "q", []string{"subject", "period"}, "", nil},
		{"hai máy, có ngày", contracts.Resolution{Entities: []contracts.EntityRef{ex, rl}}, []contracts.Span{day("hôm nay", "2026-10-19")}, nil, "q", []string{"subject"}, "", []string{"EX-03", "RL-02"}},
		{"không máy, có ngày", contracts.Resolution{}, []contracts.Span{day("hôm nay", "2026-10-19")}, nil, "q", []string{"subject"}, "", nil},
		{"một máy, không ngày: HYBRID", contracts.Resolution{Entities: []contracts.EntityRef{ex}}, nil, nil, "q", nil, "sop", nil},
		{"không máy, không ngày: câu hỏi quy trình", contracts.Resolution{}, nil, nil, "sop", nil, "", nil},
	} {
		in := contracts.NormalizedInput{Raw: raw, Spans: c.spans, InvalidDates: c.invalid}
		r := set.Classify(in, c.res, testNow)
		if r.Intent.Name != c.wantIntent {
			t.Errorf("%s: ý định = %q, muốn %q", c.name, r.Intent.Name, c.wantIntent)
			continue
		}
		if !slices.Equal(r.Intent.Missing, c.wantMissing) {
			t.Errorf("%s: Missing = %v, muốn %v", c.name, r.Intent.Missing, c.wantMissing)
		}
		if r.Knowledge != c.wantKnowl {
			t.Errorf("%s: Knowledge = %q, muốn %q", c.name, r.Knowledge, c.wantKnowl)
		}
		if got := ids(r.Unclear.Entities); !slices.Equal(got, c.wantEntities) {
			t.Errorf("%s: Unclear.Entities = %v, muốn %v", c.name, got, c.wantEntities)
		}
	}
}

func TestPureProcedureQueryWithMultipleEntitiesAvoidsSpuriousClarification(t *testing.T) {
	yes := func(string) bool { return true }
	set, err := Compile([]Def{
		{Name: "q", Route: "SQL_QUERY", Keywords: []string{"cấp", "phiếu kho"}, Capability: "metrics.read", Priority: 20,
			Slots: []SlotDef{
				{Name: "subject", From: "entity", Types: []string{"equipment", "project"}, Required: true},
				{Name: "period", From: "period", Default: "today"},
			}},
		{Name: "sop", Route: "RAG", Keywords: []string{"quy trình", "thủ tục", "khi lệch", "phải làm gì"}, Capability: "documents.read", Priority: 25},
		{Name: "greeting", Route: "CLARIFICATION", Keywords: []string{"xin chào"}, Priority: 1},
	}, yes, yes)
	if err != nil {
		t.Fatal(err)
	}
	ex, rl := ent("EX-03", "equipment"), ent("RL-02", "equipment")
	res := contracts.Resolution{Entities: []contracts.EntityRef{ex, rl}}
	in := func(raw string) contracts.NormalizedInput { return contracts.NormalizedInput{Raw: raw} }

	if r := set.Classify(in("Khi lệch phiếu kho của EX-03 và RL-02 thì phải làm gì?"), res, testNow); r.Intent.Name != "q" {
		t.Errorf("không có dấu hiệu nào khai: ý định = %q, muốn q (hỏi lại, an toàn)", r.Intent.Name)
	}

	set.SetOptions(Options{QuantityMarkers: []string{"bao nhiêu", "định mức"}, FocusMarkers: []string{"đúng không"}})
	for _, c := range []struct {
		raw  string
		want string
		why  string
	}{
		{"Khi lệch phiếu kho của EX-03 và RL-02 thì phải làm gì?", "sop", "một mệnh đề: từ khoá số liệu yếu cạnh từ khoá quy trình"},
		{"Thủ tục xin cấp dầu cho EX-03 và RL-02?", "sop", "một mệnh đề"},
		{"Phiếu kho của EX-03 và RL-02 lệch thì phải làm gì?", "sop", "từ khoá số liệu đứng đầu nhưng cùng mệnh đề với từ khoá quy trình"},
		{"Khi lệch phiếu kho của EX-03 và RL-02, thì phải làm gì?", "sop", "mệnh đề đầu có từ khoá quy trình, mệnh đề sau không có từ khoá số liệu"},
		{"Cấp dầu cho EX-03 và RL-02 cần thủ tục gì?", "sop", "một mệnh đề"},
		{"Quy trình định mức cấp dầu cho EX-03 và RL-02 là gì?", "q", "cụm hỏi lượng 'định mức' (đứng một mình trong câu quy trình)"},
		{"Xin chào, khi lệch phiếu kho của EX-03 và RL-02 thì phải làm gì?", "sop", "lời chào không phải từ khoá số liệu"},
		{"Thủ tục xin cấp dầu cho EX-03 và RL-02 là gì, mỗi máy được cấp bao nhiêu?", "q", "cụm hỏi lượng"},
		{"Khi lệch phiếu kho thì phải làm gì, EX-03 và RL-02 được cấp 3850 L đúng không?", "q", "cụm xác nhận"},
		{"EX-03 và RL-02 được cấp thế nào, quy trình xử lý khi lệch là gì?", "q", "mệnh đề riêng chỉ có từ khoá số liệu"},
		{"Cấp dầu cho EX-03 và RL-02. Quy trình xử lý khi lệch là gì?", "q", "câu riêng chỉ có từ khoá số liệu"},
		{"Quy trình xử lý định mức cấp cho EX-03 và RL-02 là gì?", "q", "cụm hỏi lượng 'định mức'"},
	} {
		if r := set.Classify(in(c.raw), res, testNow); r.Intent.Name != c.want {
			t.Errorf("%q (%s): ý định = %q, muốn %q", c.raw, c.why, r.Intent.Name, c.want)
		}
	}

	if r := set.Classify(contracts.NormalizedInput{Raw: "Khi lệch phiếu kho của EX-03 và RL-02 thì phải làm gì?", InvalidDates: []string{"31/02"}}, res, testNow); r.Intent.Name != "q" {
		t.Errorf("ngày hỏng: ý định = %q, muốn q", r.Intent.Name)
	}
	dated := contracts.NormalizedInput{Raw: "Khi lệch phiếu kho của EX-03 và RL-02 hôm nay thì phải làm gì?", Spans: []contracts.Span{day("hôm nay", "2026-10-19")}}
	if r := set.Classify(dated, res, testNow); r.Intent.Name != "q" {
		t.Errorf("có mốc ngày: ý định = %q, muốn q", r.Intent.Name)
	}
}
