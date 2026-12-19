package traces_test

import (
	"context"
	"encoding/json"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/observability/traces"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func text(s traces.Step) string {
	return strings.Join(slices.Concat(s.Input, s.Output, []string{s.Reason}, s.Rejected), "\n")
}

func steps(t *testing.T, pr contracts.Principal, q string) []traces.Step {
	t.Helper()
	return traces.NewRecord(realTurn(t, realAsk(t), pr, q)).Steps
}

func wantAll(t *testing.T, label, got string, frags ...string) {
	t.Helper()
	for _, f := range frags {
		if !strings.Contains(got, f) {
			t.Errorf("%s: thiếu %q trong:\n%s", label, f, got)
		}
	}
}

func TestTraceFull_NoEmptyFieldsAcrossAllSteps(t *testing.T) {
	director := person("director", "")
	for _, c := range []struct {
		name string
		pr   contracts.Principal
		q    string
	}{
		{"số liệu có xung đột nguồn", director, "EX-03 hôm nay được cấp bao nhiêu lít dầu?"},
		{"hỏi lại vì bí danh mơ hồ", director, "Máy 03 hôm nay được cấp bao nhiêu dầu?"},
		{"từ chối vì ngoài phạm vi", person("site_engineer", "PRJ-B"), "EX-03 hôm nay được cấp bao nhiêu dầu?"},
		{"ngoài phạm vi: không ý định", director, "Tối nay kèo nào thơm?"},
		{"tri thức", director, "Quy trình xử lý chênh lệch nhiên liệu là gì?"},
		{"hỗn hợp số liệu và tri thức", director, "EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?"},
		{"xác nhận đúng", director, "EX-03 hôm nay được cấp 3850 L đúng không?"},
		{"xác nhận bị giữ phán quyết", director, "EX-03 được cấp 3850 L đúng không?"},
		{"không có dữ liệu", director, "Máy 07 hôm nay được cấp bao nhiêu dầu?"},
		{"RAG thoát sớm: đòi lượng nghiệp vụ", director, "Theo quy trình thì một máy xúc tiêu thụ bao nhiêu lít dầu mỗi giờ?"},
		{"RAG thoát sớm: truy xuất rỗng", person("site_engineer", "PRJ-A"), "Quy trình xử lý chênh lệch nhiên liệu là gì?"},
		{"HYBRID: số liệu không có dữ liệu", director, "EX-07 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?"},
	} {
		t.Run(c.name, func(t *testing.T) {
			for _, s := range steps(t, c.pr, c.q) {
				switch s.Stage {
				case "S2", "S3", "S4", "S5", "S7", "S8", "S9":
				default:
					continue
				}
				if s.Status == traces.StatusSkipped && s.Stage != "S8" {
					continue
				}
				if traces.IsNotRecorded(s.Reason) || slices.ContainsFunc(s.Rejected, traces.IsNotRecorded) {
					t.Errorf("%s %s còn chỗ trống: lý do %q, loại %q", s.Stage, s.Name, s.Reason, s.Rejected)
				}
			}
		})
	}
}

func TestTraceFull_S2RuleSpansAndAmbiguousTerms(t *testing.T) {
	director := person("director", "")
	s2 := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp 4k dầu đúng không?"), "S2")
	wantAll(t, "S2 luật sinh đoạn", s2.Reason, "quantity “4k”", "unit_from_term", "date “hôm nay”", "date:relative")

	amb := stepOf(t, steps(t, director, "EX-03 hôm nay DA: 4.000 đúng không?"), "S2")
	wantAll(t, "S2 chỗ mơ hồ", strings.Join(amb.Rejected, "\n"), `“DA”`, "diesel_fuel", "project")

	bad := stepOf(t, steps(t, director, "EX-03 ngày 31/02 được cấp bao nhiêu dầu?"), "S2")
	wantAll(t, "S2 ngày hỏng", strings.Join(bad.Rejected, "\n"), "31/02", "không đọc được")
}

