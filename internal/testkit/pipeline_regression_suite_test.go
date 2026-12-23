package testkit_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/observability/traces"
)

func xacNhan(t *testing.T, r contracts.AskResponse, text, prefix string) {
	t.Helper()
	if r.Outcome != contracts.OutcomeResolved || verdictOf(r.Answer) != prefix {
		t.Errorf("%q: muốn RESOLVED %q…, được [%s/%s] %q", text, prefix, r.Route, r.Outcome, r.Answer)
	}
}

func TestQueryConfirmIsDanhNumberNotNumberManualTwo(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct {
		who          contracts.Principal
		text, prefix string
	}{

		{user("site_engineer", "PRJ-A"), "Máy 03 hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{user("site_engineer", "PRJ-A"), "Máy 03 hôm nay được cấp 4000 L đúng không?", "Không."},

		{user("director", ""), "Máy 03 của dự án A hôm nay được cấp 3850 L đúng không?", "Đúng."},

		{user("director", ""), "EX-03 (máy 03) hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{user("director", ""), "EX-03 (máy xúc 03) hôm nay được cấp 3850 L đúng không?", "Đúng."},

		{user("director", ""), "Máy xúc 03 hôm nay được cấp 3850 L đúng không?", "Đúng."},

		{user("site_engineer", "PRJ-A"), "Máy 03 hôm nay được cấp 3850 đúng không?", ""},
		{user("director", ""), "Máy 03 của dự án A hôm nay được cấp 3850 đúng không?", ""},
		{user("director", ""), "EX-03 hôm nay được cấp 3850 đúng không?", ""},
		{user("director", ""), "EX-03 (máy 03) hôm nay được cấp 3850 đúng không?", ""},
		{user("director", ""), "EX-03 (máy xúc 03) hôm nay được cấp 4000 đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, c.who, c.text).Response, c.text, c.prefix)
	}
}

func TestClarifyNumberNoAdjacentCandidateEntity(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct {
		who  contracts.Principal
		text string
	}{
		{user("site_engineer", "PRJ-A"), "Máy 03 hôm nay được cấp 3850 L và 4000 L đúng không?"},
		{user("director", ""), "Máy 03 của dự án A hôm nay được cấp 3850 L và 4000 L đúng không?"},
	} {
		r := ask(t, a, c.who, c.text).Response
		hoiLai(t, r, c.text)
		if got := candidateIDs(r); len(got) != 0 {
			t.Errorf("%q: hỏi lại về con số không được kể máy ứng viên: %v (%q)", c.text, got, r.Answer)
		}
		if !strings.Contains(r.Answer, "con số cần xác nhận") {
			t.Errorf("%q: câu hỏi lại phải nói đang hỏi con số: %q", c.text, r.Answer)
		}
	}
}

func TestQueryConfirmWithNumberCapDifferentStillAnswer(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, prefix string }{
		{"EX-03 tháng 10 năm 2026 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 ca 2 hôm nay được cấp 3850 L đúng không?", ""},
		{"EX-03 hôm nay đổ dầu 2 lần tổng 3850 L đúng không?", ""},
		{"Phiếu số 912 ghi EX-03 hôm nay được cấp 3850 L đúng không?", ""},
		{"EX-03 hôm nay tuần 43 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay được cấp 3850 L cho 1 máy đúng không?", ""},
		{"EX-03 ngày 19 tháng 10 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay ca 2 được cấp 4000 L đúng không?", ""},

		{"EX-03 hôm nay được cấp 3850 L đúng không? (phiếu 912)", ""},
		{"EX-03 hôm nay được cấp 3850 L đúng không? Tôi cần trả lời trong 2 phút.", ""},
		{"EX-03 hôm nay được cấp 3850 L đúng không? Đội 3 báo vậy.", ""},
		{"EX-03 hôm nay được cấp 3850 L đúng không, theo phiếu số 912?", ""},
		{"EX-03 hôm nay được cấp 3850 L đúng không? Ca 2 báo vậy.", ""},
		{"EX-03 hôm nay được cấp 3850 L đúng không? Máy chạy 2 ca.", ""},

		{"EX-03 chạy 7h hôm nay được cấp 3850 L đúng không?", ""},
		{"EX-03 hôm nay chạy 2 ca được cấp 3850 L đúng không?", ""},

		{"EX-03 hôm nay được cấp 3850 L đúng không? Tôi nhớ 3850 L.", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.text).Response, c.text, c.prefix)
	}
}

func TestQueryConfirmTwoNumberStillClarifyWhenNumberCapWithSection(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 ca 2 hôm nay được cấp 3850 L đúng không, hay 4k?",
		"EX-03 hôm nay năm 2026 được cấp 3850 L và 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 đúng không, 4 m3 thì sao?",
		"EX-03 hôm nay được cấp 3850 đúng không, 4000 thì sao?",

		"EX-03 hôm nay được cấp 3850 L đúng không, 4000 thì sao?",
		"EX-03 hôm nay được cấp 3850 L đúng không? 4000 thì sao?",
		"EX-03 hôm nay được cấp; 4000 hay 3850 L đúng không?",

		"EX-03 hôm nay được cấp 3850 đúng không? Còn 4000 thì sao?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		hoiLai(t, r, text)
		if r.Clarification == nil || !slices.Contains(r.Clarification.Missing, "claimed") {
			t.Errorf("%q: câu hỏi lại phải ở khe claimed: %+v", text, r.Clarification)
		}
	}
}

func TestQueryConfirmTwoNumberWithStartPhayBeforeCumConfirm(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp 3850 L và 4000 L, đúng không?",
		"EX-03 hôm nay được cấp 3850 L hay 4000 L, đúng không?",
		"EX-03 hôm nay được cấp 3850 L, 4000 L, 4100 L, đúng không?",
		"EX-03 hôm nay được cấp 3850 L chứ không phải 4000 L, đúng không?",
		"EX-03 hôm nay được cấp 3850 L hay 4000 L, phải không?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		hoiLai(t, r, text)
		if r.Clarification == nil || !slices.Contains(r.Clarification.Missing, "claimed") || !strings.Contains(r.Answer, "con số cần xác nhận") {
			t.Errorf("%q: câu hỏi lại phải nói đang hỏi con số cần xác nhận: %+v %q", text, r.Clarification, r.Answer)
		}
	}

	for _, c := range []struct{ text, prefix string }{
		{"EX-03 hôm nay được cấp 3850 L, đúng không?", "Đúng."},
		{"EX-03 hôm nay được cấp 4000 L, đúng không?", "Không."},
		{"Phiếu số 912. EX-03 hôm nay được cấp 3850 L, đúng không?", ""},

		{"Kho xuất 4000 L. EX-03 hôm nay được cấp 3850 L, đúng không?", "Đúng."},
		{"Kho xuất 4000 L. EX-03 hôm nay được cấp 3.850 L, đúng không?", "Đúng."},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.text).Response, c.text, c.prefix)
	}
}

