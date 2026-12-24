package traces_test

import (
	"encoding/json"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/observability/traces"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"unicode"
	"unicode/utf8"
)

var secretCases = []struct{ name, piece, value string }{
	{"json api_key nháy kép", `{"api_key": "abc123xyz"}`, "abc123xyz"},
	{"password nháy kép", `password="hunter2pw"`, "hunter2pw"},
	{"json secret không khoảng trắng", `{"secret":"s3cr3tVal"}`, "s3cr3tVal"},
	{"token có dấu hai chấm", `token: "tok3nVal"`, "tok3nVal"},
	{"cookie", `Cookie: sid=cookieVal99`, "cookieVal99"},
	{"authorization bearer", `Authorization: "Bearer bearerVal123456"`, "bearerVal123456"},
	{"bearer đứng riêng", `Bearer bearerAlone987654`, "bearerAlone987654"},

	{"bí mật chứa dấu chấm câu", `token: "abc. tailSecret77"`, "tailSecret77"},
	{"bí mật chứa dấu phẩy và khoảng trắng", `password="alpha, betaSecret88"`, "betaSecret88"},

	{"bí mật chứa nháy kiểu chữ in", `{"api_key": "q”x99leak"}`, "x99leak"},
}

func secretQuestions(piece string) map[string]string {
	return map[string]string{
		"sau từ khoá":   "đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 được cấp 4k dầu " + piece + " đúng không?",
		"trước từ khoá": "đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 " + piece + " được cấp 4k dầu đúng không?",
	}
}

func TestTraceFull_DoubleQuotedSecretMasked(t *testing.T) {
	for _, c := range secretCases {
		for place, q := range secretQuestions(c.piece) {
			t.Run(c.name+"/"+place, func(t *testing.T) {
				turn := realTurn(t, realAsk(t), person("director", ""), q)
				if why, _ := json.Marshal(turn.Decision.Why); strings.Contains(string(why), c.value) {
					t.Errorf("Handle đã đưa %q vào giải thích TRƯỚC khi bản ghi được làm sạch: %s", c.value, why)
				}
				clean, err := traces.SanitizeRecord(traces.NewRecord(turn))
				if err != nil {
					t.Fatal(err)
				}
				b, _ := json.Marshal(clean)
				if strings.Contains(string(b), c.value) {
					t.Errorf("%q còn trong JSON bản ghi bền: %s", c.value, b)
				}
				if tab := traces.FormatTable(clean); strings.Contains(tab, c.value) {
					t.Errorf("%q còn trong bảng chữ:\n%s", c.value, tab)
				}
			})
		}
	}
}

func TestTraceFull_QuestionClauseQuotedVerbatim(t *testing.T) {
	s4 := stepOf(t, steps(t, person("director", ""), "đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 được cấp 4k dầu đúng không?"), "S4")
	want := "từ khoá lấy trong mệnh đề hỏi “vậy EX-03 được cấp 4k dầu đúng không” (mệnh đề chứa cụm xác nhận quyết định ý định, các mệnh đề trước là ngữ cảnh)"
	if !slices.Contains(strings.Split(s4.Reason, "; "), want) {
		t.Errorf("thiếu dòng %q trong lý do của S4:\n%s", want, s4.Reason)
	}
}

func bigDirectory(n int) entityresolution.MemoryDirectory {
	dir := entityresolution.MemoryDirectory{
		{ID: "PRJ-A", Type: "project", Key: "PRJ-A", Name: "Cầu A"},
		{ID: "PRJ-B", Type: "project", Key: "PRJ-B", Name: "Đường B"},
	}
	for i := range n {
		parent := "PRJ-A"
		if i%2 == 1 {
			parent = "PRJ-B"
		}
		id := fmt.Sprintf("MX-%02d", i+1)
		dir = append(dir, entityresolution.Entity{ID: id, Type: "equipment", Key: id, Name: "Máy " + id, Parent: parent,
			Aliases: []entityresolution.Alias{{Text: "máy 03", Source: "seed"}}})
	}
	return dir
}

func whyBytes(steps []traces.Step) (n int) {
	for _, s := range steps {
		n += len(s.Reason)
		for _, r := range s.Rejected {
			n += len(r)
		}
	}
	return n
}

const maxWhyBytes = 12 << 10

func TestTraceFull_BoundedSizeOnLongAmbiguousQuery(t *testing.T) {
	q := strings.Repeat("máy 03 ", 150) + "được cấp bao nhiêu dầu?"
	for _, pr := range []contracts.Principal{person("director", ""), person("site_engineer", "PRJ-A")} {
		t.Run(pr.Roles[0], func(t *testing.T) {
			a := realAsk(t)
			a.Deps.Directory = bigDirectory(42)
			turn := realTurn(t, a, pr, q)
			rec := traces.NewRecord(turn)
			t.Logf("phần giải thích của vết: %d byte (trần %d); câu %d ký tự, bí danh 42 ứng viên", whyBytes(rec.Steps), maxWhyBytes, len([]rune(q)))
			if n := whyBytes(rec.Steps); n > maxWhyBytes {
				t.Errorf("phần giải thích của vết dài %d byte, trần %d (câu %d ký tự, bí danh 42 ứng viên)", n, maxWhyBytes, len([]rune(q)))
			}
			s3 := stepOf(t, rec.Steps, "S3")
			if strings.Count(s3.Reason, "khớp 42 thực thể") > 1 {
				t.Errorf("dòng cụm mơ hồ phải gộp một dòng kèm số lần, không in lặp %d lần", strings.Count(s3.Reason, "khớp 42 thực thể"))
			}
			if !strings.Contains(s3.Reason, "ứng viên khác") {
				t.Errorf("danh sách 42 ứng viên phải bị cắt kiểu \"và N ứng viên khác\":\n%.600s", s3.Reason)
			}
		})
	}
}