func TestTraceFull_S3CandidatesBeforeAfterScopeFilter(t *testing.T) {

	eng := stepOf(t, steps(t, person("site_engineer", "PRJ-A"), "Máy 03 hôm nay được cấp bao nhiêu dầu?"), "S3")
	wantAll(t, "S3 gỡ bằng phạm vi", eng.Reason, "may 3", "khớp 2 thực thể", "EX-03", "phạm vi dữ liệu của người hỏi", "chọn EX-03")
	if strings.Contains(eng.Reason+strings.Join(eng.Rejected, "\n"), "DZ-03") {
		t.Errorf("S3 của kỹ sư PRJ-A lộ khoá ngoài phạm vi DZ-03: %s", eng.Reason)
	}
	wantAll(t, "S3 ứng viên bị loại", strings.Join(eng.Rejected, "\n"), "1 ứng viên bị loại khi gỡ mơ hồ: ngoài phạm vi dữ liệu của người hỏi")

	dir := stepOf(t, steps(t, person("director", ""), "Máy 03 hôm nay được cấp bao nhiêu dầu?"), "S3")
	wantAll(t, "S3 giữ nguyên mơ hồ", dir.Reason, "may 3", "DZ-03", "EX-03", "giữ nguyên mơ hồ")

	clear := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu dầu?"), "S3")
	wantAll(t, "S3 thực thể rõ", clear.Reason, `“EX-03”`, "ex 3", "Máy xúc EX-03")
}

func TestTraceFull_S4ConsideredIntents(t *testing.T) {
	director := person("director", "")

	ok := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp bao nhiêu dầu?"), "S4")
	wantAll(t, "S4 khớp đủ", ok.Reason, "fuel_issued", "được cấp", "khớp đủ", "ưu tiên 20", "chọn fuel_issued: ưu tiên cao nhất (20)")
	wantAll(t, "S4 ý định yếu bị loại", strings.Join(ok.Rejected, "\n"), "fuel_generic", "ưu tiên 10")

	part := stepOf(t, steps(t, director, "Hôm nay nhận bao nhiêu?"), "S4")
	wantAll(t, "S4 khớp một phần", strings.Join(part.Rejected, "\n"), "fuel_issued: khớp một phần — từ khoá “nhận” khớp nhưng câu thiếu thuật ngữ diesel_fuel")

	gen := stepOf(t, steps(t, director, "Dầu xuất hôm nay của EX-03 là 3850 L đúng không?"), "S4")
	wantAll(t, "S4 ý định chung", gen.Reason, "ý định chung", "fuel_generic")

	mix := stepOf(t, steps(t, director, "RL-02 và máy 03 hôm nay được cấp bao nhiêu dầu?"), "S4")

	wantAll(t, "S4 nguồn ứng viên", mix.Reason, "ứng viên hỏi lại DZ-03 ← S3:", "ứng viên hỏi lại EX-03 ← S3:", `cụm mơ hồ “may 3”`, "thực thể rõ RL-02 chỉ góp vào việc đếm chủ thể", "(D-OP-11 = b)")
	if strings.Contains(mix.Reason, "ứng viên hỏi lại DZ-03 ← do S4") || strings.Contains(mix.Reason, "ứng viên hỏi lại RL-02") {
		t.Errorf("nguồn ứng viên bị đảo hay RL-02 lọt vào danh sách: %s", mix.Reason)
	}

	two := stepOf(t, steps(t, director, "RL-02 và EX-03 hôm nay được cấp bao nhiêu dầu?"), "S4")
	wantAll(t, "S4 hai thực thể rõ", two.Reason, "ứng viên hỏi lại RL-02 ← do S4 gộp thêm:", "ứng viên hỏi lại EX-03 ← do S4 gộp thêm:")

	only := stepOf(t, steps(t, director, "Máy 03 hôm nay được cấp bao nhiêu dầu?"), "S4")
	if strings.Contains(only.Reason, "S4 gộp") {
		t.Errorf("không có thực thể nào do S4 gộp thêm: %s", only.Reason)
	}
	wantAll(t, "S4 mọi ứng viên từ S3", only.Reason, "DZ-03", "EX-03", "S3")
}

