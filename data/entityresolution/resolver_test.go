package entityresolution

import (
	"context"
	"errors"
	"github.com/luannt2002/eais/core/contracts"
	"slices"
	"testing"
)

var dir = MemoryDirectory{
	{ID: "e1", Type: "equipment", Key: "EX-03", Name: "Máy xúc EX-03", Aliases: []Alias{{Text: "máy xúc 03"}, {Text: "MX-03"}}},
	{ID: "e2", Type: "equipment", Key: "RL-03", Name: "Lu rung RL-03", Aliases: []Alias{{Text: "lu 03"}}},
	{ID: "e3", Type: "equipment", Key: "EX-07", Name: "Máy xúc EX-07", Aliases: []Alias{{Text: "máy 07"}}},
	{ID: "p1", Type: "project", Key: "PRJ-A", Name: "Cầu A", Aliases: []Alias{{Text: "dự án A"}, {Text: "cầu A"}}},
	{ID: "t1", Type: "team", Key: "TEAM-SH", Name: "Sông Hồng FC", Aliases: []Alias{{Text: "Song Hong", Source: "provider:FeedAlpha"}, {Text: "SH FC", Source: "provider:FeedBeta"}}},

	{ID: "e4", Type: "equipment", Key: "DZ-03", Name: "Máy ủi DZ-03", Aliases: []Alias{{Text: "máy 03"}}},
}

func init() {
	dir[0].Aliases = append(dir[0].Aliases, Alias{Text: "máy 03"})
}

func in(s string) contracts.NormalizedInput { return contracts.NormalizedInput{Raw: s} }

func TestKey(t *testing.T) {
	cases := map[string]string{
		"MX-03":        "mx 3",
		"Máy  03":      "may 3",
		"EX03":         "ex 3",
		"Sông Hồng FC": "song hong fc",
		"cầu A":        "cau a",
		"0":            "0",
	}
	for s, want := range cases {
		if got := Key(s); got != want {
			t.Errorf("Key(%q) = %q, muốn %q", s, got, want)
		}
	}
}

func TestResolve(t *testing.T) {
	ctx := context.Background()
	cases := []struct {
		name      string
		text      string
		types     []string
		wantKeys  []string
		ambiguous int
	}{
		{"khoá chuẩn viết thường", "ex 03 hôm nay", nil, []string{"EX-03"}, 0},
		{"bí danh có dấu nối", "MX-03 lấy dầu", nil, []string{"EX-03"}, 0},
		{"cụm dài nhất thắng", "máy xúc 03 chạy 7h", nil, []string{"EX-03"}, 0},
		{"không dấu vẫn khớp", "du an A tong dau", nil, []string{"PRJ-A"}, 0},
		{"bí danh provider", "Song Hong thắng", nil, []string{"TEAM-SH"}, 0},
		{"lọc theo loại", "cầu A máy 07", []string{"project"}, []string{"PRJ-A"}, 0},
		{"hai thực thể", "cầu A và máy 07", nil, []string{"PRJ-A", "EX-07"}, 0},

		{"mơ hồ", "máy 03 hôm nay", nil, nil, 1},
		{"không có gì", "trời mưa", nil, nil, 0},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			res, err := Resolve(ctx, dir, in(c.text), c.types...)
			if err != nil {
				t.Fatal(err)
			}
			var keys []string
			for _, e := range res.Entities {
				keys = append(keys, e.Key)
			}
			if len(keys) != len(c.wantKeys) {
				t.Fatalf("%q → %v, muốn %v (mơ hồ: %+v)", c.text, keys, c.wantKeys, res.Ambiguous)
			}
			for k := range keys {
				if keys[k] != c.wantKeys[k] {
					t.Fatalf("%q → %v, muốn %v", c.text, keys, c.wantKeys)
				}
			}
			if len(res.Ambiguous) != c.ambiguous {
				t.Fatalf("%q: %d mơ hồ, muốn %d", c.text, len(res.Ambiguous), c.ambiguous)
			}
			if c.ambiguous == 1 && len(res.Ambiguous[0].Candidates) != 2 {
				t.Fatalf("mơ hồ phải liệt kê đủ 2 ứng viên: %+v", res.Ambiguous[0])
			}
		})
	}
}

type brokenDir struct{}

func (brokenDir) Entities(context.Context, ...string) ([]Entity, error) {
	return nil, errors.New("kết nối hỏng")
}

func TestResolveReportsMentionBytes(t *testing.T) {
	for _, text := range []string{"cấp 2k cho máy xúc 03 hôm nay", "Hôm nay MX-03 lấy dầu", "máy xúc 03"} {
		in := contracts.NormalizedInput{Raw: text}
		res, err := Resolve(context.Background(), dir, in)
		if err != nil || len(res.Entities) != 1 {
			t.Fatalf("%q: %v %+v", text, err, res)
		}
		e := res.Entities[0]
		got := text[e.Start:e.End]
		if got != "máy xúc 03" && got != "MX-03" {
			t.Errorf("%q: cụm [%d,%d) = %q, muốn đúng cụm tên máy", text, e.Start, e.End, got)
		}
	}
}

func TestDirectoryErrorCarriesInfraFaultLabel(t *testing.T) {
	_, err := Resolve(context.Background(), brokenDir{}, in("x"))
	if contracts.FaultOf(err) != "infra:directory" {
		t.Fatalf("lỗi danh mục phải mang nhãn hạ tầng, được %q", contracts.FaultOf(err))
	}
}

