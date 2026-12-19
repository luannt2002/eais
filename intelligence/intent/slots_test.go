package intent

import (
	"slices"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestSingleValueSlotResolution(t *testing.T) {
	ex, rl, prj := ent("EX-03", "equipment"), ent("RL-02", "equipment"), ent("PRJ-A", "project")
	dz := ent("DZ-03", "equipment")
	for _, c := range []struct {
		name          string
		res           contracts.Resolution
		spans         []contracts.Span
		subject, when string
	}{
		{"một máy, một ngày", contracts.Resolution{Entities: []contracts.EntityRef{ex}}, []contracts.Span{day("hôm nay", "2026-10-19")}, "EX-03", "2026-10-19"},
		{"không nêu ngày thì lấy mặc định hôm nay", contracts.Resolution{Entities: []contracts.EntityRef{ex}}, nil, "EX-03", "2026-10-19"},
		{"một máy nhắc hai lần", contracts.Resolution{Entities: []contracts.EntityRef{ex, ex}}, []contracts.Span{day("hôm nay", "2026-10-19")}, "EX-03", "2026-10-19"},
		{"một ngày viết hai cách", contracts.Resolution{Entities: []contracts.EntityRef{ex}}, []contracts.Span{day("hôm nay", "2026-10-19"), day("19/10", "2026-10-19")}, "EX-03", "2026-10-19"},
		{"máy rồi dự án chứa nó: máy là chủ thể", contracts.Resolution{Entities: []contracts.EntityRef{ex, prj}}, nil, "EX-03", "2026-10-19"},
		{"dự án rồi máy: theo thứ tự nhắc", contracts.Resolution{Entities: []contracts.EntityRef{prj, ex}}, nil, "PRJ-A", "2026-10-19"},
		{"một khoảng (tháng)", contracts.Resolution{Entities: []contracts.EntityRef{rl}}, []contracts.Span{day("tháng 9", "2026-09-01/2026-09-30")}, "RL-02", "2026-09-01/2026-09-30"},
		{"một máy rõ và bí danh mơ hồ chứa chính nó", contracts.Resolution{Entities: []contracts.EntityRef{ex}, Ambiguous: []contracts.AmbiguousMention{alias("máy 03", "equipment", ex, dz)}}, nil, "EX-03", "2026-10-19"},
		{"dự án và bí danh mơ hồ của máy", contracts.Resolution{Entities: []contracts.EntityRef{prj}, Ambiguous: []contracts.AmbiguousMention{alias("máy 03", "equipment", ex, dz)}}, nil, "PRJ-A", "2026-10-19"},
		{"cùng một bí danh mơ hồ nhắc hai lần", contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{alias("máy 03", "equipment", ex, dz), alias("máy 03", "equipment", ex, dz)}}, nil, "", "2026-10-19"},
	} {
		r := classifyRes(t, c.res, c.spans...)
		if got := slotText(r.Intent, "subject"); got != c.subject {
			t.Errorf("%s: subject = %q, muốn %q", c.name, got, c.subject)
		}
		if got := slotText(r.Intent, "period"); got != c.when {
			t.Errorf("%s: period = %q, muốn %q", c.name, got, c.when)
		}
		if r.Unclear.Any() {
			t.Errorf("%s: không có gì không rõ để hỏi lại, được %+v", c.name, r.Unclear)
		}
		wantMissing := 0
		if c.subject == "" {
			wantMissing = 1
		}
		if len(r.Intent.Missing) != wantMissing {
			t.Errorf("%s: Missing = %v", c.name, r.Intent.Missing)
		}
	}
}