func TestTraceFull_S5AllConsideredTiers(t *testing.T) {
	ok := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu dầu?"), "S5")
	wantAll(t, "S5 đã kiểm", ok.Reason, "đã kiểm theo thứ tự", "capability của ý định: qua", "phạm vi dữ liệu: qua", "thiếu khe bắt buộc: qua", "route khai của ý định — fuel_issued → SQL_QUERY → chọn SQL_QUERY")
	wantAll(t, "S5 route đã loại", strings.Join(ok.Rejected, "\n"), "REJECT (capability của ý định): không áp dụng — metrics.read: có", "REJECT (phạm vi dữ liệu): không áp dụng — EX-03", "CLARIFICATION", "HYBRID_RETRIEVAL")

	deny := stepOf(t, steps(t, person("site_engineer", "PRJ-B"), "EX-03 hôm nay được cấp bao nhiêu dầu?"), "S5")
	wantAll(t, "S5 bị chặn", deny.Reason, "ngoài phạm vi dữ liệu của người hỏi")
	wantAll(t, "S5 route của ý định bị loại", strings.Join(deny.Rejected, "\n"), "SQL_QUERY", "fuel_issued", "ngoài phạm vi")

	over := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp 3850 L đúng không, 4000 L thì sao?"), "S5")
	wantAll(t, "S5 ghi đè", over.Reason, "ghi đè", "nhiều con số khác nhau")
	wantAll(t, "S5 route ban đầu", strings.Join(over.Rejected, "\n"), "SQL_QUERY (route của router): bị ghi đè")
	s3 := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp 3850 L đúng không, 4000 L thì sao?"), "S3")
	wantAll(t, "S3 không kể ứng viên", s3.Reason, "không kể ứng viên thực thể trong câu hỏi lại")
}

func TestTraceFull_S7KeptAndDroppedEvidence(t *testing.T) {
	s7 := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu lít dầu?"), "S7")
	wantAll(t, "S7 dùng", s7.Reason, "nguồn warehouse_slip (thẩm quyền 1): 1 bằng chứng — tạo nên con số chính",
		"nguồn erp (thẩm quyền 2): 1 bằng chứng — không tạo nên con số chính", "phép tính của con số chính (sum(fact:", "quyền: phạm vi dữ liệu đã kiểm ở S5")
	wantAll(t, "S7 loại", strings.Join(s7.Rejected, "\n"), "nguồn erp = 3900 L không được chọn làm con số chính", "thẩm quyền thấp hơn nguồn được chọn")

	rag := stepOf(t, steps(t, person("director", ""), "Quy trình xử lý chênh lệch nhiên liệu là gì?"), "S7")
	wantAll(t, "S7 tri thức", rag.Reason, "SOP-FUEL-01", "đã truy xuất 1 đoạn", "quyền: ACL tài liệu", "dẫn nguồn: 1 đoạn được claim của bản nháp dẫn")

	cf := stepOf(t, steps(t, person("director", ""), "EX-03 hôm nay được cấp 3850 L đúng không?"), "S7")
	wantAll(t, "S7 câu xác nhận", cf.Reason, "question", "người hỏi", "chỉ số khác")
}

func TestTraceFull_S9VerdictGate(t *testing.T) {
	director := person("director", "")
	yes := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp 3850 L đúng không?"), "S9")
	wantAll(t, "S9 Đúng", yes.Reason, "cổng phán quyết", "được phán quyết", "→ \"Đúng.\" (confirm_yes)")
	wantAll(t, "S9 Đúng: phán quyết bị loại", strings.Join(yes.Rejected, "\n"), "(confirm_no): bị loại", "confirm_withheld")
	no := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp 4000 L đúng không?"), "S9")
	wantAll(t, "S9 Không", no.Reason, "cổng phán quyết", "được phán quyết", "→ \"Không.\" (confirm_no)")
	wantAll(t, "S9 Không: phán quyết bị loại", strings.Join(no.Rejected, "\n"), "(confirm_yes): bị loại", "confirm_withheld")

	held := stepOf(t, steps(t, director, "EX-03 được cấp 3850 L đúng không?"), "S9")
	wantAll(t, "S9 giữ phán quyết", held.Reason, "cổng phán quyết", "không phán quyết", "period", "mốc thời gian")
	wantAll(t, "S9 phán quyết bị loại", strings.Join(held.Rejected, "\n"), "Đúng.", "Không.")
	resid := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp ~4000 L đúng không?"), "S9")
	wantAll(t, "S9 phần dư", resid.Reason, "không phán quyết", "residual")

	noNum := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp bao nhiêu lít dầu, đúng không?"), "S9")
	wantAll(t, "S9 không có con số", noNum.Reason, "không áp dụng — câu có cụm xác nhận nhưng không có đúng một con số")
	calc := stepOf(t, steps(t, director, "EX-03 hôm nay chênh lệch dầu bao nhiêu, đúng không?"), "S9")
	wantAll(t, "S9 chỉ số dẫn xuất", calc.Reason, "không áp dụng — issue_vs_measured là chỉ số dẫn xuất")

	plain := stepOf(t, steps(t, director, "EX-03 hôm nay được cấp bao nhiêu lít dầu?"), "S9")
	wantAll(t, "S9 không áp dụng", plain.Reason, "cổng phán quyết", "không áp dụng")
}

