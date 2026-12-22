package normalization

import (
	"slices"
	"testing"
)

func TestSplitQuestionsOmittedSubjectClause(t *testing.T) {
	for _, hoi := range []string{
		"Trong đồ án, sơn phủ mờ dùng chất thấm ướt nào, liều bao nhiêu phần trăm?",
		"Trong đồ án, sơn phủ mờ dùng chất thấm ướt nào, liều dùng bao nhiêu phần trăm?",
		"Trong đồ án, sơn phủ mờ dùng chất thấm ướt nào, liều bao nhiêu %?",
		"Trong đồ án, sơn phủ mờ dùng chất thấm ướt nào, liều là bao nhiêu?",
		"Sơn phủ mờ dùng chất thấm ướt nào và liều mấy phần trăm?",
	} {
		if got := SplitQuestions(hoi); got != nil {
			t.Errorf("%q: vế sau lược chủ ngữ mà vẫn tách %q", hoi, got)
		}
	}

	hoi := "Trong đồ án, sơn phủ mờ dùng chất thấm ướt nào và sơn lót pha theo công thức nào?"
	want := []string{"Trong đồ án, sơn phủ mờ dùng chất thấm ướt nào", "Trong đồ án, sơn lót pha theo công thức nào?"}
	if got := SplitQuestions(hoi); !slices.Equal(got, want) {
		t.Errorf("%q: tách %q, muốn %q", hoi, got, want)
	}
}

func TestContentWordsStripsCountNouns(t *testing.T) {
	got := ContentWords("mt024 lieu dung bn z a, e hoi wax vs 2516 ok chưa mn ơi")
	for _, w := range []string{"bn", "z", "e", "vs", "ok", "mn", "ơi"} {
		if slices.Contains(got, w) {
			t.Errorf("chữ đệm %q còn trong từ nội dung %v", w, got)
		}
	}
	for _, w := range []string{"mt024", "lieu", "dung", "wax", "2516"} {
		if !slices.Contains(got, w) {
			t.Errorf("mất từ nội dung %q: %v", w, got)
		}
	}
}

func TestSplitQuestionsParallelSubjectClauses(t *testing.T) {
	for hoi, want := range map[string][]string{
		"Nghỉ phép năm được mấy ngày và nghỉ ốm được mấy ngày?": {"Nghỉ phép năm được mấy ngày", "nghỉ ốm được mấy ngày?"},
		"Định mức xi măng là bao nhiêu, cát là bao nhiêu?":      {"Định mức xi măng là bao nhiêu", "cát là bao nhiêu?"},
		"Nghỉ phép bắt đầu khi nào, nghỉ ốm mấy ngày?":          {"Nghỉ phép bắt đầu khi nào", "nghỉ ốm mấy ngày?"},
		"Xi măng dùng loại nào, cát là loại nào?":               {"Xi măng dùng loại nào", "cát là loại nào?"},
		"Dùng xi măng loại nào và cát vàng mua ở đâu?":          {"Dùng xi măng loại nào", "cát vàng mua ở đâu?"},
	} {
		if got := SplitQuestions(hoi); !slices.Equal(got, want) {
			t.Errorf("%q: tách %q, muốn %q", hoi, got, want)
		}
	}
}

func TestContentWordsShorthandMatchesTerm(t *testing.T) {
	if got := ContentWords("đổ bt mác 300 cho sàn"); !slices.Contains(got, "bt") {
		t.Errorf(`"bt" (bê tông) phải là từ nội dung: %q`, got)
	}
}

func TestMergeAccentedCountWords(t *testing.T) {
	got := ContentWords("son ban mo bi hong, minh oi, son nha")
	for _, w := range []string{"ban", "hong", "minh", "nha"} {
		if !slices.Contains(got, w) {
			t.Errorf("gõ không dấu %q là từ nội dung, bị bỏ: %v", w, got)
		}
	}
	got = ContentWords("bạn ơi mình hỏi sơn bán mờ hông nhỉ")
	for _, w := range []string{"bạn", "ơi", "hông", "nhỉ"} {
		if slices.Contains(got, w) {
			t.Errorf("chữ đệm %q gõ đúng dấu còn trong từ nội dung %v", w, got)
		}
	}
	if !slices.Contains(got, "mình") {
		t.Errorf("\"mình\" phải còn là từ nội dung (như main): %v", got)
	}
}