func TestTraceFull_HidesOutOfScopeCandidateNameAndScope(t *testing.T) {
	eng := person("site_engineer", "PRJ-A")
	for _, q := range []string{"Máy 03 hôm nay được cấp bao nhiêu dầu?", "DZ-03 hôm nay được cấp bao nhiêu dầu?", "RL-02 và máy 03 hôm nay được cấp bao nhiêu dầu?"} {
		t.Run(q, func(t *testing.T) {
			rec := traces.NewRecord(realTurn(t, realAsk(t), eng, q))
			for _, st := range rec.Steps {
				if st.Stage != "S3" && st.Stage != "S4" {
					continue
				}
				all := text(st)
				for _, leak := range []string{"Máy ủi", "loại equipment", "loại project"} {
					if strings.Contains(all, leak) {
						t.Errorf("%s kể tên / loại của thực thể mà người hỏi (PRJ-A) không có quyền: %q trong:\n%s", st.Stage, leak, all)
					}
				}

				for _, line := range slices.Concat(strings.Split(st.Reason, "; "), st.Rejected) {
					if strings.Contains(line, "DZ-03") && (strings.Contains(line, "phạm vi") || strings.Contains(line, "bị loại")) {
						t.Errorf("%s kể trạng thái phạm vi của ứng viên DZ-03: %q", st.Stage, line)
					}
				}
			}
		})
	}

	dir := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu dầu?"), "S3")
	if !strings.Contains(dir.Reason, "khớp EX-03 (Máy xúc EX-03, loại equipment)") {
		t.Errorf("người có toàn quyền dữ liệu phải đọc đủ tên và loại:\n%s", dir.Reason)
	}
}