func TestTraceS6_TextOfNonRetrievalTurn(t *testing.T) {
	a := realAsk(t)
	for _, c := range []struct {
		name  string
		pr    contracts.Principal
		q     string
		route contracts.RouteKind
	}{
		{"từ chối vì ngoài phạm vi", person("site_engineer", "PRJ-B"), "EX-03 hôm nay được cấp bao nhiêu dầu?", contracts.RouteReject},
		{"hỏi lại vì bí danh mơ hồ", person("director", ""), "Máy 03 hôm nay được cấp bao nhiêu dầu?", contracts.RouteClarification},
	} {
		t.Run(c.name, func(t *testing.T) {
			turn := realTurn(t, a, c.pr, c.q)
			if turn.Plan.Route != c.route {
				t.Fatalf("tiền đề: route %s, muốn %s", turn.Plan.Route, c.route)
			}
			s6 := stepOf(t, traces.NewRecord(turn).Steps, "S6")
			want := "không có span execute / retrieve: route " + turn.Decision.Route + " không truy vấn nguồn"
			if s6.Status != traces.StatusSkipped || s6.Reason != want || strings.Contains(s6.Reason, "cần truy xuất") {
				t.Errorf("S6 của route không truy vấn nguồn:\n  muốn: %s\n  được: %s (%s)", want, s6.Reason, s6.Status)
			}
		})
	}
}

func TestTraceWhyRoundJSONKeepsS8AndS10(t *testing.T) {
	turn := realTurn(t, realAsk(t), person("director", ""), "Quy trình xử lý chênh lệch nhiên liệu là gì?")
	w := turn.Decision.Why
	if len(w.Generate.Reasons) == 0 || len(w.Respond.Reasons) == 0 {
		t.Fatalf("tiền đề: lượt thật phải mang giải thích ở S8 và S10: %+v", w)
	}
	b, err := json.Marshal(turn.Decision)
	if err != nil {
		t.Fatal(err)
	}
	var back traces.Decision
	if err := json.Unmarshal(b, &back); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(back.Why.Generate, w.Generate) {
		t.Errorf("Why.Generate (S8) mất hay đổi qua vòng JSON:\n  trước: %+v\n  sau:   %+v", w.Generate, back.Why.Generate)
	}
	if !reflect.DeepEqual(back.Why.Respond, w.Respond) {
		t.Errorf("Why.Respond (S10) mất hay đổi qua vòng JSON:\n  trước: %+v\n  sau:   %+v", w.Respond, back.Why.Respond)
	}
	if !reflect.DeepEqual(back.Why, w) {
		t.Errorf("Why đổi qua vòng JSON:\n  trước: %+v\n  sau:   %+v", w, back.Why)
	}
	var raw struct {
		Why map[string]json.RawMessage `json:"why"`
	}
	if err := json.Unmarshal(b, &raw); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"generate", "respond"} {
		if _, ok := raw.Why[key]; !ok {
			t.Errorf("JSON của Decision.Why thiếu khoá %q: %s", key, string(b))
		}
	}
}