func TestMultipleDistinctSlotValuesRejected(t *testing.T) {
	ex, rl, dz := ent("EX-03", "equipment"), ent("RL-02", "equipment"), ent("DZ-03", "equipment")
	e7, rl7 := ent("EX-07", "equipment"), ent("RL-07", "equipment")
	pa, pb := ent("PRJ-A", "project"), ent("PRJ-B", "project")
	today, yesterday := day("hôm nay", "2026-10-19"), day("hôm qua", "2026-10-18")
	res := func(es ...contracts.EntityRef) contracts.Resolution { return contracts.Resolution{Entities: es} }
	for _, c := range []struct {
		name         string
		res          contracts.Resolution
		spans        []contracts.Span
		wantMissing  []string
		subject      string
		when         string
		wantEntities []string
		wantPeriods  []string
	}{
		{"hai máy", res(ex, rl), nil, []string{"subject"}, "", "2026-10-19", []string{"EX-03", "RL-02"}, nil},
		{"hai máy theo thứ tự khác", res(rl, ex), nil, []string{"subject"}, "", "2026-10-19", []string{"RL-02", "EX-03"}, nil},
		{"một máy nhắc hai lần và một máy khác", res(ex, rl, ex), nil, []string{"subject"}, "", "2026-10-19", []string{"EX-03", "RL-02"}, nil},
		{"ba máy", res(ex, rl, dz), nil, []string{"subject"}, "", "2026-10-19", []string{"EX-03", "RL-02", "DZ-03"}, nil},
		{"hai dự án", res(pa, pb), nil, []string{"subject"}, "", "2026-10-19", []string{"PRJ-A", "PRJ-B"}, nil},
		{"hai máy kèm dự án chứa chúng", res(ex, rl, pa), nil, []string{"subject"}, "", "2026-10-19", []string{"EX-03", "RL-02"}, nil},
		{"một máy rõ và một bí danh mơ hồ khác máy đó", contracts.Resolution{Entities: []contracts.EntityRef{rl}, Ambiguous: []contracts.AmbiguousMention{alias("máy 03", "equipment", ex, dz)}},
			nil, []string{"subject"}, "", "2026-10-19", []string{"EX-03", "DZ-03"}, nil},
		{"hai bí danh mơ hồ khác nhau", contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{alias("máy 03", "equipment", ex, dz), alias("máy 07", "equipment", e7, rl7)}},
			nil, []string{"subject"}, "", "2026-10-19", []string{"EX-03", "DZ-03", "EX-07", "RL-07"}, nil},
		{"hai ngày", res(ex), []contracts.Span{today, yesterday}, []string{"period"}, "EX-03", "", nil, []string{"hôm nay", "hôm qua"}},
		{"hai ngày theo thứ tự khác", res(ex), []contracts.Span{yesterday, today}, []string{"period"}, "EX-03", "", nil, []string{"hôm qua", "hôm nay"}},
		{"hai đầu mút của một khoảng", res(ex), []contracts.Span{day("10/10", "2026-10-10"), day("15/10", "2026-10-15")}, []string{"period"}, "EX-03", "", nil, []string{"10/10", "15/10"}},
		{"hai tháng", res(pa), []contracts.Span{day("tháng 9", "2026-09-01/2026-09-30"), day("tháng 10", "2026-10-01/2026-10-31")}, []string{"period"}, "PRJ-A", "", nil, []string{"tháng 9", "tháng 10"}},
		{"một ngày và một tháng", res(ex), []contracts.Span{today, day("tháng 9", "2026-09-01/2026-09-30")}, []string{"period"}, "EX-03", "", nil, []string{"hôm nay", "tháng 9"}},
		{"ba kỳ, một kỳ lặp", res(ex), []contracts.Span{today, yesterday, day("19/10", "2026-10-19")}, []string{"period"}, "EX-03", "", nil, []string{"hôm nay", "hôm qua"}},
		{"hai máy và hai ngày", res(ex, rl), []contracts.Span{today, yesterday}, []string{"subject", "period"}, "", "", []string{"EX-03", "RL-02"}, []string{"hôm nay", "hôm qua"}},
	} {
		r := classifyRes(t, c.res, c.spans...)
		if !slices.Equal(r.Intent.Missing, c.wantMissing) {
			t.Errorf("%s: Missing = %v, muốn %v", c.name, r.Intent.Missing, c.wantMissing)
		}
		if got := slotText(r.Intent, "subject"); got != c.subject {
			t.Errorf("%s: subject = %q, muốn %q", c.name, got, c.subject)
		}
		if got := slotText(r.Intent, "period"); got != c.when {
			t.Errorf("%s: period = %q, muốn %q", c.name, got, c.when)
		}
		if got := ids(r.Unclear.Entities); !slices.Equal(got, c.wantEntities) {
			t.Errorf("%s: Unclear.Entities = %v, muốn %v", c.name, got, c.wantEntities)
		}
		if got := raws(r.Unclear.Periods); !slices.Equal(got, c.wantPeriods) {
			t.Errorf("%s: Unclear.Periods = %v, muốn %v", c.name, got, c.wantPeriods)
		}
		if len(r.Candidates) > 0 {
			t.Errorf("%s: thứ người hỏi viết rõ không phải bí danh mơ hồ, không được vào Candidates: %v", c.name, ids(r.Candidates))
		}
	}
}