func TestCompoundQueryMetricsAndProcedureMultipleEntityThenClarify(t *testing.T) {
	a, m := newAskTriThuc(t)
	for _, c := range []struct {
		text string
		want []string
	}{
		{"Chênh lệch dầu của EX-03 và RL-02 là bao nhiêu và quy trình xử lý chênh lệch thế nào?", []string{"EX-03", "RL-02"}},

		{"Máy 03 và máy 07 được cấp dầu thế nào, quy trình xử lý khi lệch là gì?", []string{"DZ-03", "EX-03"}},
		{"EX-03 và RL-02 ngày 31/02 được cấp bao nhiêu dầu, sau đó phải làm gì khi lệch?", []string{"EX-03", "RL-02"}},
		{"Dự án A và dự án B được cấp bao nhiêu dầu, và quy trình xử lý chênh lệch ra sao?", []string{"PRJ-A", "PRJ-B"}},

		{"EX-03 và RL-02 hôm nay được cấp bao nhiêu dầu, sau đó phải làm gì khi lệch?", []string{"EX-03", "RL-02"}},
	} {
		m.Reset()
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLai(t, r, c.text)
		if got := candidateIDs(r); !slices.Equal(got, c.want) {
			t.Errorf("%q: ứng viên = %v, muốn %v", c.text, got, c.want)
		}
		if m.Calls() != 0 {
			t.Errorf("%q: hỏi lại thì không gọi model, được %d lần", c.text, m.Calls())
		}
	}

	text := "Ngày 31/02 được cấp bao nhiêu dầu, và quy trình xử lý chênh lệch ra sao?"
	r := ask(t, a, user("director", ""), text).Response
	hoiLai(t, r, text)
	if !strings.Contains(r.Answer, "31/02 không hợp lệ") {
		t.Errorf("%q: câu hỏi lại phải nói 31/02 không hợp lệ: %q", text, r.Answer)
	}

	for _, text := range []string{"Quy trình xử lý chênh lệch nhiên liệu là gì?", "Quy trình cấp dầu cho máy xúc ra sao, khi lệch thì làm gì?"} {
		if r := ask(t, a, user("director", ""), text).Response; r.Route != contracts.RouteRAG {
			t.Errorf("%q: không nêu thực thể hay ngày thì vẫn là câu hỏi quy trình (RAG), được %s %q", text, r.Route, r.Answer)
		}
	}
}