type modelDoiTuongKhac struct{}

func (modelDoiTuongKhac) Generate(_ context.Context, req models.Request) (contracts.Draft, error) {
	t := "Với điện năng: " + req.Evidence[0].Text
	return contracts.Draft{Text: t, Model: "gia", Claims: []contracts.Claim{{Text: t, EvidenceIDs: []string{req.Evidence[0].ID}}}}, nil
}

func TestSubjectMismatch_AtS9NotS6(t *testing.T) {
	a := realAsk(t)
	q, director := "Quy trình xử lý chênh lệch nhiên liệu là gì?", person("director", "")
	a.RT.ExclusiveSubjects = [][][]string{{{"nhiên liệu"}, {"điện năng"}}}
	if good := traces.NewRecord(realTurn(t, a, director, q)); good.Decision.Outcome != "RESOLVED" {
		t.Fatalf("tiền đề: model tất định trả đúng đối tượng phải RESOLVED, được %q", good.Decision.Outcome)
	}
	a.Deps.Model = modelDoiTuongKhac{}
	bad := traces.NewRecord(realTurn(t, a, director, q))
	if bad.Decision.Outcome != "INSUFFICIENT_EVIDENCE" || !strings.HasPrefix(bad.Decision.Verdict, "false|fallback") {
		t.Fatalf("tiền đề: lượt sai đối tượng phải bị S9 chặn thành INSUFFICIENT_EVIDENCE, được %q %q", bad.Decision.Outcome, bad.Decision.Verdict)
	}
	if got := firstDeviant(bad.Steps); got != "S9" {
		t.Errorf("bước lệch đầu tiên là %s, muốn S9 (S6 truy vấn y hệt lượt tốt)", got)
	}
	if s6 := stepOf(t, bad.Steps, "S6"); s6.Status != traces.StatusOK {
		t.Errorf("chặng truy vấn của lượt bị S9 chặn vẫn bình thường: %+v", s6)
	}
	if s9 := stepOf(t, bad.Steps, "S9"); !strings.Contains(s9.Reason, "SUBJECT_MISMATCH") {
		t.Errorf("S9 phải nêu vi phạm đối tượng: %q", s9.Reason)
	}
}