func TestClarificationListsOnlyAmbiguousAliasCandidates(t *testing.T) {
	ex, rl, dz := ent("EX-03", "equipment"), ent("RL-02", "equipment"), ent("DZ-03", "equipment")
	e7, rl7, pa := ent("EX-07", "equipment"), ent("RL-07", "equipment"), ent("PRJ-A", "project")
	m3, m7 := alias("máy 03", "equipment", ex, dz), alias("máy 07", "equipment", e7, rl7)
	for _, c := range []struct {
		name string
		res  contracts.Resolution
		want []string
	}{
		{"một đã giải + một mơ hồ: chỉ ứng viên của bí danh", contracts.Resolution{Entities: []contracts.EntityRef{ex}, Ambiguous: []contracts.AmbiguousMention{m7}}, []string{"EX-07", "RL-07"}},
		{"đảo vai: lu 02 đã giải + máy 03 mơ hồ: chỉ ứng viên của bí danh", contracts.Resolution{Entities: []contracts.EntityRef{rl}, Ambiguous: []contracts.AmbiguousMention{m3}}, []string{"EX-03", "DZ-03"}},
		{"hai đã giải + một mơ hồ: vẫn chỉ ứng viên của bí danh", contracts.Resolution{Entities: []contracts.EntityRef{rl, e7}, Ambiguous: []contracts.AmbiguousMention{m3}}, []string{"EX-03", "DZ-03"}},
		{"hai mơ hồ: liệt kê ứng viên của cả hai bí danh", contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{m3, m7}}, []string{"EX-03", "DZ-03", "EX-07", "RL-07"}},
		{"hai đã giải (đối chứng): giữ cách liệt kê cũ", contracts.Resolution{Entities: []contracts.EntityRef{ex, rl}}, []string{"EX-03", "RL-02"}},
		{"ba đã giải (đối chứng): giữ cách liệt kê cũ", contracts.Resolution{Entities: []contracts.EntityRef{ex, rl, e7}}, []string{"EX-03", "RL-02", "EX-07"}},
		{"đã giải chứa trong bí danh: một chủ thể, không hỏi lại", contracts.Resolution{Entities: []contracts.EntityRef{ex}, Ambiguous: []contracts.AmbiguousMention{m3}}, nil},
		{"một dự án + một bí danh máy: khác loại, không tranh khe", contracts.Resolution{Entities: []contracts.EntityRef{pa}, Ambiguous: []contracts.AmbiguousMention{m3}}, nil},
	} {
		r := classifyRes(t, c.res)
		if got := ids(r.Unclear.Entities); !slices.Equal(got, c.want) {
			t.Errorf("%s: Unclear.Entities = %v, muốn %v", c.name, got, c.want)
		}
		if multi := len(c.want) > 0; multi != slices.Contains(r.Intent.Missing, "subject") {
			t.Errorf("%s: Missing = %v", c.name, r.Intent.Missing)
		}
	}
}

func TestInvalidDateDoesNotFallbackToDefaultPeriod(t *testing.T) {
	ex := ent("EX-03", "equipment")
	for _, c := range []struct {
		name  string
		bad   []string
		spans []contracts.Span
	}{
		{"ngày hỏng một mình", []string{"31/02"}, nil},
		{"ngày hỏng cạnh một ngày tốt", []string{"31/02"}, []contracts.Span{day("hôm nay", "2026-10-19")}},
		{"hai ngày hỏng", []string{"31/02", "32/10"}, nil},
	} {
		in := contracts.NormalizedInput{Raw: "được cấp bao nhiêu", Spans: c.spans, InvalidDates: c.bad}
		r := slotSet(t).Classify(in, contracts.Resolution{Entities: []contracts.EntityRef{ex}}, testNow)
		if !slices.Equal(r.Intent.Missing, []string{"period"}) {
			t.Errorf("%s: Missing = %v, muốn [period]", c.name, r.Intent.Missing)
		}
		if got := slotText(r.Intent, "period"); got != "" {
			t.Errorf("%s: period = %q — ngày hỏng không được rơi về ngày mặc định", c.name, got)
		}
		if got := slotText(r.Intent, "subject"); got != "EX-03" {
			t.Errorf("%s: subject = %q, muốn EX-03", c.name, got)
		}
		if !slices.Equal(r.Unclear.Invalid, c.bad) || len(r.Unclear.Periods) != 0 {
			t.Errorf("%s: Unclear = %+v, muốn Invalid = %v và không có Periods", c.name, r.Unclear, c.bad)
		}
	}
}