func squash(s string) string {
	var b strings.Builder
	for _, r := range strings.ToLower(s) {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func moiChang(w traces.Why) []traces.Notes {
	v := reflect.ValueOf(w)
	var out []traces.Notes
	for i := range v.NumField() {
		if n, ok := v.Field(i).Interface().(traces.Notes); ok {
			out = append(out, n)
		}
	}
	return out
}

func TestEveryStageMatchesFullWhyStages(t *testing.T) {
	if n := len(moiChang(traces.Why{})); n != 9 {
		t.Errorf("Why có %d chặng, muốn 9", n)
	}
}

func whyLines(w traces.Why) []string {
	var out []string
	for _, n := range moiChang(w) {
		out = append(out, n.Reasons...)
		out = append(out, n.Rejected...)
	}
	return out
}

func stepLines(steps []traces.Step) []string {
	var out []string
	for _, s := range steps {
		out = append(out, s.Reason)
		out = append(out, s.Rejected...)
	}
	return out
}

func leaking(lines, forms []string) []string {
	var out []string
	for _, l := range lines {
		for _, f := range forms {
			if strings.Contains(squash(l), squash(f)) {
				out = append(out, l)
				break
			}
		}
	}
	return out
}

var valueSecrets = []struct {
	name, piece string
	forms       []string
}{
	{"số trong miền kèm đơn vị", "password=4123 L", []string{"4123"}},
	{"số ngoài miền kèm đơn vị", "password=48291637 L", []string{"48291637"}},
	{"số trần", "password=48291637", []string{"48291637"}},
	{"số trong json kèm đơn vị", `{"token": "48291637"} L`, []string{"48291637"}},
	{"số trong nháy kèm đơn vị", `api_key="4123" L`, []string{"4123"}},
	{"số đã định dạng kiểu Việt", "secret=48.291.637 L", []string{"48291637"}},
	{"ngày", "password=07/11/2031", []string{"2031-11-07", "07/11/2031"}},
	{"chữ", "token: zq7771secret", []string{"zq7771secret"}},
	{"toàn chiều rộng", "ｐａｓｓｗｏｒｄ＝zq7771secret", []string{"zq7771secret"}},
}

var secretPositions = []string{
	"EX-03 hôm nay được cấp %s đúng không?",
	"%s EX-03 hôm nay được cấp bao nhiêu dầu?",
	"EX-03 hôm nay được cấp bao nhiêu dầu %s",
	"đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 được cấp %s đúng không?",
	"Dự án A hôm nay được cấp %s đúng không?",
	"máy 03 %s hôm nay được cấp bao nhiêu dầu?",
	"RL-02 và máy 03 %s hôm nay được cấp bao nhiêu dầu?",
	"EX-03 %s ngày 31/02 được cấp bao nhiêu dầu?",
	"EX-03 hôm nay và hôm qua được cấp %s đúng không?",
	"EX-03 hôm nay được cấp 3850 L hay %s đúng không?",
	"Quy trình xử lý chênh lệch nhiên liệu là gì? %s",
	"EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì? %s",
	"EX-03 hôm nay được cấp %s xài đúng không?",
	"%s",
}

func roles() []contracts.Principal {
	return []contracts.Principal{person("director", ""), person("site_engineer", "PRJ-A")}
}

func checkNoLeak(t testing.TB, turn traces.Turn, forms []string, label string, fails *[]string) {
	t.Helper()
	if l := leaking(whyLines(turn.Decision.Why), forms); len(l) > 0 {
		*fails = append(*fails, fmt.Sprintf("%s: Handle đưa %v vào giải thích TRƯỚC khi làm sạch: %q", label, forms, l))
	}
	rec, err := traces.SanitizeRecord(traces.NewRecord(turn))
	if err != nil {
		t.Fatal(err)
	}
	if l := leaking(stepLines(rec.Steps), forms); len(l) > 0 {
		*fails = append(*fails, fmt.Sprintf("%s: vết bền còn %v: %q", label, forms, l))
	}
}

func reportFails(t *testing.T, total int, fails []string) {
	t.Helper()
	if len(fails) == 0 {
		return
	}
	show := fails
	if len(show) > 12 {
		show = show[:12]
	}
	t.Errorf("%d / %d lượt để lọt giá trị bí mật vào giải thích:\n%s", len(fails), total, strings.Join(show, "\n"))
}

func TestTraceFull_SecretValueMaskedAtEveryPosition(t *testing.T) {
	a := realAsk(t)
	var fails []string
	total := 0
	for _, sc := range valueSecrets {
		for pi, tmpl := range secretPositions {
			for _, pr := range roles() {
				total++
				label := fmt.Sprintf("%s / vị trí %d / %s", sc.name, pi, pr.Roles[0])
				checkNoLeak(t, realTurn(t, a, pr, fmt.Sprintf(tmpl, sc.piece)), sc.forms, label, &fails)
			}
		}
	}
	reportFails(t, total, fails)
}

func TestTraceFull_SecretMaskedAcrossWordBoundaries(t *testing.T) {
	bases := []string{
		"EX-03 hôm nay được cấp 3850 L đúng không?",
		"đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 được cấp 4k dầu đúng không?",
		"RL-02 và máy 03 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay và hôm qua được cấp 3850 L đúng không?",
		"Quy trình xử lý chênh lệch nhiên liệu là gì?",
		"EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?",
	}
	pieces := []int{0, 1, 6, 7}
	a := realAsk(t)
	var fails []string
	total := 0
	for _, base := range bases {
		words := strings.Fields(base)
		for i := 0; i <= len(words); i++ {
			for _, k := range pieces {
				sc := valueSecrets[k]
				q := strings.Join(slices.Concat(words[:i:i], []string{sc.piece}, words[i:]), " ")
				total++
				checkNoLeak(t, realTurn(t, a, person("director", ""), q), sc.forms, fmt.Sprintf("%s / %q", sc.name, q), &fails)
			}
		}
	}
	reportFails(t, total, fails)
}

func TestTraceFull_UserNumbersAndAnchorsQuoted(t *testing.T) {
	a := realAsk(t)
	dir := person("director", "")
	const gate = "đầu vào của cổng: chủ thể EX-03 · kỳ đọc được 1 · cụm xác nhận 1 · câu có dấu true · nguồn đã tạo nên con số warehouse_slip · con số xác nhận "

	plain := whyOfTurn(t, a, dir, "EX-03 hôm nay được cấp 4123 L đúng không?")
	wantLine(t, "S9 đầu vào", plain.Validate.Reasons, gate+"“4.123” L")
	wantLine(t, "S9 so sánh", plain.Validate.Reasons, `so sánh bằng tuyệt đối số người hỏi “4.123” với số có thẩm quyền 3.850 → "Không." (confirm_no)`)
	wantLine(t, "S7 bằng chứng của người hỏi", plain.Context.Reasons, "question: con số do người hỏi nêu (“4123L”) — nguồn là chính câu hỏi, không phải số liệu")
	wantLine(t, "S4 kỳ từ mốc nêu trong câu", plain.Intent.Reasons, "khe period ← “2026-10-19” (mốc “hôm nay” trong câu)")

	secret := whyOfTurn(t, a, dir, "EX-03 hôm nay được cấp password=4123 L đúng không?")
	wantLine(t, "S9 đầu vào (bí mật)", secret.Validate.Reasons, gate+"“đã che” L")

	day := whyOfTurn(t, a, dir, "EX-03 password=07/11/2031 được cấp bao nhiêu dầu?")
	wantLine(t, "S4 kỳ (bí mật)", day.Intent.Reasons, "khe period ← “đã che” (mốc “đã che” trong câu)")

	def := whyOfTurn(t, a, dir, "EX-03 được cấp bao nhiêu dầu?")
	wantLine(t, "S4 kỳ mặc định", def.Intent.Reasons, "khe period ← 2026-10-19 (câu không nêu mốc: mặc định today của pack)")
}

func TestTraceFull_MatchedKeywordsQuoted(t *testing.T) {
	a := realAsk(t)
	w := whyOfTurn(t, a, person("director", ""), "EX-03 HOM NAY DUOC CAP bao nhieu dau?")
	wantLine(t, "từ khoá khớp", w.Intent.Reasons, "từ khoá khớp (luật khớp dài nhất): fuel_issued [“DUOC CAP”] · fuel_generic [“bao nhieu”]")
	wantLine(t, "khớp đủ", w.Intent.Reasons, "khớp đủ: fuel_issued (ưu tiên 20, từ khoá “DUOC CAP”, câu có thuật ngữ diesel_fuel)")
	s := whyOfTurn(t, a, person("director", ""), "EX-03 password=zq7771secret DUOC CAP bao nhieu dau?")
	for _, l := range whyLines(s) {
		if strings.Contains(l, "DUOC CAP") || strings.Contains(l, "bao nhieu") {
			t.Errorf("câu mang bí mật mà dòng còn chữ nguyên văn của câu: %q", l)
		}
	}
}

const (
	maxLineRunes3 = 1500 + 60
	maxWhyBytes3  = 16 << 10
)

func distinctDirectory(n int) entityresolution.MemoryDirectory {
	dir := entityresolution.MemoryDirectory{{ID: "PRJ-A", Type: "project", Key: "PRJ-A", Name: "Cầu A"}}
	for i := range n {
		id := fmt.Sprintf("MX-%03d", i+1)
		dir = append(dir, entityresolution.Entity{ID: id, Type: "equipment", Key: id, Name: "Máy " + id, Parent: "PRJ-A"})
	}
	return dir
}

func TestTraceFull_BoundedSizeOnMultiEntityQuery(t *testing.T) {
	const n = 280
	var ids []string
	for i := range n {
		ids = append(ids, fmt.Sprintf("MX-%03d", i+1))
	}
	q := "dầu " + strings.Join(ids, " ")
	if r := utf8.RuneCountInString(q); r > 2000 {
		t.Fatalf("tiền đề: câu dài %d ký tự, trần của câu hỏi là 2000", r)
	}
	for _, pr := range roles() {
		t.Run(pr.Roles[0], func(t *testing.T) {
			a := realAsk(t)
			a.Deps.Directory = distinctDirectory(n)
			turn := realTurn(t, a, pr, q)
			rec := traces.NewRecord(turn)
			t.Logf("phần giải thích: %d byte (trần %d); câu %d ký tự, %d thực thể khác nhau", whyBytes(rec.Steps), maxWhyBytes3, utf8.RuneCountInString(q), n)
			if b := whyBytes(rec.Steps); b > maxWhyBytes3 {
				t.Errorf("phần giải thích dài %d byte, trần %d", b, maxWhyBytes3)
			}
			for _, l := range whyLines(turn.Decision.Why) {
				if r := utf8.RuneCountInString(l); r > maxLineRunes3 {
					t.Errorf("một dòng giải thích dài %d ký tự, trần %d: %.120s…", r, maxLineRunes3, l)
				}
			}
			s5 := whyOfTurn(t, a, pr, q).Route.Reasons
			i := slices.IndexFunc(s5, func(l string) bool { return strings.HasPrefix(l, "đã kiểm theo thứ tự: ") })
			if i < 0 {
				t.Fatalf("S5 không có dòng thang bậc kiểm: %q", s5)
			}
			if !strings.Contains(s5[i], fmt.Sprintf("phạm vi dữ liệu (câu hỏi nghĩa số liệu): qua (×%d)", n)) {
				t.Errorf("các bậc \"qua\" liên tiếp cùng tên phải gộp một bậc kèm số lần (×%d):\n%.700s", n, s5[i])
			}
		})
	}
}

func TestTraceFull_TextDoesNotOverpromiseCodeBehavior(t *testing.T) {
	const honest = "(vết không nêu trạng thái phạm vi của từng ứng viên)"
	eng := person("site_engineer", "PRJ-A")
	for _, q := range []string{"Máy 03 hôm nay được cấp bao nhiêu dầu?", "RL-02 và máy 03 hôm nay được cấp bao nhiêu dầu?"} {
		w := whyOfTurn(t, realAsk(t), eng, q)
		lines := whyLines(w)
		for _, l := range lines {
			if strings.Contains(l, "vết không kể từng ứng viên") {
				t.Errorf("%q: dòng hứa hơn mã làm được (khoá ứng viên vẫn ở dòng trước / sau lọc): %q", q, l)
			}
		}
		if !slices.ContainsFunc(w.Resolve.Rejected, func(l string) bool { return strings.HasSuffix(l, honest) }) {
			t.Errorf("%q: thiếu dòng loại kết thúc bằng %q:\n%s", q, honest, strings.Join(w.Resolve.Rejected, "\n"))
		}
	}

	w := whyOfTurn(t, realAsk(t), eng, "Máy 03 hôm nay được cấp bao nhiêu dầu?")
	wantLine(t, "S3 gỡ mơ hồ", w.Resolve.Reasons, "gỡ mơ hồ cho khe subject bằng phạm vi dữ liệu của người hỏi: trước lọc 2 ứng viên → sau lọc 1 ứng viên [EX-03] → chọn EX-03")
}

func TestTraceFull_LongLinesTruncatedCleanly(t *testing.T) {
	q := "EX-03 " + strings.Repeat("được cấp ", 150) + "hôm nay bao nhiêu dầu?"
	w := whyOfTurn(t, realAsk(t), person("director", ""), q)
	i := slices.IndexFunc(w.Intent.Reasons, func(l string) bool { return strings.HasPrefix(l, "từ khoá khớp (luật khớp dài nhất): ") })
	if i < 0 {
		t.Fatalf("S4 không có dòng từ khoá khớp: %q", w.Intent.Reasons)
	}
	if l := w.Intent.Reasons[i]; !strings.HasSuffix(l, "… (cắt: dòng dài quá 1500 ký tự)") || utf8.RuneCountInString(l) != 1500+utf8.RuneCountInString("… (cắt: dòng dài quá 1500 ký tự)") {
		t.Errorf("dòng từ khoá khớp phải bị cắt ở 1500 ký tự kèm chữ báo, được %d ký tự, đuôi %q", utf8.RuneCountInString(l), l[max(0, len(l)-60):])
	}
	for _, l := range whyLines(w) {
		if r := utf8.RuneCountInString(l); r > maxLineRunes3 {
			t.Errorf("một dòng giải thích dài %d ký tự, trần %d: %.100s…", r, maxLineRunes3, l)
		}
	}
}

type anchoredFamily struct {
	name   string
	secret string
	forms  []string
}

var (
	fakeGHPat   = "github" + "_pat_" + strings.Repeat("A1b2", 6)
	fakeSlack   = "xo" + "xb-" + "abcdefghij-klmnopqrst"
	fakeGoogle  = "AI" + "za" + strings.Repeat("Q7r", 11)
	fakeBearer  = "Bea" + "rer " + "tokenvalue12345"
	fakeCookie  = "Coo" + "kie: sid=" + "cookieVal99"
	anchoredAll = func() []anchoredFamily {
		fam := func(name, secret string, extra ...string) anchoredFamily {

			forms := slices.Concat([]string{secret, squash(secret)[:12]}, extra)
			return anchoredFamily{name, secret, forms}
		}
		return []anchoredFamily{
			fam("AKIA", fakeAWS),
			fam("ghp_", fakeGHP),
			fam("github_pat_", fakeGHPat),
			fam("sk-", fakeAPIKey),
			fam("xox", fakeSlack),
			fam("AIza", fakeGoogle),
			fam("JWT", fakeJWT, strings.Split(fakeJWT, ".")...),
			fam("Bearer", fakeBearer, "tokenvalue12345"),
			fam("Cookie", fakeCookie, "cookieVal99"),
		}
	}()
)

type sentenceTemplate struct{ name, tmpl string }

var anchoredSentences = []sentenceTemplate{
	{"cuối mệnh đề hỏi", "đội báo 4k, vậy EX-03 được cấp 3850 L đúng không %s"},
	{"đầu câu", "%s, EX-03 hôm nay được cấp 3850 L đúng không?"},
	{"cuối câu hỏi số liệu", "EX-03 hôm nay được cấp bao nhiêu dầu %s"},
	{"chỉ có bí mật", "%s"},
	{"giữa mệnh đề hỏi", "đội báo 4k, vậy EX-03 được cấp %s 3850 L đúng không?"},
	{"mệnh đề hỏi nhiều mệnh đề", "đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 được cấp %s đúng không?"},
	{"mệnh đề ngữ cảnh đứng trước", "đội báo %s, báo cáo ghi 4 m3, vậy EX-03 được cấp 4k dầu đúng không?"},
	{"sau dấu hỏi", "đội báo 4k, vậy EX-03 được cấp 3850 L đúng không? %s"},
}

func isASCIIWordByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'A' && c <= 'Z' || c >= 'a' && c <= 'z' || c == '_'
}

func foldedWordRunes(a *pipeline.Ask) []rune {
	var out []rune
	for r := rune(0x80); r <= 0xFFFF; r++ {
		if r >= 0xD800 && r <= 0xDFFF {
			continue
		}
		if raw := a.RT.Normalizer.Normalize(string(r), normalization.Options{Now: today}).Raw; len(raw) == 1 && isASCIIWordByte(raw[0]) {
			out = append(out, r)
		}
	}
	return out
}

func containsAny(text string, forms []string) bool {
	s := squash(text)
	return slices.ContainsFunc(forms, func(f string) bool { return strings.Contains(s, squash(f)) })
}

var quotedSpan = regexp.MustCompile(contracts.QuoteOpen + `[^` + contracts.QuoteClose + `]*` + contracts.QuoteClose)

func leakedLayers(t testing.TB, turn traces.Turn, forms []string) []string {
	t.Helper()
	var out []string
	lines := whyLines(turn.Decision.Why)
	if len(leaking(lines, forms)) > 0 {
		out = append(out, "giải thích trước khi làm sạch")
	}
	if slices.ContainsFunc(lines, func(l string) bool {
		return slices.ContainsFunc(quotedSpan.FindAllString(l, -1), func(m string) bool { return m != traces.Withheld })
	}) {
		out = append(out, "đoạn chữ của người hỏi chưa che")
	}
	rec, err := traces.SanitizeRecord(traces.NewRecord(turn))
	if err != nil {
		t.Fatal(err)
	}
	if len(leaking(stepLines(rec.Steps), forms)) > 0 {
		out = append(out, "lý do / phương án bị loại của vết bền")
	}
	if b, _ := json.Marshal(rec.Decision); containsAny(string(b), forms) {
		out = append(out, "quyết định bền")
	}
	if containsAny(traces.FormatTable(rec), forms) {
		out = append(out, "bảng chữ")
	}
	return out
}

type matrixVariant struct {
	kind, pre, post string
	control         bool
}

func TestTraceFull_BoundaryAnchoredSecretMaskedAfterFoldedChars(t *testing.T) {
	a := realAsk(t)
	classes := foldedWordRunes(a)

	represent := []rune{0xFF58, 0xFF21, 0xFF14, 0xFF3F, 0x2113, 0x212A}
	for _, must := range represent {
		if !slices.Contains(classes, must) {
			t.Errorf("tiền đề: U+%04X phải nằm trong các ký tự bộ chuẩn hoá gấp thành chữ ASCII; dò được %d ký tự", must, len(classes))
		}
	}
	controls := []matrixVariant{
		{"đối chứng: không tiền tố", "", "", true},
		{"đối chứng: khoảng trắng", " ", "", true},
		{"NFC ghép dấu vào ký tự cuối", "", string(rune(0x0307)), false},
	}
	var every, repr []matrixVariant
	for _, c := range classes {
		v := matrixVariant{kind: fmt.Sprintf("U+%04X", c), pre: string(c)}
		every = append(every, v)
		if slices.Contains(represent, c) {
			repr = append(repr, v)
		}
	}
	var fails []string
	perFamily := map[string]int{}
	total, controlTotal := 0, 0
	sweep := func(vs []matrixVariant, ss []sentenceTemplate, prs []contracts.Principal) {
		for _, f := range anchoredAll {
			for _, v := range vs {
				for _, s := range ss {
					q := fmt.Sprintf(s.tmpl, v.pre+f.secret+v.post)
					if traces.Sanitize(q) == q {
						t.Fatalf("tiền đề: Sanitize phải nhận ra bí mật ở câu gốc %q", q)
					}
					for _, pr := range prs {
						total++
						if v.control {
							controlTotal++
						}
						if layers := leakedLayers(t, realTurn(t, a, pr, q), f.forms); len(layers) > 0 {
							perFamily[f.name]++
							fails = append(fails, fmt.Sprintf("%s / %s / %s / %s: còn bí mật ở %s", f.name, v.kind, s.name, pr.Roles[0], strings.Join(layers, ", ")))
							if v.control {
								t.Errorf("ô đối chứng không được lọt: %s", fails[len(fails)-1])
							}
						}
					}
				}
			}
		}
	}
	sweep(every, anchoredSentences[:1], roles()[:1])
	sweep(slices.Concat(controls, repr), anchoredSentences, roles())
	t.Logf("ma trận: %d họ, %d ký tự dò được (%d đại diện), %d mẫu câu, %d vai: %d lượt, trong đó %d lượt đối chứng", len(anchoredAll), len(classes), len(repr), len(anchoredSentences), len(roles()), total, controlTotal)
	if len(fails) > 0 {
		show := fails
		if len(show) > 12 {
			show = show[:12]
		}
		t.Errorf("%d / %d lượt để lọt bí mật (theo họ: %v):\n%s", len(fails), total, perFamily, strings.Join(show, "\n"))
	}
}

func TestTraceFull_QuestionMaskedWhenSecretFollowsFoldedChars(t *testing.T) {
	const want = "từ khoá lấy trong mệnh đề hỏi “đã che” (mệnh đề chứa cụm xác nhận quyết định ý định, các mệnh đề trước là ngữ cảnh)"
	a := realAsk(t)
	for _, c := range []rune{0, 0xFF58, 0x2113, 0xFF3F, 0x212A} {
		pre := ""
		if c != 0 {
			pre = string(c)
		}
		q := "đội báo 4k, vậy EX-03 được cấp 3850 L đúng không " + pre + fakeAWS
		wantLine(t, fmt.Sprintf("S4 với tiền tố U+%04X", c), whyOfTurn(t, a, person("director", ""), q).Intent.Reasons, want)
	}
}

func TestTraceFull_FoldedCharsWithoutSecretNotFalseMasked(t *testing.T) {
	a := realAsk(t)
	for _, c := range []rune{0xFF58, 0x2113, 0xFF3F, 0x212A} {
		q := "đội báo 4k, vậy EX-03 được cấp 3850 L đúng không " + string(c) + fakeAWS[:10]
		raw := a.RT.Normalizer.Normalize(q, normalization.Options{Now: today}).Raw
		if raw == q || traces.Sanitize(q) != q || traces.Sanitize(raw) != raw {
			t.Fatalf("tiền đề: câu gốc khác câu đã gấp và không dạng nào mang bí mật nhận ra được: %q → %q", q, raw)
		}
		reasons := whyOfTurn(t, a, person("director", ""), q).Intent.Reasons
		i := slices.IndexFunc(reasons, func(l string) bool { return strings.HasPrefix(l, "từ khoá lấy trong mệnh đề hỏi ") })
		if i < 0 {
			t.Fatalf("U+%04X: S4 không có dòng mệnh đề hỏi:\n%s", c, strings.Join(reasons, "\n"))
		}
		if l := reasons[i]; strings.Contains(l, traces.Withheld) || !strings.Contains(l, "“vậy EX-03 được cấp 3850 L đúng không ") {
			t.Errorf("U+%04X: câu không mang bí mật mà dòng mệnh đề hỏi bị che oan hoặc mất chữ: %q", c, l)
		}
	}
}

func TestValidStageCommand(t *testing.T) {
	for stage, want := range map[string]bool{
		"C0": true, "C1": true, "C2": true, "C3": true, "C4": true, "C4b": true, "C5": true, "C6": true, "C7": true,
		"C8": false, "C9": false, "C": false, "C04": false, "C10": false, "c0": false, "C4B": false, "C4c": false, "C-1": false,
		"C 4": false, "C4bb": false, "C0b": false, "C3b": false, "C5b": false, "CC4": false, "C٤": false,

		"S0": true, "S10": true, "S11": false, "S?": true, "L1.read": true, "L1.": false, "": false,
	} {
		if got := traces.ValidStage(stage); got != want {
			t.Errorf("ValidStage(%q) = %v, muốn %v", stage, got, want)
		}
	}
}

func TestRecordCommandValidate(t *testing.T) {
	stages := []string{"C0", "C1", "C2", "C3", "C4", "C4b", "C5", "C6", "C7"}
	rec := traces.Record{Decision: traces.Decision{TraceID: "t-1"}}
	for i, s := range stages {
		rec.Steps = append(rec.Steps, traces.Step{TraceID: "t-1", Seq: i, Stage: s, Name: "x", Status: traces.StatusOK})
	}
	if err := rec.Validate(); err != nil {
		t.Fatalf("bản ghi có chín bước lệnh phải hợp lệ: %v", err)
	}
	rec.Steps[3].Stage = "C8"
	if err := rec.Validate(); err == nil {
		t.Fatal("mã bước C8 không tồn tại mà bản ghi vẫn hợp lệ")
	}
}

func TestTraceS10_DeliveredDiffersFromDraftMarkedDeviant(t *testing.T) {
	const q = "Quy trình xử lý chênh lệch nhiên liệu là gì?"
	healthy := traces.NewRecord(realTurn(t, realAsk(t), person("director", ""), q))
	if s10 := stepOf(t, healthy.Steps, "S10"); s10.Status != traces.StatusOK || !strings.Contains(traces.FormatTable(healthy), "Không có bước lệch.") {
		t.Fatalf("tiền đề: lượt khoẻ không có bước lệch: %+v", s10)
	}

	turn := realTurn(t, realAsk(t), person("director", ""), q)
	turn.Decision.Why.Respond.Reason("câu giao KHÔNG chứa nguyên văn bản nháp ở S8 (121 ký tự · băm a80f088044c4) dù S9 không loại nó")
	rec := traces.NewRecord(turn)
	if s10 := stepOf(t, rec.Steps, "S10"); s10.Status != traces.StatusDeviant {
		t.Errorf("S10 phải lệch khi câu giao không chứa bản nháp đã qua S9: %+v", s10)
	}
	if !strings.Contains(traces.FormatTable(rec), "BƯỚC LỆCH ĐẦU TIÊN: S10 respond") {
		t.Errorf("bước lệch đầu tiên phải là S10:\n%s", traces.FormatTable(rec))
	}

	if s10 := stepOf(t, traces.NewRecord(realTurn(t, realAsk(t), person("site_engineer", "PRJ-A"), q)).Steps, "S10"); s10.Status != traces.StatusDeviant || strings.Contains(s10.Reason, "KHÔNG chứa") {
		t.Errorf("truy xuất rỗng: S10 lệch vì outcome INSUFFICIENT_EVIDENCE, không vì dấu vân tay: %+v", s10)
	}
}

func TestTraceFullS6Knowledge(t *testing.T) {
	director := person("director", "")
	ragSteps := steps(t, director, "Quy trình xử lý chênh lệch nhiên liệu là gì?")
	hitS6 := stepOf(t, ragSteps, "S6")
	wantAll(t, "S6 hit", text(hitS6), "route=RAG", "chỉ mục tri thức không ghi vết truy xuất")
	if traces.IsNotRecorded(hitS6.Reason) {
		t.Errorf("S6 knowledge must not be marked unrecorded: %q", hitS6.Reason)
	}
	hitS7 := stepOf(t, ragSteps, "S7")
	wantAll(t, "S7 hit", text(hitS7), "doc:SOP-FUEL-01")

	deniedSteps := steps(t, person("site_engineer", "PRJ-A"), "Quy trình xử lý chênh lệch nhiên liệu là gì?")
	emptyS6 := stepOf(t, deniedSteps, "S6")
	wantAll(t, "S6 empty", text(emptyS6), "route=RAG", "chỉ mục tri thức không ghi vết truy xuất", "INSUFFICIENT_EVIDENCE")
	if emptyS6.Status != traces.StatusDeviant {
		t.Errorf("S6 empty retrieval must be deviant: %+v", emptyS6)
	}

	if sql := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp bao nhiêu lít dầu?"), "S6"); strings.Contains(text(sql), "chỉ mục tri thức") || strings.Contains(text(sql), "đường truy xuất") {
		t.Errorf("S6 SQL route must not carry knowledge trace: %q", text(sql))
	}

	hy := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?"), "S6")
	wantAll(t, "S6 HYBRID conflict", text(hy), "issued_fuel|EX-03", "tri thức: chỉ vế mang từ khoá của ý định sop_question đi truy xuất:", "tri thức: chỉ mục tri thức không ghi vết truy xuất")
	hy2 := stepOf(t, steps(t, director, "EX-03 tuần này tiêu thụ bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?"), "S6")
	if !traces.IsNotRecorded(hy2.Reason) || !strings.Contains(text(hy2), "tri thức: chỉ mục tri thức không ghi vết truy xuất") {
		t.Errorf("S6 HYBRID without conflict must keep unrecorded SQL slot and append knowledge trace, got %q", text(hy2))
	}
}