func TestSubjectHybrid_ChecksKnowledgeSideOnly(t *testing.T) {
	a := realAsk(t)
	a.RT.ExclusiveSubjects = [][][]string{{{"dầu"}, {"nhiên liệu"}}}
	out := realTurn(t, a, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?")
	r := out.Response
	if out.Plan.Route != contracts.RouteHybrid || r.Outcome != contracts.OutcomeResolved {
		t.Fatalf("tiền đề: câu HYBRID RESOLVED, được %s %s", out.Plan.Route, r.Outcome)
	}
	if !strings.Contains(r.Answer, "biên bản đối soát") || strings.Contains(r.Answer, strings.TrimSpace(a.RT.Templates["hybrid_no_knowledge"])) {
		t.Errorf("phần quy trình bị chặn vì đối tượng ở vế số liệu: %q %+v", r.Answer, r.Verdict.Violations)
	}
}

func rejectedLine(prefix string, runes int, hash string) string {
	return fmt.Sprintf("%sbản nháp bị loại: %d ký tự · băm %s (bản nháp ở S8; lý do loại: các vi phạm nêu ở lý do)", prefix, runes, hash)
}

func TestTraceS9DraftDroppedKnowledge(t *testing.T) {
	a := realAsk(t)
	a.Deps.Model = unboundModel{}
	turn := realTurn(t, a, person("director", ""), "Quy trình xử lý chênh lệch nhiên liệu là gì?")
	if turn.Decision.Outcome != "SYSTEM_FAILURE" {
		t.Fatalf("tiền đề: S9 phải loại bản nháp, outcome %s", turn.Decision.Outcome)
	}
	steps := traces.NewRecord(turn).Steps
	s9 := stepOf(t, steps, "S9")
	want := []string{rejectedLine("", utf8.RuneCountInString(sopBody), sha12(sopBody))}
	if !slices.Equal(s9.Rejected, want) {
		t.Errorf("S9 phải ghi bản nháp bị loại thay cho ô trống:\n  muốn: %q\n  được: %q", want, s9.Rejected)
	}
	if !regexp.MustCompile(`^\S+/\S+ \[S[1-4]\]: `).MatchString(s9.Reason) {
		t.Errorf("S9 phải còn lý do loại: %q", s9.Reason)
	}

	if s8 := stepOf(t, steps, "S8"); strings.Contains(s8.Reason, "kết cục nhánh") || strings.Contains(s8.Reason, "thoát sớm") || s8.Decision != "model diễn đạt" {
		t.Errorf("S8 của lượt bị S9 loại: %+v", s8)
	}

	if !strings.Contains(stepOf(t, steps, "S8").Reason, "băm "+sha12(sopBody)) {
		t.Errorf("băm bản nháp bị loại phải là băm bản nháp ở S8: %s", stepOf(t, steps, "S8").Reason)
	}
}

func TestTraceS9DraftDroppedRouteMetrics(t *testing.T) {
	a := realAsk(t)
	a.RT.Templates["metric_total"] += " Định mức thêm 12345 lít."
	turn := realTurn(t, a, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu lít dầu?")
	if turn.Decision.Outcome != "SYSTEM_FAILURE" || turn.Plan.Route != contracts.RouteSQLQuery {
		t.Fatalf("tiền đề: S9 phải loại bản nháp mẫu, route %s outcome %s", turn.Plan.Route, turn.Decision.Outcome)
	}
	steps := traces.NewRecord(turn).Steps
	m := regexp.MustCompile(`: (\d+) ký tự · băm ([0-9a-f]{12}) · chữ không in`).FindStringSubmatch(stepOf(t, steps, "S8").Reason)
	if m == nil {
		t.Fatalf("tiền đề: S8 phải ghi bản nháp: %s", stepOf(t, steps, "S8").Reason)
	}
	runes, _ := strconv.Atoi(m[1])
	if s9 := stepOf(t, steps, "S9"); !slices.Equal(s9.Rejected, []string{rejectedLine("", runes, m[2])}) || s9.Status != traces.StatusDeviant {
		t.Errorf("S9 phải ghi bản nháp bị loại trùng S8 (%s ký tự, băm %s): %+v", m[1], m[2], s9)
	}
	if s10 := stepOf(t, steps, "S10"); !strings.Contains(s10.Reason, "đã bị S9 loại nên không vào câu giao") {
		t.Errorf("S10: %s", s10.Reason)
	}
}

func TestTraceS9DraftDroppedHybrid(t *testing.T) {
	a := realAsk(t)
	a.Deps.Model = unboundModel{}
	turn := realTurn(t, a, person("director", ""), "EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?")
	if turn.Plan.Route != contracts.RouteHybrid {
		t.Fatalf("tiền đề: route %s", turn.Plan.Route)
	}
	steps := traces.NewRecord(turn).Steps
	want := []string{rejectedLine("tri thức: ", utf8.RuneCountInString(sopBody), sha12(sopBody))}
	if s9 := stepOf(t, steps, "S9"); !slices.Equal(s9.Rejected, want) {
		t.Errorf("S9 HYBRID:\n  muốn: %q\n  được: %q", want, s9.Rejected)
	}
}

func TestTraceS9_NoDroppedDraftOmitsLine(t *testing.T) {
	for _, q := range []string{"Quy trình xử lý chênh lệch nhiên liệu là gì?", "EX-03 hôm nay được cấp bao nhiêu lít dầu?"} {
		s9 := stepOf(t, traces.NewRecord(realTurn(t, realAsk(t), person("director", ""), q)).Steps, "S9")
		if slices.ContainsFunc(s9.Rejected, func(x string) bool { return strings.Contains(x, traces.RejectedDraft) }) {
			t.Errorf("%q: S9 không loại bản nháp nào mà vết nói có: %q", q, s9.Rejected)
		}
	}
	turn := realTurn(t, realAsk(t), person("director", ""), "Quy trình xử lý chênh lệch nhiên liệu là gì?")
	turn.Decision.Why = traces.Why{}
	turn.Decision.Verdict = "false|fallback|NUM_NOT_IN_EVIDENCE"
	turn.Response.Verdict = contracts.Verdict{Pass: false, Action: contracts.ActionFallback}
	if s9 := stepOf(t, traces.NewRecord(turn).Steps, "S9"); len(s9.Rejected) != 1 || !traces.IsNotRecorded(s9.Rejected[0]) {
		t.Errorf("không có Why thì phải ghi ô trống: %q", s9.Rejected)
	}
}

func TestTraceFull_AllTextPassesThroughSanitizer(t *testing.T) {
	secret := "AKIA" + strings.Repeat("Q7", 8)
	turn := realTurn(t, realAsk(t), person("director", ""), "EX-03 hôm nay được cấp 4k dầu đúng không?")
	w := &turn.Decision.Why
	for _, n := range []*traces.Notes{&w.Normalize, &w.Resolve, &w.Intent, &w.Route, &w.Context, &w.Validate, &w.Generate, &w.Respond} {
		if len(n.Reasons) == 0 {
			t.Fatalf("tiền đề: lượt thật phải mang giải thích ở mọi chặng đã xuất: %+v", w)
		}
		n.Reasons = append(slices.Clone(n.Reasons), "khoá "+secret)
		n.Rejected = append(slices.Clone(n.Rejected), "loại: password=hunter2pw")
	}
	clean, err := traces.SanitizeRecord(traces.NewRecord(turn))
	if err != nil {
		t.Fatal(err)
	}
	b, _ := json.Marshal(clean)
	for _, leak := range []string{secret, "hunter2pw"} {
		if strings.Contains(string(b), leak) {
			t.Errorf("bí mật %q còn trong bản ghi đã làm sạch: %s", leak, b)
		}
	}
	if !strings.Contains(string(b), traces.Masked) {
		t.Errorf("chữ mới phải bị che bằng %s", traces.Masked)
	}
}

func TestTraceFull_PreservesDecisionAndIdempotency(t *testing.T) {
	q := "RL-02 và máy 03 hôm nay được cấp 3850 L đúng không?"
	a, b := realTurn(t, realAsk(t), person("director", ""), q), realTurn(t, realAsk(t), person("director", ""), q)
	for range 20 {
		b = realTurn(t, realAsk(t), person("director", ""), q)
		ja, _ := json.Marshal(a.Decision.Why)
		jb, _ := json.Marshal(b.Decision.Why)
		if string(ja) != string(jb) {
			t.Fatalf("cùng lượt, hai lần chạy ra giải thích khác nhau:\n%s\n%s", ja, jb)
		}
	}
	x := b.Decision
	x.Why.Route.Reasons = append(slices.Clone(x.Why.Route.Reasons), "thêm")
	x.Why.Intent.Rejected = nil
	if d := traces.Diff(b.Decision, x); len(d) != 0 {
		t.Errorf("giải thích không phải quyết định, Diff phải rỗng, được %v", d)
	}
}

func TestTraceFull_PersistedRecordDoesNotDuplicateWhy(t *testing.T) {
	turn := realTurn(t, realAsk(t), person("director", ""), "EX-03 hôm nay được cấp bao nhiêu lít dầu?")
	if len(turn.Decision.Why.Route.Reasons) == 0 {
		t.Fatal("tiền đề: lượt thật phải mang Why")
	}
	rec := traces.NewRecord(turn)
	if got := rec.Decision.Why; len(whyLines(got)) != 0 {
		t.Errorf("bản ghi bền không được giữ Why: %+v", got)
	}
	if len(turn.Decision.Why.Route.Reasons) == 0 {
		t.Errorf("NewRecord không được sửa Turn của nơi gọi")
	}
	for _, s := range rec.Steps {
		if s.Stage == "S5" && (traces.IsNotRecorded(s.Reason) || !strings.Contains(s.Reason, "đã kiểm theo thứ tự")) {
			t.Errorf("giải thích phải nằm trong Steps: %+v", s)
		}
	}
	b, _ := json.Marshal(rec.Decision)
	if strings.Contains(string(b), `"why"`) {
		t.Errorf("JSON của quyết định bền không được có why: %s", b)
	}
}