func TestPhase1Fix4_CompiledIndexMatchesResolve(t *testing.T) {
	entities := []Entity{
		{ID: "EX-03", Type: "machine", Key: "EX-03", Name: "Máy xúc 03", Aliases: []Alias{{Text: "máy 03", Source: "master"}}},
		{ID: "EX-04", Type: "machine", Key: "EX-04", Name: "Máy xúc 04", Aliases: []Alias{{Text: "máy 04", Source: "master"}}},
	}
	ci := Compile(entities)
	res := ci.Resolve(contracts.NormalizedInput{Raw: "Hôm nay máy 03 và EX-04 chạy tốt"})
	if len(res.Entities) != 2 {
		t.Fatalf("expected 2 entities, got %d (%+v)", len(res.Entities), res.Entities)
	}
	if res.Entities[0].ID != "EX-03" || res.Entities[1].ID != "EX-04" {
		t.Fatalf("unexpected resolved IDs: %+v", res.Entities)
	}
}

func TestResolveLongestPhraseWins(t *testing.T) {
	d := MemoryDirectory{
		{ID: "a", Type: "equipment", Key: "EX-03", Name: "Máy xúc EX-03", Aliases: []Alias{{Text: "máy 03"}}},
		{ID: "b", Type: "equipment", Key: "DZ-03", Name: "Máy ủi DZ-03", Aliases: []Alias{{Text: "máy 03"}, {Text: "máy 03 ủi"}}},
	}
	res, err := Resolve(context.Background(), d, in("máy 03 ủi hôm qua lấy bao nhiêu dầu"))
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entities) != 1 || res.Entities[0].Key != "DZ-03" || len(res.Ambiguous) != 0 {
		t.Errorf("muốn nhận cụm dài \"máy 03 ủi\" = DZ-03, không mơ hồ; được thực thể %+v, mơ hồ %+v", res.Entities, res.Ambiguous)
	}
}

func TestEntityResolutionExpandLineageCycleAndEdgeCases(t *testing.T) {
	var nilIdx *CompiledIndex
	if got := nilIdx.Resolve(contracts.NormalizedInput{Raw: "EX-03"}); len(got.Entities) != 0 {
		t.Fatalf("nil CompiledIndex should return empty resolution")
	}

	dir := MemoryDirectory{
		{ID: "PRJ-A", Type: "project", Key: "PRJ-A", Name: "Dự án A"},
		{ID: "EX-03", Type: "machine", Key: "EX-03", Name: "Máy xúc 03", Parent: "PRJ-A"},
		{ID: "CYC-1", Type: "machine", Key: "CYC-1", Name: "C1", Parent: "CYC-2"},
		{ID: "CYC-2", Type: "machine", Key: "CYC-2", Name: "C2", Parent: "CYC-1"},
	}

	ctx := context.Background()
	if got, err := Expand(ctx, dir, ""); err != nil || len(got) != 0 {
		t.Fatalf("Expand empty id = %v %v", got, err)
	}
	if got, err := Lineage(ctx, dir, ""); err != nil || len(got) != 0 {
		t.Fatalf("Lineage empty id = %v %v", got, err)
	}

	expanded, err := Expand(ctx, dir, "PRJ-A")
	if err != nil || !slices.Equal(expanded, []string{"PRJ-A", "EX-03"}) {
		t.Fatalf("Expand(PRJ-A) = %v %v", expanded, err)
	}
	lin, err := Lineage(ctx, dir, "EX-03")
	if err != nil || !slices.Equal(lin, []string{"EX-03", "PRJ-A"}) {
		t.Fatalf("Lineage(EX-03) = %v %v", lin, err)
	}

	cycExp, err := Expand(ctx, dir, "CYC-1")
	if err != nil || len(cycExp) != 2 {
		t.Fatalf("Expand cyclic graph = %v %v", cycExp, err)
	}
	cycLin, err := Lineage(ctx, dir, "CYC-1")
	if err != nil || len(cycLin) != 2 {
		t.Fatalf("Lineage cyclic graph = %v %v", cycLin, err)
	}

	machines, err := dir.Entities(ctx, "machine")
	if err != nil || len(machines) != 3 {
		t.Fatalf("MemoryDirectory filter = %d %v", len(machines), err)
	}
}

func TestResolveAmbiguousMentionBytes(t *testing.T) {
	for _, c := range []struct {
		text      string
		ambiguous []string
		entities  []string
	}{
		{"cấp 2k cho máy 03 hôm nay", []string{"máy 03"}, nil},
		{"Hôm nay MÁY 03 lấy dầu", []string{"MÁY 03"}, nil},
		{"MX-03 (máy 03) hôm nay được cấp 3850 L", []string{"máy 03"}, []string{"MX-03"}},
		{"máy 03 và máy 03", []string{"máy 03", "máy 03"}, nil},
		{"máy 07 rồi máy 03", []string{"máy 03"}, []string{"máy 07"}},
	} {
		res, err := Resolve(context.Background(), dir, contracts.NormalizedInput{Raw: c.text})
		if err != nil {
			t.Fatal(err)
		}
		var amb, ent []string
		for _, m := range res.Ambiguous {
			if m.End <= m.Start || m.End > len(c.text) {
				t.Errorf("%q: cụm mơ hồ %q không có vị trí hợp lệ [%d,%d)", c.text, m.Mention, m.Start, m.End)
				continue
			}
			amb = append(amb, c.text[m.Start:m.End])
		}
		for _, e := range res.Entities {
			ent = append(ent, c.text[e.Start:e.End])
		}
		if len(amb) != len(c.ambiguous) || (len(amb) > 0 && !equalStrings(amb, c.ambiguous)) {
			t.Errorf("%q: cụm mơ hồ = %q, muốn %q", c.text, amb, c.ambiguous)
		}
		if !equalStrings(ent, c.entities) {
			t.Errorf("%q: cụm rõ = %q, muốn %q", c.text, ent, c.entities)
		}
	}
}

func equalStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}