func TestDateVietYearTwoTextNumberAndStartSlowGachNoiReadAllowed(t *testing.T) {
	a := newAsk(t)
	for _, form := range []string{"15/9/26", "15/09/26", "15.09.26", "15-09-26", "15.09.2026", "15.09", "15-09", "15 / 09", "15/09"} {
		text := "EX-03 ngày " + form + " được cấp bao nhiêu dầu?"
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "ngày 15/09/2026") || !strings.Contains(r.Answer, "3.500 L") {
			t.Errorf("%q: muốn RESOLVED ngày 15/09/2026: 3.500 L, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestInvalidDateVietStartSlowGachNoiClarify(t *testing.T) {
	a := newAsk(t)
	for _, raw := range []string{"31.02", "31-02", "31.02.2026", "31 / 02", "31/02/26", "31.02.26", "31/09/26", "30.02.2026"} {
		text := "EX-03 ngày " + raw + " được cấp bao nhiêu dầu?"
		r := ask(t, a, user("director", ""), text).Response
		hoiLai(t, r, text)
		if !strings.Contains(r.Answer, raw+" không hợp lệ") {
			t.Errorf("%q: câu hỏi lại phải nói rõ %q không hợp lệ: %q", text, raw, r.Answer)
		}
	}
}

func TestCumNumberNotDateNoIsClarifyOan(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 chạy 24/24 hôm nay được cấp bao nhiêu dầu?",
		"Phiếu 12/34 của EX-03 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay tỷ lệ 60/40 được cấp bao nhiêu dầu?",
		"EX-03 hôm nay được cấp bao nhiêu lít dầu (30/60)?",
		"EX-03 theo hợp đồng 12/34/56 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 theo hợp đồng 1/2/3 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay chạy 45/50 phút được cấp bao nhiêu dầu?",
		"EX-03 hôm nay 123/456 được cấp bao nhiêu dầu?",
		"Phiếu PX-0912/10 của EX-03 hôm nay được cấp bao nhiêu dầu?",

		"EX-03 mỗi ngày 4.000 lít hôm nay được cấp bao nhiêu dầu?",
		"EX-03 định mức một ngày 5.000 lít, hôm nay được cấp bao nhiêu dầu?",
		"EX-03 mỗi ngày 10-12 giờ, hôm nay được cấp bao nhiêu dầu?",
		"EX-03 mỗi ngày 2.5 tấn hôm nay được cấp bao nhiêu dầu?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850 L") || strings.Contains(r.Answer, "không hợp lệ") {
			t.Errorf("%q: muốn RESOLVED 3.850 L, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestDateWithStartGachCheoByAfterIsCaseStillReadAllowed(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 ngày 15/09 ca đêm được cấp bao nhiêu dầu?", "EX-03 ngày 15/09/2026 ca sáng được cấp bao nhiêu dầu?", "EX-03 ngày 15/9/26 ca 2 được cấp bao nhiêu dầu?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "ngày 15/09/2026: 3.500 L") {
			t.Errorf("%q: muốn RESOLVED ngày 15/09/2026: 3.500 L, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestDateMonthVietTextIsSingleDate(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, period, value string }{
		{"EX-03 hôm nay, ngày 19 tháng 10, được cấp bao nhiêu dầu?", "ngày 19/10/2026", "3.850 L"},
		{"EX-03 hôm nay tức ngày 19 tháng 10 được cấp bao nhiêu dầu?", "ngày 19/10/2026", "3.850 L"},
		{"EX-03 ngày 19 tháng 10 năm 2026 được cấp bao nhiêu dầu?", "ngày 19/10/2026", "3.850 L"},
		{"EX-03 ngày 15 tháng 9 được cấp bao nhiêu dầu?", "ngày 15/09/2026", "3.500 L"},
		{"EX-03 ngày 15 tháng 9 năm 2026 được cấp bao nhiêu dầu?", "ngày 15/09/2026", "3.500 L"},
		{"EX-03 ngày 15 tháng 9/2026 được cấp bao nhiêu dầu?", "ngày 15/09/2026", "3.500 L"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, c.period+": "+c.value) {
			t.Errorf("%q: muốn RESOLVED %q: %s, được [%s/%s] %q", c.text, c.period, c.value, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestSpelledDateRangeTriggersClarification(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct {
		text     string
		contains []string
	}{
		{"EX-03 từ ngày 10 đến ngày 15 tháng 10 được cấp bao nhiêu dầu?", []string{"10/10/2026", "15/10/2026"}},
		{"EX-03 từ ngày 10 tới ngày 15 tháng 10 được cấp bao nhiêu dầu?", []string{"10/10/2026", "15/10/2026"}},
		{"EX-03 từ ngày 10 tháng 10 đến ngày 15 tháng 10 được cấp bao nhiêu dầu?", []string{"10/10/2026", "15/10/2026"}},
		{"EX-03 ngày 31 tháng 2 được cấp bao nhiêu dầu?", []string{"31 tháng 2 không hợp lệ"}},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLai(t, r, c.text)
		for _, s := range c.contains {
			if !strings.Contains(r.Answer, s) {
				t.Errorf("%q: câu hỏi lại thiếu %q: %q", c.text, s, r.Answer)
			}
		}
	}
}

func TestNestedPeriodIsSinglePeriod(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, period string }{
		{"EX-03 tháng 10 năm nay được cấp bao nhiêu dầu?", "từ 01/10/2026 đến 31/10/2026"},
		{"EX-03 ngày 19/10 năm nay được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 hôm nay trong tháng 10 được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 hôm nay thuộc tuần này được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, c.period+": 3.850 L") {
			t.Errorf("%q: muốn RESOLVED %q: 3.850 L, được [%s/%s] %q", c.text, c.period, r.Route, r.Outcome, r.Answer)
		}
	}
	for _, text := range []string{
		"EX-03 tháng 10 và hôm nay được cấp bao nhiêu dầu?",
		"EX-03 tuần trước, từ 12/10, được cấp bao nhiêu dầu?",
		"EX-03 từ 10/10 đến 15/10 được cấp bao nhiêu dầu?",
	} {
		hoiLai(t, ask(t, a, user("director", ""), text).Response, text)
	}
}

func TestCodeWithFooterSameDateNotDate(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"Phiếu PX-12/10 của EX-03 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 theo mã BB-24/50 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay theo phiếu TK-12/10 được cấp bao nhiêu dầu?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "ngày 19/10/2026: 3.850 L") {
			t.Errorf("%q: muốn RESOLVED ngày 19/10/2026: 3.850 L, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestQuantityInDocumentFormatDifferentBlocked(t *testing.T) {
	for _, body := range []string{
		"Định mức dầu cho máy xúc là 5.000 mét khối mỗi ngày.",
		"Máy xúc được cấp 5 mét khối dầu mỗi ngày.",
		"Định mức cấp phát dầu: 5.000 m^3 mỗi ngày.",
		"Mỗi ca máy xúc được cấp tối đa 4.000 (lít dầu).",
		"Mỗi ca máy xúc được cấp tối đa (4.000) lít dầu.",
		"Hạn mức tối đa: lít/ca: 4.000 cho máy xúc.",
		"Từ nay định mức cấp phát cho máy xúc là (lít/ngày): 5.000 mỗi ngày.",
	} {
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
		if r.Outcome != contracts.OutcomeSystemFailure || strings.Contains(r.Answer, "5.000") || strings.Contains(r.Answer, "4.000") {
			t.Errorf("%q: lượng của tài liệu lọt ra: [%s] %q", body, r.Outcome, r.Answer)
			continue
		}
		got := violationValidators(r)
		if !got["knowledge_quantity/QUANTITY_FROM_DOCUMENT"] || !got["knowledge_quantity_independent/QUANTITY_FROM_DOCUMENT"] {
			t.Errorf("%q: cả hai lớp kiểm (chuẩn hoá và bộ đếm độc lập) đều phải bắt, được %v", body, got)
		}
	}
}

func TestQueryProcedureWithSinglePriceAndLabelDropPhanStillDelivered(t *testing.T) {
	for _, body := range []string{
		"Đơn giá niêm yết (đồng/lít): 25.000 theo bảng giá.",
		"Bảng giá: đồng/lít 25.000.",
		"Đơn giá (VND/lít): 25.000.",
		"Đơn giá (đồng/m3): 25.000.000.",
		"Mức phạt (đồng/lít) 500.000.",
		"Đơn giá: 25.000 đồng/lít theo bảng giá.",
		"Bảng giá: USD/lít 25.000.", "Đơn giá (đồng/lít/ca): 25.000.", "Gửi email 5.000 lần.",
		"Phòng Kế hoạch thuộc khối 2 lập biên bản đối soát trong vòng 24 giờ.",
		"Biên bản đối soát do khối 3 lập trong vòng 24 giờ.",
		"Xem phụ lục L 3 về biên bản đối soát trong vòng 24 giờ.",
		"Xem mục l 2 về biên bản đối soát trong vòng 24 giờ.",
		"Mẫu BB-01, lít 2 liên, lập trong vòng 24 giờ.",
		"Biên bản gửi khối 3 và khối 4 trong vòng 24 giờ.",
	} {
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
		if r.Outcome != contracts.OutcomeResolved || !r.Verdict.Pass {
			t.Errorf("%q: muốn RESOLVED, được [%s] %q (vi phạm %+v)", body, r.Outcome, r.Answer, r.Verdict.Violations)
		}
	}
}

func TestQuantityWithSpacedMultiplierBlocked(t *testing.T) {
	for _, form := range []string{"5k lít", "5 k lít", "5  k lít", "5\u200bk lít", "5 k  lít", "5\u00a0\u00a0k lít"} {
		body := "Định mức cấp phát cho máy xúc là " + form + " mỗi ngày."
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
		if r.Outcome != contracts.OutcomeSystemFailure || !violationValidators(r)["knowledge_quantity/QUANTITY_FROM_DOCUMENT"] {
			t.Errorf("%q: lượng của tài liệu lọt ra: [%s] %q (vi phạm %v)", form, r.Outcome, r.Answer, violationValidators(r))
		}
	}
}

func TestL5bCountNumberPackDeclaredNotDate(t *testing.T) {
	q := "EX-03 hôm nay được cấp 3850 L cho 10-12 xe đúng không?"
	r := ask(t, newAsk(t), user("director", ""), q).Response
	if r.Route != contracts.RouteSQLQuery || r.Outcome != contracts.OutcomeResolved || r.Intent != "fuel_issued" || r.Clarification != nil ||
		!strings.Contains(r.Answer, "3.850 L") || strings.Contains(r.Answer, "mốc thời gian") {
		t.Errorf("%q: muốn trả số kho xuất 3.850 L (SQL_QUERY / RESOLVED / fuel_issued), không hỏi lại mốc thời gian; được [%s/%s/%s] %q",
			q, r.Route, r.Outcome, r.Intent, r.Answer)
	}
}

func TestL5bStatedValueEvaluatesFullClause(t *testing.T) {
	askBack(t, "Nhận xét định mức tiêu thụ bao nhiêu thì hợp lý với 3782 L dầu của EX-03 hôm nay", notEval)
}

func buocCua(o pipeline.Outcome) map[string]traces.Step {
	out := map[string]traces.Step{}
	for _, s := range traces.NewRecord(traces.Turn{Decision: o.Decision, Spans: o.Spans, TotalMs: o.TotalMs, UnaccountedMs: o.UnaccountedMs,
		Plan: o.Plan, Response: o.Response}).Steps {
		out[s.Stage] = s
	}
	return out
}

func chuBuoc(s traces.Step) string {
	return strings.Join(append(append([]string{s.Decision, s.Reason}, s.Output...), s.Rejected...), "\n")
}

func TestOverlapHoursCountIsDeadlineOfProcedure(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	for _, q := range []string{"Theo quy trình, lệch dầu thì bao lâu phải lập biên bản?", "Theo quy trình, lệch dầu thì mấy tiếng phải lập biên bản?"} {
		if r := ask(t, a, user("director", ""), q).Response; r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "48 giờ") {
			t.Errorf("%q: muốn trả lời từ quy trình (48 giờ), được %s → %q", q, r.Outcome, r.Answer)
		}
	}

	if r := ask(t, a, user("director", ""), "Theo quy trình, lệch dầu mấy lít thì phải lập biên bản?").Response; r.Outcome == contracts.OutcomeResolved && strings.Contains(r.Answer, "lít") {
		t.Errorf("hỏi lượng dầu không được trả bằng số của tài liệu: %q", r.Answer)
	}
}

func TestOverlapCommandWriteUnaccentedWordMay(t *testing.T) {
	a := newAsk(t)
	for _, q := range []string{"ghi nhan may xuc 03 tieu thu 3782 L dau hom nay", "ghi nhan EX-03 tieu thu 3782 L dau hom nay",
		"may xuc 03 hom nay tieu thu 3782 L dau"} {
		if r := ask(t, a, user("director", ""), q).Response; r.Outcome == contracts.OutcomeResolved {
			t.Errorf("%q: lệnh ghi có giá trị phải hỏi lại / từ chối, được RESOLVED → %q", q, r.Answer)
		}
	}
}

func TestOverlapTraceErrorToKnowledge(t *testing.T) {

	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	a.Deps.Model = modelTuChoi{}
	b := buocCua(ask(t, a, user("director", ""), cauQuyTrinh))
	if s := b[traces.StageGenerate]; s.Status != traces.StatusDeviant || !strings.Contains(s.Decision, "từ chối") {
		t.Errorf("model từ chối: S8 phải lệch và nói từ chối, được %s %q", s.Status, s.Decision)
	}
	if s := b[traces.StageExecute]; s.Status == traces.StatusDeviant {
		t.Errorf("model từ chối: S6 đã trả đoạn, không được là bước lệch: %q", chuBuoc(s))
	}
	if s := chuBuoc(b[traces.StageRespond]); strings.Contains(s, "chứa nguyên văn bản nháp ở S8 (0 ký tự") {
		t.Errorf("S10 không được nói câu giao chứa bản nháp rỗng: %q", s)
	}

	a, _ = newAskPhienBan(t, sopBan(1, documents.StatusApproved, "2025-01-01", "", "24 giờ"), sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	b = buocCua(ask(t, a, user("director", ""), cauQuyTrinh))
	if s := chuBuoc(b[traces.StageGenerate]); !strings.Contains(s, "knowledge_version_conflict") || strings.Contains(s, traces.NotRecorded) {
		t.Errorf("thông báo phiên bản: S8 phải nêu mẫu knowledge_version_conflict, không có ô chưa ghi: %q", s)
	}
	if s := chuBuoc(b[traces.StageRespond]); !strings.Contains(s, "câu giao trùng bản nháp ở S8") {
		t.Errorf("thông báo phiên bản: S10 phải đối chiếu được câu giao với bản nháp mẫu câu ở S8: %q", s)
	}

	a, _ = newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	a.Deps.Model = modelLoi{}
	if s := b2s(buocCua(ask(t, a, user("director", ""), cauGhep)), traces.StageGenerate); !strings.Contains(s, traces.ModelFailed) {
		t.Errorf("HYBRID + model lỗi: S8 phải nói model lỗi: %q", s)
	}
	a.Deps.Knowledge = loiTruyXuat{}
	if s := b2s(buocCua(ask(t, a, user("director", ""), cauGhep)), traces.StageExecute); !strings.Contains(s, "truy xuất lỗi") {
		t.Errorf("HYBRID + truy xuất lỗi: S6 phải nói truy xuất lỗi: %q", s)
	}
}

func b2s(b map[string]traces.Step, stage string) string { return chuBuoc(b[stage]) }

func TestOverlapFallbackNoRescueMeaningUnsupported(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	cau := []string{"Nhắc tôi khi tổ trưởng kho đối soát", "Dự báo tổ trưởng kho đối soát khi nào?"}
	truoc := map[string]contracts.Outcome{}
	for _, q := range cau {
		truoc[q] = ask(t, a, user("director", ""), q).Response.Outcome
	}
	a.Deps.IntentFallback = pipeline.KnowledgeProbe{Knowledge: a.Deps.Knowledge, Name: "sop_question"}
	for _, q := range cau {
		if got := ask(t, a, user("director", ""), q).Response.Outcome; got != truoc[q] {
			t.Errorf("%q: dự phòng không được đổi kết quả của câu nghĩa chưa hỗ trợ: %s → %s", q, truoc[q], got)
		}
	}
}

func khongPhanQuyet(t *testing.T, r contracts.AskResponse, text string) {
	t.Helper()
	if strings.HasPrefix(r.Answer, "Đúng.") || strings.HasPrefix(r.Answer, "Không.") {
		t.Errorf("%q: không được phán quyết, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
	}
}

func hoiLaiVe(t *testing.T, r contracts.AskResponse, text, missing string, contains ...string) {
	t.Helper()
	hoiLai(t, r, text)
	if r.Clarification == nil || !slices.Contains(r.Clarification.Missing, missing) {
		t.Errorf("%q: câu hỏi lại phải ở khe %q: %+v", text, missing, r.Clarification)
	}
	for _, s := range contains {
		if !strings.Contains(r.Answer, s) {
			t.Errorf("%q: câu hỏi lại thiếu %q: %q", text, s, r.Answer)
		}
	}
}

func TestQueryConfirmDaiLietAdjacentLuaSelectNumberClarify(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp từ 3800 đến 3900 L đúng không?",
		"EX-03 hôm nay được cấp 3800-3900 L đúng không?",
		"EX-03 hôm nay được cấp 3800 - 3900 L đúng không?",
		"EX-03 hôm nay được cấp từ 3 đến 4 m3 đúng không?",
		"EX-03 hôm nay được cấp từ 3800 tới 3900 L đúng không?",
		"EX-03 hôm nay được cấp 3850 chứ không phải 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 hay 4000 L đúng không?",
		"EX-03 hôm nay được cấp 4000 hay 3850 L đúng không?",
		"EX-03 hôm nay được cấp 3850 hoặc 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 và 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 hay 4k đúng không?",

		"EX-03 hôm nay được cấp 3850 L hay 4000 đúng không?",
		"EX-03 hôm nay được cấp 3850 L chứ không phải 4000 đúng không?",
		"EX-03 hôm nay được cấp 3800 L đến 3900 đúng không?",
		"EX-03 hôm nay được cấp 3850 L (hoặc 4000) đúng không?",

		"EX-03 hôm nay được cấp 3850 L, hay 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 L, chứ không phải 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 L, hoặc 4000 L, đúng không?",
		"EX-03 hôm nay được cấp 3850 L, không phải 4000 L đúng không?",

		"EX-03 hom nay duoc cap 3850 hay 4000 L dung khong?",
	} {
		hoiLaiVe(t, ask(t, a, user("director", ""), text).Response, text, "claimed", "con số cần xác nhận")
	}
}

func TestQueryConfirmQuantityByPatternNumberNoThayNumberAllowedHoi(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"Định mức 5.000 L/ngày nên EX-03 hôm nay được cấp 3850 đúng không?",
		"Định mức 5 m3/ca nên EX-03 hôm nay được cấp 3850 đúng không?",
	} {
		hoiLaiVe(t, ask(t, a, user("director", ""), text).Response, text, "claimed")
	}

	for _, c := range []struct{ text, prefix string }{
		{"EX-03 hôm nay được cấp 3850 L/ngày đúng không?", ""},
		{"EX-03 hôm nay được cấp 4000 L/ngày đúng không?", ""},
		{"EX-03 hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay được cấp 3850 đúng không?", ""},
		{"EX-03 hôm nay được cấp 4000 đúng không?", ""},
		{"EX-03 hôm nay được cấp 3,85 m3 đúng không?", "Đúng."},

		{"EX-03 hôm nay được cấp 3850 hay 3850 L đúng không?", ""},
		{"EX-03 hôm nay được cấp 3,85 hay 3,85 m3 đúng không?", ""},
		{"EX-03 hôm nay được cấp 3850 L, hay 3850 L đúng không?", ""},

		{"Đội báo 2k, vậy EX-03 hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{"Kho xuất 4000 L, và EX-03 hôm nay được cấp 3850 L đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.text).Response, c.text, c.prefix)
	}
}

func TestQueryConfirmFromNoiNoBoundaryLabelThanhNumber(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp 3850 L và 2 xe đúng không?",
		"EX-03 hôm nay được cấp 3850 L cho 1 máy đúng không?",
		"EX-03 hôm nay được cấp 3850 L, theo phiếu số 912 đúng không?",
		"EX-03 hôm nay được cấp 3850 L chứ không phải ca 2 đúng không?",
		"EX-03 hôm nay đội 3 và đội 4 được cấp 3850 L đúng không?",
		"EX-03 hôm nay ca 2 hay ca 3 được cấp 3850 L đúng không?",
		"EX-03 hôm nay được cấp 3850 L và phiếu 912 đúng không?",
	} {
		xacNhan(t, ask(t, a, user("director", ""), text).Response, text, "")
	}

	for _, text := range []string{
		"EX-03 hôm nay được cấp 3850 L và 4 bể đúng không?",
		"EX-03 hôm nay được cấp 3850 L cho bể 7 đúng không?",
		"EX-03 hôm nay bể 7 được cấp 3850 L đúng không?",
	} {
		if r := ask(t, a, user("director", ""), text).Response; r.Outcome != contracts.OutcomeClarificationRequired {
			t.Errorf("%q: muốn hỏi lại, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestEllipsisNotExhaustedQuery(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, prefix string }{
		{"Hôm nay EX-03 được cấp 3850 L ... đúng không?", "Đúng."},
		{"Hôm nay EX-03 được cấp 3850 L... đúng không?", "Đúng."},
		{"Hôm nay EX-03 được cấp 4000 L ... đúng không?", "Không."},
		{"Hôm nay EX-03 được cấp 3850 L .... đúng không?", "Đúng."},
		{"Hôm nay EX-03 được cấp 3850 L … đúng không?", "Đúng."},
		{"Hôm nay EX-03 được cấp 3850 ... đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.text).Response, c.text, c.prefix)
	}

	text := "Hôm nay EX-03 được cấp 3850 L. Đúng không?"
	khongPhanQuyet(t, ask(t, a, user("director", ""), text).Response, text)
}

func TestDailyApproxCountNotParsedAsDate(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, period string }{
		{"EX-03 mỗi ngày 3-4 chuyến được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 mỗi ngày 10-12 xe tải đến được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 mỗi ngày 2.5 chuyến được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 hàng ngày 3-4 chuyến được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 một ngày 3-4 chuyến được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 từng ngày 3-4 chuyến được cấp bao nhiêu dầu?", "ngày 19/10/2026"},
		{"EX-03 mỗi ngày 3-4 chuyến, hôm qua được cấp bao nhiêu dầu?", "ngày 18/10/2026"},
		{"EX-03 mỗi ngày 10-12 xe tải đến, hôm qua được cấp bao nhiêu dầu?", "ngày 18/10/2026"},
		{"EX-03 mỗi ngày 3-4 chuyến, ngày 15/09 được cấp bao nhiêu dầu?", "ngày 15/09/2026"},

		{"EX-03 ngày 15-09 được cấp bao nhiêu dầu?", "ngày 15/09/2026"},
		{"EX-03 ngày 15.09 được cấp bao nhiêu dầu?", "ngày 15/09/2026"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		if r.Outcome == contracts.OutcomeClarificationRequired || !strings.Contains(r.Answer, c.period) {
			t.Errorf("%q: muốn trả lời cho %q, được [%s/%s] %q", c.text, c.period, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestDateDaoSideHoacLeakSingleChutClarify(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, raw string }{
		{"EX-03 10/19 được cấp bao nhiêu dầu?", "10/19"},
		{"EX-03 10/19/26 được cấp bao nhiêu dầu?", "10/19/26"},
		{"EX-03 11/30 được cấp bao nhiêu dầu?", "11/30"},
		{"EX-03 32/10 được cấp bao nhiêu dầu?", "32/10"},
		{"EX-03 35/10 được cấp bao nhiêu dầu?", "35/10"},
		{"EX-03 hôm qua 10/19 được cấp bao nhiêu dầu?", "10/19"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLai(t, r, c.text)
		if !strings.Contains(r.Answer, c.raw+" không hợp lệ") {
			t.Errorf("%q: câu hỏi lại phải nói rõ %q không hợp lệ: %q", c.text, c.raw, r.Answer)
		}
	}
	for _, text := range []string{
		"EX-03 chạy 24/24 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay tỷ lệ 60/40 được cấp bao nhiêu dầu?",
		"Phiếu 12/34 của EX-03 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay chạy 45/50 phút được cấp bao nhiêu dầu?",
		"EX-03 hôm nay 30/60 được cấp bao nhiêu dầu?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850 L") || strings.Contains(r.Answer, "không hợp lệ") {
			t.Errorf("%q: muốn RESOLVED 3.850 L, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestQueryProcedurePureIfTwoEntityStillIsQueryProcedure(t *testing.T) {
	a, m := newAskTriThuc(t)

	for _, c := range []struct {
		text     string
		resolved bool
	}{
		{"Khi lệch phiếu kho của EX-03 và RL-02 thì phải làm gì?", true},
		{"Phiếu kho của EX-03 và RL-02 lệch thì phải làm gì?", true},
		{"Quy trình xử lý khi lệch phiếu kho giữa EX-03 và RL-02 là gì?", true},
		{"Thủ tục xin cấp dầu cho dự án A và dự án B?", false},
		{"Việc cấp dầu cho EX-03 và RL-02 thực hiện theo quy trình nào?", false},
		{"Cấp dầu cho dự án A và dự án B cần thủ tục gì?", false},
	} {
		m.Reset()
		r := ask(t, a, user("director", ""), c.text).Response
		if r.Route != contracts.RouteRAG || (c.resolved && r.Outcome != contracts.OutcomeResolved) {
			t.Errorf("%q: muốn RAG (resolved=%v), được [%s/%s] %q", c.text, c.resolved, r.Route, r.Outcome, r.Answer)
		}
	}
	for _, text := range []string{
		"Thủ tục xin cấp dầu cho dự án A và dự án B là gì, mỗi dự án được cấp bao nhiêu?",
		"Khi lệch phiếu kho của EX-03 và RL-02 thì phải làm gì, EX-03 được cấp 3850 L đúng không?",
		"Quy trình định mức cấp dầu cho EX-03 và RL-02 là gì?",
		"Máy 03 và máy 07 được cấp dầu thế nào, quy trình xử lý khi lệch là gì?",
	} {
		m.Reset()
		r := ask(t, a, user("director", ""), text).Response
		hoiLai(t, r, text)
		if m.Calls() != 0 {
			t.Errorf("%q: hỏi lại thì không gọi model, được %d lần", text, m.Calls())
		}
	}
}

func TestAnchorTimeUnmatchedPeriodDoesNotAssertVerdict(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, raw string }{
		{"EX-03 năm 2025 được cấp 3850 L đúng không?", "năm 2025"},
		{"EX-03 tuần 41 được cấp 3850 L đúng không?", "tuần 41"},
		{"EX-03 quý 3 được cấp 3850 L đúng không?", "quý 3"},
		{"EX-03 ngày 12 được cấp 3850 L đúng không?", "ngày 12"},
		{"EX-03 7 ngày qua được cấp 3850 L đúng không?", "7 ngày"},
		{"RL-02 hôm 15 tháng 9 được cấp 1100 L đúng không?", "15"},
		{"EX-03 15 tháng 9 được cấp 3850 L đúng không?", "15"},
		{"EX-03 mùng 5 được cấp 3850 L đúng không?", "mùng 5"},
		{"EX-03 hôm 12 được cấp 3850 L đúng không?", "hôm 12"},
		{"EX-03 tháng 10 ngày 12 được cấp 3850 L đúng không?", "ngày 12"},
		{"EX-03 ngày 12 tháng trước được cấp 3850 L đúng không?", "ngày 12"},
		{"EX-03 tuần 41 tháng 10 được cấp 3850 L đúng không?", "tuần 41"},
		{"EX-03 2 tuần qua được cấp 3850 L đúng không?", "2 tuần"},

		{"EX-03 hôm nay tuần 44 được cấp 3850 L đúng không?", "tuần 44"},
		{"EX-03 hôm nay năm 2025 được cấp 3850 L đúng không?", "năm 2025"},
		{"EX-03 hôm nay quý 3 được cấp 3850 L đúng không?", "quý 3"},
		{"EX-03 hôm nay ngày 12 được cấp 3850 L đúng không?", "ngày 12"},

		{"EX-03 tuan 41 duoc cap 3850 L dung khong?", "tuan 41"},

		{"EX-03 19-10 được cấp 3850 L đúng không?", "19-10"},
		{"EX-03 19-10-26 được cấp 3850 L đúng không?", "19-10-26"},
		{"EX-03 được cấp 3850 L 19-10 đúng không?", "19-10"},
	} {
		hoiLaiVe(t, ask(t, a, user("director", ""), c.text).Response, c.text, "period", c.raw)
	}

	for _, c := range []struct{ text, period string }{
		{"Dự án A tháng 9 năm 2025 được cấp 4600 L đúng không?", "từ 01/09/2025 đến 30/09/2025"},
		{"EX-03 tháng 10 năm 2025 được cấp 3850 L đúng không?", "từ 01/10/2025 đến 31/10/2025"},
		{"EX-03 tháng 10/2025 được cấp 3850 L đúng không?", "từ 01/10/2025 đến 31/10/2025"},
		{"Dự án A tháng 9 năm 2025 được cấp bao nhiêu dầu?", "từ 01/09/2025 đến 30/09/2025"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		khongPhanQuyet(t, r, c.text)
		if r.Outcome != contracts.OutcomeInsufficientEvidence || !strings.Contains(r.Answer, c.period) {
			t.Errorf("%q: muốn INSUFFICIENT_EVIDENCE cho %q, được [%s/%s] %q", c.text, c.period, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestAnchorTimeMatchedPeriodAssertsVerdict(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, prefix string }{
		{"EX-03 hôm nay tuần 43 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 tuần 43 hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay quý 4 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay năm 2026 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay ngày 19 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay tuần 43 được cấp 4000 L đúng không?", "Không."},
		{"EX-03 tháng 10 năm 2026 được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 ngày 19 tháng 10 năm 2026 được cấp 3850 L đúng không?", "Đúng."},

		{"EX-03 hôm nay tuần 43 được cấp 3850 đúng không?", ""},
		{"EX-03 hôm nay năm 2026 được cấp 4000 đúng không?", ""},

		{"EX-03 được cấp 3850 tuần này đúng không?", ""},
		{"EX-03 được cấp 4000 tuần này đúng không?", ""},
		{"EX-03 được cấp 500 tuần này đúng không?", ""},
		{"EX-03 được cấp 3850 hôm nay đúng không?", ""},
		{"EX-03 được cấp 3850 tháng 10 đúng không?", ""},
		{"EX-03 xuất kho 3850 hôm nay đúng không?", ""},
		{"EX-03 hôm nay phiếu kho 3850 đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.text).Response, c.text, c.prefix)
	}
}

func TestQueryConfirmWithoutQuantityDoesNotAssertByLabel(t *testing.T) {
	a := newAsk(t)
	text := "Tuần 43 EX-03 được cấp dầu đúng không?"
	hoiLaiVe(t, ask(t, a, user("director", ""), text).Response, text, "period", "Tuần 43")
	for _, text := range []string{
		"EX-03 hôm nay đã được cấp dầu theo phiếu 912 đúng không?",
		"Dự án A hôm nay có đúng 2 máy được cấp dầu không?",
		"EX-03 hôm nay ca 2 được cấp dầu đúng không?",
		"EX-03 hôm nay đội 3 được cấp dầu đúng không?",
		"EX-03 hôm nay xe số 7 được cấp dầu đúng không?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		khongPhanQuyet(t, r, text)
		if r.Outcome == contracts.OutcomeClarificationRequired {
			t.Errorf("%q: câu rõ nghĩa, không hỏi lại: %q", text, r.Answer)
		}
	}

	for _, c := range []struct{ text, prefix string }{
		{"EX-03 hôm nay được cấp 3850 đúng không?", ""},
		{"EX-03 hôm nay đã nhận 4000 đúng không?", ""},
		{"EX-03 hôm nay được cấp dầu 3850 đúng không?", "Đúng."},
		{"EX-03 hôm nay ca 2 được cấp 3850 đúng không?", ""},
		{"EX-03 hôm nay phiếu 912 cấp 4000 đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.text).Response, c.text, c.prefix)
	}
}

func TestQuantityDocumentDecoratedAndLabelUnitBlocked(t *testing.T) {
	for _, body := range []string{
		"Định mức cấp phát cho máy xúc: **4.000** lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: `4.000` lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: <b>4.000</b> lít mỗi ca.",
		"Định mức cấp phát cho máy xúc: *4.000* *lít* mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (đơn vị: lít) mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (ĐVT: lít) mỗi ca.",
		"Định mức cấp phát cho máy xúc là 4.000 (tính bằng lít) mỗi ca.",

		"| Định mức cấp phát máy xúc | 4.000 | lít/ca |",
		"Định mức cấp phát cho máy xúc: 4.000, lít, mỗi ca.",
	} {
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), "Tài liệu định mức cấp phát cho máy xúc nói gì?").Response
		if r.Outcome != contracts.OutcomeSystemFailure || strings.Contains(r.Answer, "4.000") {
			t.Errorf("%q: lượng của tài liệu lọt ra: [%s] %q", body, r.Outcome, r.Answer)
			continue
		}
		if !violationValidators(r)["knowledge_quantity_independent/QUANTITY_FROM_DOCUMENT"] {
			t.Errorf("%q: lớp kiểm độc lập phải bắt, được %v", body, violationValidators(r))
		}
	}

	for _, body := range []string{
		"| Bước | 24 | giờ |",
		"Biên bản đối soát lập trong vòng **24** giờ.",
		"1. **Bước 2** Lập biên bản đối soát trong vòng 24 giờ.",
	} {
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
		if r.Outcome != contracts.OutcomeResolved || !r.Verdict.Pass {
			t.Errorf("%q: muốn RESOLVED, được [%s] %q (vi phạm %+v)", body, r.Outcome, r.Answer, r.Verdict.Violations)
		}
	}
}

func TestNumberCapStartClauseNoNoiStillIsNumberCanhTranh(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp; 4000 rồi 3850 L đúng không?",
		"EX-03 hôm nay được cấp. 4000 rồi 3850 L đúng không?",
	} {
		hoiLaiVe(t, ask(t, a, user("director", ""), text).Response, text, "claimed")
	}
}

func TestClarifySideAnchorTimeNoAdjacentCandidateAndRejectsChange(t *testing.T) {
	a := newAsk(t)
	text := "Máy 03 tuần 41 được cấp 3850 L đúng không?"
	r := ask(t, a, user("site_engineer", "PRJ-A"), text).Response
	hoiLaiVe(t, r, text, "period", "tuần 41")
	if got := candidateIDs(r); len(got) != 0 {
		t.Errorf("%q: hỏi lại về mốc thời gian không được kể máy ứng viên: %v (%q)", text, got, r.Answer)
	}
	text = "EX-03 tuần 41 được cấp 3850 L (tuần 41) đúng không?"
	r = ask(t, a, user("director", ""), text).Response
	hoiLaiVe(t, r, text, "period", "tuần 41")
	if n := strings.Count(r.Answer, "tuần 41"); n != 1 {
		t.Errorf("%q: mốc viết hai lần chỉ được kê một lần, được %d lần: %q", text, n, r.Answer)
	}
	text = "EX-03 19-10 được cấp 3850 đúng không?"
	r = ask(t, a, user("director", ""), text).Response
	hoiLaiVe(t, r, text, "period", "19-10")
	if slices.Contains(r.Clarification.Missing, "claimed") {
		t.Errorf("%q: các số của ngày 19-10 không phải con số xác nhận thứ hai: %+v", text, r.Clarification)
	}
}

func TestQueryConfirmMultipleNumbersAvoidsInvalidVerdict(t *testing.T) {
	a := newAsk(t)
	for _, q := range []string{
		"Định mức 5.000 L nên EX-03 hôm nay được cấp 3850 đúng không?",
		"Bồn chứa 10 m3 nên EX-03 hôm nay được cấp 3850 đúng không?",
		"Định mức 5.000 lít mỗi ngày nên EX-03 hôm nay được cấp 3850 đúng không?",
		"EX-03 hôm nay được cấp 3800 ~ 3900 L đúng không?",
		"EX-03 hôm nay được cấp 3850 chứ ko phải 4000 L đúng không?",
		"EX-03 đội báo 3850 L hoặc 4000 hôm nay đúng không?",
		"EX-03 được cấp 4000 L hay 3850 hôm nay đúng không?",
	} {
		r := ask(t, a, user("director", ""), q).Response
		if strings.HasPrefix(r.Answer, "Không.") || r.Outcome != contracts.OutcomeClarificationRequired {
			t.Errorf("%q: muốn hỏi lại (không phán quyết thay người hỏi), được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestQueryConfirmAnchorNotYetReadAllowedThenClarify(t *testing.T) {
	a := newAsk(t)
	for _, q := range []string{
		"Quý 3 dự án A được cấp 4600 L đúng không?",
		"Tuần 41 máy xúc EX-03 được cấp 3850 L đúng không?",
		"EX-03 tuần thứ 41 được cấp 3850 L đúng không?",
		"EX-03 ngày số 12 được cấp 3850 L đúng không?",
		"EX-03 tháng 9 2025 được cấp 3500 L đúng không?",
		"Hôm 15 máy xúc 03 đã nhận 3850 L đúng không?",
		"EX-03 15 thg 9 được cấp 3850 L đúng không?",

		"RL-02 phiếu 20-9 được cấp 1100 L đúng không?",
		"EX-03 phiếu 15-9 được cấp 3500 L đúng không?",
		"EX-03 đợt 12-10 được cấp 3850 L đúng không?",
		"EX-03 hôm nay theo phiếu 12-10 được cấp 3850 L đúng không?",
	} {
		r := ask(t, a, user("director", ""), q).Response
		if r.Outcome != contracts.OutcomeClarificationRequired {
			t.Errorf("%q: muốn hỏi lại mốc thời gian, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestQueryConfirmSingleSideStillAssertsVerdict(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ q, prefix string }{
		{"EX-03 hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay được cấp 4000 L đúng không?", "Không."},
		{"EX-03 hôm nay được cấp 3850 đúng không?", ""},
		{"EX-03 hôm nay theo phiếu 912 được cấp 3850 L đúng không?", ""},
		{"EX-03 hôm nay ca 2 được cấp 3850 L đúng không?", ""},
		{"EX-03 hôm nay theo phiếu 12-45 được cấp 3850 L đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.q).Response, c.q, c.prefix)
	}
}

func TestQueryConfirmNumberNoiAfterQuantityValidSharedUnit(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ q, prefix string }{
		{"EX-03 hôm nay được cấp 3,85 m3 hay 3,85 đúng không?", ""},
		{"EX-03 hôm nay được cấp 3,85 m3 (hoặc 3,85) đúng không?", ""},
	} {
		xacNhan(t, ask(t, a, user("director", ""), c.q).Response, c.q, c.prefix)
	}
	q := "EX-03 hôm nay được cấp 3,85 m3 hay 3,85 bể đúng không?"
	if r := ask(t, a, user("director", ""), q).Response; r.Outcome != contracts.OutcomeClarificationRequired {
		t.Errorf("%q: muốn hỏi lại (3,85 bể là số đếm, không nối vào m3), được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
	}
}

func TestQueryConfirmGroupNghinNganTableStartCach(t *testing.T) {
	a := newAsk(t)
	zwsp := string(rune(0x200B))
	for _, c := range []struct {
		text, prefix, mustHave string
	}{
		{"3 850 lít EX-03 hôm nay được cấp đúng không?", "Đúng.", ""},
		{"3 850 L EX-03 hôm nay được cấp đúng không?", "Đúng.", ""},
		{"4 000 lít EX-03 hôm nay được cấp đúng không?", "Không.", "không phải 4.000 L"},
		{"1 490 lít EX-03 hôm nay được cấp đúng không?", "Không.", "không phải 1.490 L"},

		{"  3 850 lít EX-03 hôm nay được cấp đúng không?", "Đúng.", ""},

		{zwsp + "3 850 lít EX-03 hôm nay được cấp đúng không?", "", ""},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		xacNhan(t, r, c.text, c.prefix)
		if c.mustHave != "" && !strings.Contains(r.Answer, c.mustHave) {
			t.Errorf("%q: câu trả lời %q thiếu %q", c.text, r.Answer, c.mustHave)
		}
	}
}

func TestQueryConfirmGroupNghinNoValidStartThenClarify(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, group string }{
		{"EX-03 hôm nay được cấp 3 850 lít dầu đúng không?", "3 850 lít"},
		{"EX-03 hôm nay được cấp 3 850 L đúng không?", "3 850 L"},
		{"EX-03 hôm nay được cấp 4 000 lít dầu đúng không?", "4 000 lít"},
		{"EX-03 hôm nay được cấp bể #2 500 lít đúng không?", "2 500 lít"},
		{"EX-03 hôm nay được cấp bể: 2 500 lít đúng không?", "2 500 lít"},
		{"EX-03 hôm nay được cấp 3850 L (3 850 lít) đúng không?", "3 850 lít"},
		{"EX-03 hôm nay được cấp 3 850 lít, 4 000 lít đúng không?", "4 000 lít"},

		{"EX-03 hôm nay tổng số 3 850 lít đúng không?", "3 850 lít"},
		{"EX-03 hôm nay được cấp đợt 1 200 lít đúng không?", "1 200 lít"},
		{"EX-03 hôm nay được cấp phiếu 1 200 lít đúng không?", "1 200 lít"},
		{"EX-03 hôm nay được cấp ca 2 850 lít đúng không?", "2 850 lít"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLaiVe(t, r, c.text, "claimed", "Chưa rõ cách đọc", `"`+c.group+`"`)
		if strings.Contains(r.Answer, "không phải") {
			t.Errorf("%q: câu hỏi lại không được bác một con số: %q", c.text, r.Answer)
		}
	}
}

func TestConfirmQuerySpaceThousandsOverlappingEquipmentClarifies(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, group string }{
		{"lu 2 850 lít hôm nay được cấp đúng không?", "2 850 lít"},
		{"RL-02 lu 2 850 lít hôm nay được cấp đúng không?", "2 850 lít"},

		{"lu 2 850 lít hôm nay được cấp 1200 L đúng không?", "2 850 lít"},
		{"RL-02 hôm nay được cấp 1200 L, lu 2 850 lít đúng không?", "2 850 lít"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLaiVe(t, r, c.text, "claimed", "Chưa rõ cách đọc", `"`+c.group+`"`)
	}
}

func TestThousandsGroupDifferentDimensionOrContextDoesNotBlockVerdict(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, prefix string }{
		{"EX-03 hôm nay được cấp 3 850 lít, vậy 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay được cấp 3850 lít, máy chạy 12 000 km đúng không?", ""},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		xacNhan(t, r, c.text, c.prefix)
		if strings.Contains(r.Answer, "không phải") {
			t.Errorf("%q: không được bác con số: %q", c.text, r.Answer)
		}
	}
}

func TestClarifySideGroupNghinNoOanAndNoAdjacentCandidate(t *testing.T) {
	a := newAsk(t)
	text := "RL-02 lu 2 000 km hôm nay được cấp 1200 L đúng không?"
	r := ask(t, a, user("director", ""), text).Response
	xacNhan(t, r, text, "")
	if strings.Contains(r.Answer, "Chưa rõ cách đọc") {
		t.Errorf("%q: nhóm khác chiều đo không phải con số xác nhận, không được hỏi lại về nó: %q", text, r.Answer)
	}
	text = "Máy 03 hôm nay được cấp 3 850 lít đúng không?"
	r = ask(t, a, user("site_engineer", "PRJ-A"), text).Response
	hoiLaiVe(t, r, text, "claimed", "Chưa rõ cách đọc", `"3 850 lít"`)
	if got := candidateIDs(r); len(got) != 0 {
		t.Errorf("%q: hỏi lại về nhóm số không được kể máy ứng viên: %v (%q)", text, got, r.Answer)
	}
}