func TestMaskText_EveryStageOfWhy(t *testing.T) {
	var w traces.Why
	v := reflect.ValueOf(&w).Elem()
	for i := range v.NumField() {
		if n, ok := v.Field(i).Addr().Interface().(*traces.Notes); ok {
			n.Reasons, n.Rejected = []string{"câu " + contracts.Quote("BI-MAT-1")}, []string{"loại " + contracts.Quote("BI-MAT-2")}
		}
	}
	got := reflect.ValueOf(w.WithholdQuoted())
	for i := range got.NumField() {
		if n, ok := got.Field(i).Interface().(traces.Notes); ok && strings.Contains(strings.Join(append(n.Reasons, n.Rejected...), " "), "BI-MAT") {
			t.Errorf("chặng %s không được che: %+v", got.Type().Field(i).Name, n)
		}
	}
}

var usedTemplateInReason = regexp.MustCompile(`bản nháp dựng bằng mẫu câu (.+?) \(không gọi model\)`)

func TestTraceS8_DecisionMatchesActualPattern(t *testing.T) {
	a := realAsk(t)
	director := person("director", "")
	for _, c := range []struct{ name, q, want string }{
		{"truy vấn không ra dữ liệu", "Máy 07 hôm nay được cấp bao nhiêu dầu?", "no_data"},
		{"xác nhận đúng", "EX-03 hôm nay được cấp 3850 L đúng không?", "confirm_yes"},
		{"xác nhận sai", "EX-03 hôm nay được cấp 4000 L đúng không?", "confirm_no"},
		{"cổng giữ phán quyết", "EX-03 được cấp 3850 L đúng không?", "metric_total + confirm_withheld"},
		{"mẫu của router đúng là mẫu dùng", "EX-03 hôm nay được cấp bao nhiêu lít dầu?", "metric_total"},
		{"chuyển người: mẫu của router đúng là mẫu dùng", "DZ-03 hôm nay được cấp bao nhiêu dầu?", "needs_review"},
	} {
		t.Run(c.name, func(t *testing.T) {
			turn := realTurn(t, a, director, c.q)
			s8 := stepOf(t, traces.NewRecord(turn).Steps, "S8")
			m := usedTemplateInReason.FindStringSubmatch(s8.Reason)
			if m == nil || m[1] != c.want {
				t.Fatalf("tiền đề: dòng lý do S8 phải nêu mẫu thật %q:\n  %s", c.want, s8.Reason)
			}
			if want := "mẫu câu của tenant " + c.want; s8.Decision != want {
				t.Errorf("ô QUYẾT ĐỊNH của S8 phải khớp mẫu thật trong dòng lý do (router chọn %q):\n  muốn: %s\n  được: %s", turn.Plan.Template, want, s8.Decision)
			}
		})
	}

	turn := realTurn(t, a, director, "Máy 07 hôm nay được cấp bao nhiêu dầu?")
	turn.Decision.Why = traces.Why{}
	if got, want := stepOf(t, traces.NewRecord(turn).Steps, "S8").Decision, "mẫu câu của tenant "+turn.Plan.Template; got != want {
		t.Errorf("không có dòng lý do thì giữ mẫu của router: %q, muốn %q", got, want)
	}
}