func TestNestedPeriodResolvesToNarrowestSpan(t *testing.T) {
	ex := ent("EX-03", "equipment")
	res := contracts.Resolution{Entities: []contracts.EntityRef{ex}}
	for _, c := range []struct {
		raw        string
		spans      [][3]string
		want       string
		wantRaws   []string
		wantNotMis bool
	}{
		{"EX-03 tháng 10 năm nay được cấp", [][3]string{{"tháng 10", "2026-10-01/2026-10-31"}, {"năm nay", "2026-01-01/2026-12-31"}}, "2026-10-01/2026-10-31", nil, true},
		{"EX-03 năm nay tháng 10 được cấp", [][3]string{{"năm nay", "2026-01-01/2026-12-31"}, {"tháng 10", "2026-10-01/2026-10-31"}}, "2026-10-01/2026-10-31", nil, true},
		{"EX-03 ngày 19/10 năm nay được cấp", [][3]string{{"ngày 19/10", "2026-10-19"}, {"năm nay", "2026-01-01/2026-12-31"}}, "2026-10-19", nil, true},
		{"EX-03 hôm qua trong tháng 10 được cấp", [][3]string{{"hôm qua", "2026-10-18"}, {"tháng 10", "2026-10-01/2026-10-31"}}, "2026-10-18", nil, true},
		{"EX-03 hôm nay thuộc tuần này được cấp", [][3]string{{"hôm nay", "2026-10-19"}, {"tuần này", "2026-10-19/2026-10-25"}}, "2026-10-19", nil, true},
		{"EX-03 ngày 19/10 của tháng 10 được cấp", [][3]string{{"ngày 19/10", "2026-10-19"}, {"tháng 10", "2026-10-01/2026-10-31"}}, "2026-10-19", nil, true},
		{"EX-03 hôm nay tháng 10 năm nay được cấp", [][3]string{{"hôm nay", "2026-10-19"}, {"tháng 10", "2026-10-01/2026-10-31"}, {"năm nay", "2026-01-01/2026-12-31"}}, "2026-10-19", nil, true},
		{"EX-03 tháng 10 và hôm qua được cấp", [][3]string{{"tháng 10", "2026-10-01/2026-10-31"}, {"hôm qua", "2026-10-18"}}, "", []string{"tháng 10", "hôm qua"}, false},
		{"EX-03 tuần trước, từ 12/10, được cấp", [][3]string{{"tuần trước", "2026-10-12/2026-10-18"}, {"12/10", "2026-10-12"}}, "", []string{"tuần trước", "12/10"}, false},
		{"EX-03 tháng 9 và tháng 10 được cấp", [][3]string{{"tháng 9", "2026-09-01/2026-09-30"}, {"tháng 10", "2026-10-01/2026-10-31"}}, "", []string{"tháng 9", "tháng 10"}, false},
		{"EX-03 từ 10/10 đến 15/10 được cấp", [][3]string{{"10/10", "2026-10-10"}, {"15/10", "2026-10-15"}}, "", []string{"10/10", "15/10"}, false},
		{"EX-03 tháng 9 tháng 10 được cấp", [][3]string{{"tháng 9", "2026-09-01/2026-09-30"}, {"tháng 10", "2026-10-01/2026-10-31"}}, "", []string{"tháng 9", "tháng 10"}, false},
		{"EX-03 tháng 10 rồi tuần này được cấp", [][3]string{{"tháng 10", "2026-10-01/2026-10-31"}, {"tuần này", "2026-10-19/2026-10-25"}}, "", []string{"tháng 10", "tuần này"}, false},
	} {
		var spans []contracts.Span
		for _, s := range c.spans {
			spans = append(spans, spanIn(c.raw, s[0], s[1]))
		}
		r := slotSet(t).Classify(contracts.NormalizedInput{Raw: c.raw, Spans: spans}, res, testNow)
		if got := slotText(r.Intent, "period"); got != c.want {
			t.Errorf("%q: period = %q, muốn %q", c.raw, got, c.want)
		}
		if c.wantNotMis != (len(r.Intent.Missing) == 0) {
			t.Errorf("%q: Missing = %v", c.raw, r.Intent.Missing)
		}
		if got := raws(r.Unclear.Periods); !slices.Equal(got, c.wantRaws) {
			t.Errorf("%q: Unclear.Periods = %v, muốn %v", c.raw, got, c.wantRaws)
		}
	}
}

func TestAliasCandidatesDedup(t *testing.T) {
	dz, ex, rl := ent("DZ-03", "equipment"), ent("EX-03", "equipment"), ent("RL-02", "equipment")
	res := contracts.Resolution{Ambiguous: []contracts.AmbiguousMention{
		alias("may 3", "equipment", dz, ex), alias("máy 03", "equipment", ex, dz, rl),
	}}
	var w Why
	got := aliasCandidates(res, &w)
	if want := []string{"DZ-03", "EX-03", "RL-02"}; !slices.Equal(ids(got), want) {
		t.Errorf("ứng viên = %v, muốn %v (mỗi thực thể một lần, theo thứ tự nhắc)", ids(got), want)
	}
	if len(w.Origins) != 3 {
		t.Errorf("nguồn ứng viên = %+v, muốn đúng 3 bản (mỗi ứng viên một)", w.Origins)
	}
}
