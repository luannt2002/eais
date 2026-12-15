package evidence

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

func TestApplyDraftGuards(t *testing.T) {
	ApplyDraftGuards(nil)
	empty := &contracts.Draft{}
	ApplyDraftGuards(empty)
	if empty.Refused || empty.Text != "" {
		t.Fatalf("empty draft mutated: %+v", empty)
	}

	d := &contracts.Draft{Text: "<think>internal chain</think>Kết quả là 10 ngày."}
	ApplyDraftGuards(d)
	if d.Refused || strings.Contains(d.Text, "internal chain") || d.Text != "Kết quả là 10 ngày." {
		t.Fatalf("reasoning strip failed: %+v", d)
	}

	unsupported := &contracts.Draft{Text: "Câu một [UNSUPPORTED] Câu hai [UNSUPPORTED]"}
	ApplyDraftGuards(unsupported)
	if !unsupported.Refused {
		t.Fatalf("expected unsupported critique to set Refused, got %+v", unsupported)
	}

	supported := &contracts.Draft{Text: "Câu một [SUPPORTED] Câu hai [SUPPORTED]"}
	ApplyDraftGuards(supported)
	if supported.Refused || strings.Contains(supported.Text, "[SUPPORTED]") {
		t.Fatalf("expected supported critique to clean without refusing, got %+v", supported)
	}

	degen := &contracts.Draft{Text: strings.Repeat("lặp lại câu này nhiều lần ", 15)}
	ApplyDraftGuards(degen)
	if !degen.Refused {
		t.Fatalf("expected degenerated draft to set Refused, got %+v", degen)
	}
}

func TestReferenceLabeling(t *testing.T) {
	prefixes := []string{"ref:", "", "sample/"}
	for _, tc := range []struct {
		docID string
		want  bool
	}{
		{"ref:doc-1", true},
		{"sample/policy", true},
		{"policy/doc-1", false},
		{"", false},
	} {
		if got := IsReference(prefixes, tc.docID); got != tc.want {
			t.Errorf("IsReference(%q) = %v, want %v", tc.docID, got, tc.want)
		}
	}

	ev := []contracts.Evidence{
		{ID: "1", Source: contracts.SourceRef{DocumentID: "ref:a", Name: "Doc A"}},
		{ID: "2", Source: contracts.SourceRef{DocumentID: "ref:b", Name: ReferenceLabel + "Doc B"}},
		{ID: "3", Source: contracts.SourceRef{DocumentID: "own:c", Name: "Doc C"}},
	}
	labeled := LabelReferences(prefixes, ev)
	if labeled[0].Source.Name != ReferenceLabel+"Doc A" {
		t.Fatalf("labeled[0] = %q", labeled[0].Source.Name)
	}
	if labeled[1].Source.Name != ReferenceLabel+"Doc B" {
		t.Fatalf("labeled[1] must not double-prefix: %q", labeled[1].Source.Name)
	}
	if labeled[2].Source.Name != "Doc C" {
		t.Fatalf("labeled[2] should be unchanged: %q", labeled[2].Source.Name)
	}
	if ev[0].Source.Name != "Doc A" {
		t.Fatal("LabelReferences must not mutate input slice")
	}
	if unchanged := LabelReferences(nil, ev); len(unchanged) != len(ev) {
		t.Fatalf("LabelReferences with empty prefixes returned %d items", len(unchanged))
	}
}

func TestKnowledgePartTopicAndSectionRefs(t *testing.T) {
	for _, tc := range []struct {
		name string
		raw  string
		kw   []string
		want string
	}{
		{"mixed clauses", "Tổng xuất 100 tấn; quy trình nghỉ phép là gì?", []string{"quy trình"}, "quy trình nghỉ phép là gì?"},
		{"all match returns empty", "quy trình nghỉ phép", []string{"quy trình"}, ""},
		{"none match returns empty", "tổng xuất 100 tấn", []string{"quy trình"}, ""},
	} {
		if got := KnowledgePart(tc.raw, tc.kw); got != tc.want {
			t.Errorf("%s: KnowledgePart = %q, want %q", tc.name, got, tc.want)
		}
	}

	in := contracts.NormalizedInput{
		Raw: "Xe EX-01 xuất 100 tấn ngày 01/05",
		Spans: []contracts.Span{
			{Kind: contracts.ValueTerm, Start: 0, End: 2},
			{Kind: contracts.ValueQuantity, Start: 14, End: 21},
		},
	}
	topic := KnowledgeTopic(in)
	if !strings.HasPrefix(topic, "Xe") || strings.Contains(topic, "100") {
		t.Fatalf("KnowledgeTopic = %q", topic)
	}

	eng, err := normalization.Compile(normalization.Lexicon{
		Terms: []normalization.TermDef{
			{Term: "quy_dinh", Label: "Điều", Aliases: []string{"điều"}},
		},
		Abbreviations: []normalization.AbbrDef{
			{Abbr: "Đ", Meanings: []normalization.AbbrMeaning{{Term: "quy_dinh", Default: true}}},
		},
		Codes: []normalization.CodeDef{
			{Type: "iso", Pattern: `(?i)ISO\s*-?\s*(?P<n>\d+)`, Format: "ISO-{n}", Upper: true},
		},
	})
	if err != nil {
		t.Fatalf("Compile lexicon: %v", err)
	}
	now := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	norm := eng.Normalize("Xem Đ 5, iso 9001 theo bảng 2.1", normalization.Options{Now: now})
	canon := CanonCodes(eng, norm, now)
	if !strings.Contains(canon.Raw, "ISO-9001") {
		t.Fatalf("CanonCodes = %q, want ISO-9001", canon.Raw)
	}
	expanded := ExpandAbbr(eng, norm, now)
	if !strings.Contains(expanded.Raw, "Điều 5") || !strings.Contains(expanded.Raw, "ISO-9001") {
		t.Fatalf("ExpandAbbr = %q, want Điều 5 and ISO-9001", expanded.Raw)
	}

	refsNoDoc := SectionRefs(expanded, false)
	refsWithDoc := SectionRefs(expanded, true)
	keysNoDoc := make([]string, len(refsNoDoc))
	for i, r := range refsNoDoc {
		keysNoDoc[i] = r.Key
	}
	keysWithDoc := make([]string, len(refsWithDoc))
	for i, r := range refsWithDoc {
		keysWithDoc[i] = r.Key
	}
	if !slices.Contains(keysNoDoc, "dieu 5") {
		t.Fatalf("SectionRefs(docs=false) = %v, want dieu 5", keysNoDoc)
	}
	if !slices.Contains(keysWithDoc, "bang 2.1") {
		t.Fatalf("SectionRefs(docs=true) = %v, want bang 2.1", keysWithDoc)
	}
}
