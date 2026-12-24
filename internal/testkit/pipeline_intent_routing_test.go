package testkit_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/intent"
)

const giaDinhChung = "Hiểu là dầu kho xuất; nếu bạn hỏi tiêu thụ / đội báo / hoá đơn thì nói rõ."

func TestS4NoMatchIntentNotOutOfScope(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")

	for _, q := range []string{
		"Hôm qua máy xúc EX-03 đổ 3.850 lít dầu đúng không?",
		"Máy xúc 07 hôm nay nạp 120 lít dầu phải không?",
		"Cầu A tuần này bơm dầu thế nào rồi?",
		"Cho mình xem tình hình dầu của lu 02 hôm qua",
		"Lu rung 02 ngày 15/10 chạy hết 200 lít dầu có đúng không?",
		"Nhiên liệu của dự án B tháng này ra sao?",
		"Tháng 9 cầu A hết 5.400 lít dầu đúng không?",
		"EX-07 ngày 19/10 đổ 1.200 L dầu phải ko?",
		"Số lít dầu của máy 07 hôm qua?",
		"Cho tôi biết lượng dầu của EX-03 hôm qua",
		"Hạ tầng C tuần trước dầu về nhiều không?",
		"Hôm nay EX-03 được xuất dầu?",

		"Hôm qua EX-03 4000 L dầu đúng không?",
		"Hôm nay EX-03 là 4000 L dầu, đúng không?",
		"Hôm nay EX-03 được 3850 L dầu đúng không?",

		"Hôm nay EX-03 xài 3782 L dầu đúng không?",
		"EX-03 hôm nay hao 3782 lít dầu phải không?",
		"EX-03 hôm nay tiêu 3782 L dầu đúng không?",
		"Hôm nay EX-03 tính tiền 4100 L dầu đúng không?",
		"EX-03 hôm nay đo 3782 L dầu đúng không?",
		"Hôm nay EX-03 được xuất, đo 3782 L dầu đúng không?",
		"EX-03 hôm nay định mức 5000 L dầu đúng không?",

		"EX-03 hôm nay ERP ghi 3900 L dầu, vậy đúng không?",

		"Đơn giá dầu xuất hôm nay của EX-03 là 4100 đúng không?",
		"Giờ máy xuất dầu hôm nay của EX-03 là 8h đúng không?",
		"Hôm nay EX-03 xuất 7 tấn dầu đúng không?",
		"Hôm nay nhân công EX-03 xuất 3850 L dầu đúng không?",

		"Hôm qua EX-03 duoc 4k dầu đúng không?",

		"Hôm nay dự án EX-03 xuất 3850 L dầu đúng không?",
	} {
		r := ask(t, a, director, q).Response
		if r.Route != contracts.RouteClarification || r.Outcome != contracts.OutcomeClarificationRequired {
			t.Errorf("%q: muốn hỏi lại nghĩa số liệu, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
			continue
		}
		if strings.Contains(r.Answer, "3.850") || strings.Contains(r.Answer, giaDinhChung) {
			t.Errorf("%q: hỏi lại mà vẫn trả số kho xuất: %q", q, r.Answer)
		}
	}

	for _, q := range []string{
		"Hôm nay EX-03 được xuất 3850 L dầu đúng không?",
		"EX-03 hôm nay xuất 4000 lít dầu phải không?",
		"Cho hỏi hôm nay EX-03 đã được xuất 3850 L dầu đúng không ạ?",
		"EX-03 ngày 19/10 được xuất 3850 L dầu đúng không?",
		"Hôm nay EX-03 xuất 4 khối dầu đúng không?",
		"Hôm nay EX-03 xuất dầu 3850 đúng không?",

		"Dầu xuất hôm nay của EX-03 là 3850 đúng không?",
		"Dầu được xuất cho EX-03 hôm nay là 3850 đúng không?",
	} {
		r := ask(t, a, director, q).Response
		if r.Route != contracts.RouteSQLQuery || r.Outcome != contracts.OutcomeResolved || r.Intent != "fuel_generic" {
			t.Errorf("%q: muốn trả lời theo ý định chung, được [%s/%s/%s] %q", q, r.Route, r.Outcome, r.Intent, r.Answer)
			continue
		}
		if !strings.Contains(r.Answer, "3.850") || !strings.Contains(r.Answer, giaDinhChung) || verdictOf(r.Answer) != "" {
			t.Errorf("%q: muốn số kho xuất 3.850 kèm câu giả định, không phán quyết — được %q", q, r.Answer)
		}
	}

	for _, q := range []string{"Hôm nay dự án Cầu A xuất 5050 L dầu đúng không?", "Hôm nay công trình Cầu A xuất 5050 L dầu đúng không?"} {
		r := ask(t, a, director, q).Response
		if r.Intent != "fuel_generic" || r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "5.050") ||
			!strings.Contains(r.Answer, giaDinhChung) || verdictOf(r.Answer) != "" {
			t.Errorf("%q: muốn số kho xuất 5.050 theo ý định chung, kèm câu giả định, không phán quyết — được [%s/%s/%s] %q", q, r.Route,
				r.Outcome, r.Intent, r.Answer)
		}
	}

	if r := ask(t, a, director, "Máy 03 hôm nay được xuất 3850 L dầu đúng không?").Response; r.Route != contracts.RouteClarification ||
		r.Intent != "fuel_generic" || r.Clarification == nil || len(r.Clarification.Candidates) != 2 {
		t.Errorf("bí danh mơ hồ: muốn hỏi lại máy nào (2 ứng viên) theo ý định chung, được [%s/%s] %q", r.Route, r.Intent, r.Answer)
	}

	for _, q := range []string{
		"VN-Index hôm nay bao nhiêu điểm?",
		"Mua dầu ăn ở đâu rẻ nhất?",
		"Dầu gội nào trị gàu tốt nhất?",
		"Máy xúc EX-03 trông ngầu quá, mình thích nhất con này",
		"Hôm qua anh Tám lái lu rung 02 đi ăn cưới ngoài thị trấn",
		"Hôm qua máy bay đổ 3.850 lít dầu đúng không?",
		"Giờ máy của EX-03 hôm qua là bao nhiêu?",
		"Giá nhân công dự án B tháng này bao nhiêu?",
		"Dầu diesel thế giới tuần này có tăng không?",
		"Nghe nói EX-03 sắp được đổi tên thành Ông Voi, đúng không?",
		"Cảm ơn bạn nhé",

		"EX-03 thay dầu nhớt lúc nào?",
		"Dầu thủy lực của máy xúc 07 loại nào?",
		"EX-03 hôm nay nhận bao nhiêu dầu nhớt?",
	} {
		if r := ask(t, a, director, q).Response; r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomeOutOfScope {
			t.Errorf("%q: ngoài phạm vi, muốn từ chối, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestS4ClarifyScopeAndCandidate(t *testing.T) {
	a := newAsk(t)
	engB := user("site_engineer", "PRJ-B")
	if r := ask(t, a, engB, "Cho mình xem tình hình dầu của lu 02 hôm qua").Response; r.Route != contracts.RouteReject ||
		r.Outcome != contracts.OutcomePermissionDenied {
		t.Errorf("kỹ sư dự án B hỏi lu 02 (dự án A): muốn từ chối vì phạm vi, được [%s/%s] %q", r.Route, r.Outcome, r.Answer)
	}
	if r := ask(t, a, engB, "Nhiên liệu của dự án B tháng này ra sao?").Response; r.Route != contracts.RouteClarification {
		t.Errorf("kỹ sư dự án B hỏi dự án B: muốn hỏi lại nghĩa số liệu, được [%s/%s] %q", r.Route, r.Outcome, r.Answer)
	}
	r := ask(t, a, user("director", ""), "Cho mình xem tình hình dầu của máy 03 hôm nay").Response
	var got []string
	if r.Clarification != nil {
		for _, c := range r.Clarification.Candidates {
			got = append(got, c.ID)
		}
	}
	slices.Sort(got)
	if r.Route != contracts.RouteClarification || strings.Join(got, ",") != "DZ-03,EX-03" {
		t.Errorf("bí danh mơ hồ máy 03: muốn hỏi lại kèm ứng viên DZ-03, EX-03, được [%s] %v %q", r.Route, got, r.Answer)
	}
}

func TestS4ClarifyOnlyAdjacentIntentWithPermission(t *testing.T) {
	a := newAsk(t)
	q := "Cầu A tuần này bơm dầu thế nào rồi?"
	r := ask(t, a, user("director", ""), q).Response
	if r.Route != contracts.RouteClarification || !strings.Contains(r.Answer, "dầu kho xuất") || !strings.Contains(r.Answer, " hay ") {
		t.Errorf("giám đốc: muốn hỏi lại kể các nghĩa số liệu, được [%s] %q", r.Route, r.Answer)
	}

	for _, bad := range []string{"(kho xuất)", "quy trình", "chào"} {
		if strings.Contains(r.Answer, bad) {
			t.Errorf("giám đốc: hỏi lại không được kể %q, được %q", bad, r.Answer)
		}
	}
	r = ask(t, a, user("driver", "EX-03"), q).Response
	if r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomeOutOfScope || strings.Contains(r.Answer, "dầu kho xuất") {
		t.Errorf("tài xế không có capability: muốn từ chối như cũ, không lộ nhãn ý định, được [%s/%s] %q", r.Route, r.Outcome, r.Answer)
	}
}

func TestS4QueryAnswerIntentSharedNoiRoPriceTop(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")

	for _, q := range []string{"EX-03 hôm nay bao nhiêu dầu?", "Máy xúc EX-03 hôm nay hết bao nhiêu dầu?", "EX-07 hôm nay bao nhiêu dầu?",
		"Dự án B hôm nay bao nhiêu dầu?"} {
		r := ask(t, a, director, q).Response
		if r.Intent != "fuel_generic" || !strings.Contains(r.Answer, giaDinhChung) {
			t.Errorf("%q: muốn ý định chung kèm câu giả định, được [%s/%s] %q", q, r.Intent, r.Outcome, r.Answer)
		}
	}
	for _, q := range []string{"EX-03 hôm nay kho xuất bao nhiêu dầu?", "EX-03 hôm nay được cấp 3850 L đúng không?"} {
		if r := ask(t, a, director, q).Response; strings.Contains(r.Answer, giaDinhChung) {
			t.Errorf("%q: ý định riêng không kèm câu giả định, được %q", q, r.Answer)
		}
	}
}

func TestS4StartNotNhienLieuEachIsDanh(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, alias := range []string{"dầu nhớt", "nhớt", "dầu thủy lực", "dầu thuỷ lực", "dầu hộp số", "dầu bôi trơn", "mỡ bôi trơn", "dầu ăn",
		"dầu gội", "dầu gió", "dầu thơm"} {
		in := a.RT.Normalizer.Normalize("Hôm nay EX-03 nhận 20 L "+alias, normalization.Options{Now: today})
		var terms []string
		for _, sp := range in.SpansOf(contracts.ValueTerm) {
			terms = append(terms, sp.Value.Text+"="+sp.Raw)
		}
		if !slices.Contains(terms, "other_oil="+alias) || slices.ContainsFunc(terms, func(s string) bool { return strings.HasPrefix(s, "diesel_fuel=") }) {
			t.Errorf("%q: muốn đọc là vật tư khác (other_oil), không phải dầu diesel — thuật ngữ đọc được %v", alias, terms)
		}
		if !strings.Contains(alias, "dầu") {
			continue
		}
		q := "Hôm nay EX-03 nhận bao nhiêu " + alias + "?"
		if r := ask(t, a, director, q).Response; r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomeOutOfScope {
			t.Errorf("%q: ngoài phạm vi, muốn từ chối, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestS4NoAfterH4(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, c := range []struct{ q, notIntent string }{
		{"Hôm nay EX-03 ghi nhận 3850 L dầu đúng không?", "fuel_issued"},
		{"Nhận xét về dầu của EX-03 hôm nay thế nào?", "fuel_issued"},
		{"EX-03 hôm nay cấp bách cần bao nhiêu dầu?", "fuel_issued"},
	} {
		r := ask(t, a, director, c.q).Response
		if r.Intent == c.notIntent || verdictOf(r.Answer) != "" ||
			(r.Route != contracts.RouteClarification && !strings.Contains(r.Answer, giaDinhChung)) {
			t.Errorf("%q: cụm ghép không phải từ khoá của %s — muốn hỏi lại hay trả lời theo ý định chung có nhãn, được [%s/%s/%s] %q", c.q,
				c.notIntent, r.Route, r.Outcome, r.Intent, r.Answer)
		}
	}

	for _, c := range []struct{ q, intent string }{
		{"EX-03 hôm nay được cấp bao nhiêu dầu?", "fuel_issued"},
		{"EX-03 hôm nay nhận bao nhiêu dầu?", "fuel_issued"},
		{"Đội báo EX-03 hôm nay bao nhiêu dầu?", "fuel_reported"},
	} {
		if r := ask(t, a, director, c.q).Response; r.Intent != c.intent {
			t.Errorf("%q: muốn ý định %s, được [%s/%s] %q", c.q, c.intent, r.Route, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{
		"Tháng này thanh toán cho nhà cung cấp dầu của EX-03 hết mấy triệu?",
		"Dự báo tiêu thụ dầu EX-03 tuần sau thế nào?",
	} {
		if r := ask(t, a, director, q).Response; r.Route != contracts.RouteClarification {
			t.Errorf("%q: nghĩa hệ chưa hỗ trợ — muốn hỏi lại, được [%s/%s/%s] %q", q, r.Route, r.Outcome, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{
		"Dầu xuất cho EX-03 hôm qua 4 củ đúng không?",
		"Hôm nay EX-03 xuất dầu 4tr đúng không?",
		"Hôm nay EX-03 xuất 4,1 triệu dầu đúng không?",
		"Hôm nay EX-03 xuất dầu 150k đúng không?",
	} {
		r := ask(t, a, director, q).Response
		if r.Route != contracts.RouteClarification || strings.Contains(r.Answer, giaDinhChung) {
			t.Errorf("%q: số ngoài miền một lần đo của dầu kho xuất — muốn hỏi lại, được [%s/%s/%s] %q", q, r.Route, r.Outcome, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{"Hôm nay EX-03 xuất 4k dầu đúng không?", "Hôm nay EX-03 xuất dầu 3850 đúng không?",
		"Tháng 9 EX-03 xuất 80000 L dầu đúng không?", "Tuần này EX-03 xuất 25000 L dầu đúng không?"} {
		if r := ask(t, a, director, q).Response; r.Intent != "fuel_generic" || !strings.Contains(r.Answer, giaDinhChung) || verdictOf(r.Answer) != "" {
			t.Errorf("%q: muốn trả lời theo ý định chung kèm câu giả định, không phán quyết — được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}
}

func TestS4CS02CumBaoMeaningNoIsMienTruOan(t *testing.T) {
	for q, note := range map[string]string{

		"Nếu mưa to thì EX-03 dự báo dùng bao nhiêu dầu?": notForecast,
		"Nếu mưa to thì dự báo EX-03 dùng bao nhiêu dầu?": notForecast,

		"Cảnh báo giúp em nếu EX-03 chưa được cấp dầu.": notWarning,

		"Dự báo EX-03 không dùng hết dầu hôm nay phải không":                 notForecast,
		"Dự báo nhanh không cần chính xác EX-03 hôm nay dùng bao nhiêu dầu?": notForecast,

		"Ghi nhận EX-03 hôm nay dùng 3782 L dầu cho ca mấy.":       notWrite,
		"Nhận xét định mức tiêu thụ 3782 L dầu hôm nay của EX-03.": notEval,
	} {
		askBack(t, q, note)
	}

	for q, note := range map[string]string{
		"Cảnh báo giúp em nếu EX-03 được cấp dầu.":                     notWarning,
		"Dự báo nhanh cần chính xác EX-03 hôm nay dùng bao nhiêu dầu?": notForecast,
		"Nếu mưa to, dự báo EX-03 dùng bao nhiêu dầu?":                 notForecast,
		"Nhận xét mức tiêu thụ 3782 L dầu hôm nay của EX-03.":          notEval,
		"Ghi nhận EX-03 hôm nay dùng 3782 L dầu cho ca sáng.":          notWrite,
	} {
		askBack(t, q, note)
	}
}

func TestS4CS02NegationPositionConditionRule(t *testing.T) {

	askBack(t, "EX-03 hôm nay không nghỉ, dùng 3782 L dầu", notWrite)

	askBack(t, "Cảnh báo giúp em nếu EX-03 được cấp dầu.", notWarning)

	askBack(t, "Cảnh báo giúp em nếu EX-03 chưa được cấp dầu, hôm nay EX-03 dùng bao nhiêu dầu?", notWarning)

	askBack(t, "Không biết EX-03 hôm nay dự báo dùng bao nhiêu dầu?", notForecast)

	askBack(t, "EX-03 hôm nay dự báo không dùng hết dầu", notForecast)
	askBack(t, "EX-03 dự báo không cần chính xác bao nhiêu dầu hôm nay?", notForecast)
	askBack(t, "EX-03 hôm nay dự báo không quá 4000 L dầu", notForecast)
	askBack(t, "Dự báo nhanh không cần chính xác cho EX-03 hôm nay", notForecast)

	answersIntent(t, "Ghi nhận EX-03 hôm nay dùng 3782 L dầu đúng không?", "fuel_consumed", "3.782")
	answersIntent(t, "ERP ghi nhận 3900 L dầu cho EX-03 hôm nay thì cảm biến đo bao nhiêu?", "fuel_consumed", "3.782")
	hoiLaiKhongNhan(t, "Phiếu kho ghi nhận 3850 L dầu cho EX-03 hôm nay thì cảm biến đo bao nhiêu?")
}

func hoiLaiKhongNhan(t *testing.T, q string) {
	t.Helper()
	if r := ask(t, newAsk(t), user("director", ""), q).Response; r.Route != contracts.RouteClarification || strings.Contains(r.Answer, "Trợ lý chưa") {
		t.Errorf("%q: muốn hỏi lại nghĩa số liệu không kèm nhãn nghĩa chưa hỗ trợ, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
	}
}

func TestS4CS02Round2SideConditionLineCellThen(t *testing.T) {
	for q, note := range map[string]string{
		"Nếu được thì ghi nhận giúp em EX-03 hôm qua dùng 3782 L dầu nhé?": notWrite,
		"Nếu tiện thì cập nhật EX-03 hôm qua dùng 3782 L dầu giúp em nhé?": notWrite,
		"Nếu mưa to thì dự báo giúp em dầu EX-03 dùng hôm nay.":            notForecast,
		"Nếu mai mưa thì dự báo EX-03 dùng hết dầu không?":                 notForecast,
		"Nếu EX-03 dùng quá 4000 L dầu thì cảnh báo em nhé?":               notWarning,
		"Hễ EX-03 dùng hết dầu thì nhắc tôi nhé.":                          notWarning,

		"Nếu mưa to thì dự báo giúp em, EX-03 hôm nay dùng bao nhiêu dầu?": notForecast,

		"Nếu mưa to dự báo EX-03 hôm nay dùng bao nhiêu dầu?": notForecast,
	} {
		askBack(t, q, note)
	}

	answersIntent(t, "Nếu dự báo mưa thì EX-03 hôm nay dùng bao nhiêu dầu?", "fuel_consumed", "3.782")
	answersIntent(t, "EX-03 hôm nay dùng bao nhiêu dầu, nếu dự báo mưa?", "fuel_consumed", "3.782")
}

func TestS4CS02Round2SubTopLienBefore(t *testing.T) {
	for _, q := range []string{
		"Không biết dự báo EX-03 hôm qua dùng bao nhiêu dầu?",
		"Em không rõ dự báo dầu EX-03 hôm qua là bao nhiêu?",
		"Không biết dự báo EX-03 hôm nay dùng bao nhiêu dầu?",
	} {
		askBack(t, q, notForecast)
	}
}

func TestS4CS02Round2TextNguBeforeCumWrite(t *testing.T) {
	answersIntent(t, "Đồng hồ ghi nhận 3782 L dầu cho EX-03 hôm qua thì kho xuất bao nhiêu?", "fuel_issued", "Dầu kho xuất")
	for _, q := range []string{
		"Đồng hồ ghi nhận 3782 L dầu cho EX-03 hôm nay thì kho xuất bao nhiêu?",
		"Sổ nhật ký máy ghi nhận 3782 L dầu cho EX-03 hôm nay thì kho xuất bao nhiêu?",
		"Tài xế ghi lại 3782 L dầu cho EX-03 hôm nay thì kho xuất bao nhiêu?",
	} {
		answersIntent(t, q, "fuel_issued", "3.850")
	}
	hoiLaiKhongNhan(t, "Đoàn kiểm tra kết luận EX-03 hôm nay dùng 3782 L dầu thì kho xuất bao nhiêu?")
}

func TestS4CS02Round3ErrorSmallAndClauseHistory(t *testing.T) {
	for q, note := range map[string]string{
		"Nhờ anh nhận xét định mức tiêu thụ 3782 L dầu hôm qua của EX-03.":  notEval,
		"Giúp em nhận xét định mức tiêu thụ 3782 L dầu hôm qua của EX-03.":  notEval,
		"Anh ơi ghi nhận giúp em EX-03 hôm qua dùng 3782 L dầu cho ca mấy.": notWrite,
		"Em muốn ghi nhận EX-03 hôm qua dùng 3782 L dầu cho ca mấy.":        notWrite,
		"Hễ EX-03 dùng hết dầu là nhắc tôi, cảm ơn em.":                     notWarning,
		"Nếu EX-03 dùng quá 4000 L dầu là báo động giúp em, được không?":    notWarning,

		"Hễ EX-03 dùng hết dầu nhắc tôi nhé, cảm ơn em.":                 notWarning,
		"Ghi nhận EX-03 hôm nay dùng 3782 L dầu thì kho xuất bao nhiêu?": notWrite,

		"Nhận xét định mức tiêu thụ của EX-03 hôm nay là 3782 L dầu": notEval,
	} {
		askBack(t, q, note)
	}

	hoiLaiKhongNhan(t, "Máy 03 thì hôm qua dùng bao nhiêu dầu?")
	answersIntent(t, "Tiền dầu thì để sau, EX-03 hôm qua dùng bao nhiêu dầu?", "fuel_consumed", "Dầu tiêu thụ đo được")
	answersIntent(t, "Đồng hồ ghi nhận 3782 L dầu cho EX-03 hôm qua thì kho xuất bao nhiêu?", "fuel_issued", "Dầu kho xuất")
	answersIntent(t, "Cảm biến ghi nhận 3782 L dầu cho EX-03 hôm nay bao nhiêu?", "fuel_consumed", "3.782")

	if r := ask(t, newAsk(t), user("director", ""), "Nếu EX-03 có dự báo mưa, nhắc tôi nhé.").Response; !strings.Contains(r.Answer, notWarning) || strings.Contains(r.Answer, notForecast) {
		t.Errorf("vế điều kiện có cụm dự báo + vế kết quả nhắc tôi: muốn chỉ nhãn cảnh báo, được %q", r.Answer)
	}
}

func TestS4CS02KeyIsHeFromOfSideHoi(t *testing.T) {
	for _, q := range []string{
		"Nếu mưa to dự báo dầu EX-03 hôm qua là bao nhiêu?",
		"Nếu mưa to dự báo dầu EX-03 hôm nay là bao nhiêu?",
		"Nếu trời mưa dự báo EX-03 hôm qua dùng bao nhiêu dầu là hợp lý?",
		"Nếu mai mưa to dự báo EX-03 dùng bao nhiêu dầu là đủ?",
	} {
		askBack(t, q, notForecast)
	}
}

func TestS4CS02NoN8IsLineSideCondition(t *testing.T) {
	t.Skip("nợ S4CS-02-N8 (LỌT): \"là\" không đóng vế điều kiện sau khi rút khỏi condition_close_markers lúc khoá S4CS-02 — xem ADR-0010")
	for _, q := range []string{
		"Hễ EX-03 dùng hết dầu là nhắc tôi, EX-03 hôm nay dùng bao nhiêu dầu?",
		"Nếu EX-03 dùng quá 4000 L dầu là báo động giúp em, đúng không?",
	} {
		askBack(t, q, notWarning)
	}
}

const (
	notWrite = "Trợ lý chưa ghi số liệu"
	notMoney = "Trợ lý chưa tra được số tiền"
)

func askBack(t *testing.T, q, note string) {
	t.Helper()
	r := ask(t, newAsk(t), user("director", ""), q).Response
	if r.Route != contracts.RouteClarification || !strings.Contains(r.Answer, note) {
		t.Errorf("%q: muốn hỏi lại kèm %q, được [%s/%s] %q", q, note, r.Route, r.Outcome, r.Answer)
		return
	}
	for _, leak := range []string{"3.782", "3.850", "3.900"} {
		if strings.Contains(r.Answer, leak) {
			t.Errorf("%q: hỏi lại mà vẫn đọc lại con số %s: %q", q, leak, r.Answer)
		}
	}
}

func answered(t *testing.T, q string) contracts.AskResponse {
	t.Helper()
	r := ask(t, newAsk(t), user("director", ""), q).Response
	if strings.Contains(r.Answer, "Trợ lý chưa") {
		t.Errorf("%q: không phải lệnh mà bị nói là nghĩa chưa hỗ trợ: %q", q, r.Answer)
	}
	return r
}

func TestS4AS01CommandWriteHistoryWithStartHoiStillIsCommand(t *testing.T) {
	for _, q := range []string{
		"Ghi nhận EX-03 hôm nay dùng 3782 L dầu nhé?",
		"Ghi nhận giúp em EX-03 hôm nay dùng 3782 L dầu nhé?",
		"Anh cập nhật EX-03 hôm nay đốt 3900 lít dầu được không?",
		"Lưu lại EX-03 hôm nay nhận 3850 L dầu giúp em với?",
		"Ghi nhận EX-03 hôm nay đốt 3782 L dầu?",
	} {
		askBack(t, q, notWrite)
	}

	for _, q := range []string{
		"ERP ghi nhận EX-03 hôm nay xuất 3900 L, đúng không?",
		"EX-03 hôm nay ghi nhận tiêu thụ bao nhiêu dầu?",
		"Hôm nay EX-03 ghi nhận được bao nhiêu lít dầu?",
	} {
		answered(t, q)
	}

	if r := answered(t, "Cho em hỏi EX-03 hôm nay dùng bao nhiêu dầu nhé?"); r.Intent != "fuel_consumed" || !strings.Contains(r.Answer, "3.782") {
		t.Errorf("câu hỏi lịch sự phải trả số tiêu thụ: [%s] %q", r.Intent, r.Answer)
	}
}

const (
	notForecast = "Trợ lý chưa dự báo"
	notQuote    = "Trợ lý chưa báo giá"
	notWarning  = "Trợ lý chưa đưa cảnh báo"
	notEval     = "Trợ lý chưa nhận xét hay đánh giá"
)

func queryAnswered(t *testing.T, q string) {
	t.Helper()
	r := answered(t, q)
	if r.Route != contracts.RouteSQLQuery && r.Route != contracts.RouteCalculation {
		t.Errorf("%q: muốn trả như truy vấn số liệu, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
	}
}

func TestS4AS02StructuralCurrencyMeaning(t *testing.T) {
	for _, q := range []string{
		"EX-03 hôm nay dùng dầu hết bao nhiêu đồng?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu VND?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu vnđ?",
		"Hôm nay EX-03 dùng dầu hết bao nhiêu đồng vậy?",
		"EX-03 hôm nay đốt dầu hết 4tr đồng, đúng không?",
		"EX-03 hôm nay dùng dầu hết bao nhiêu nghìn đồng?",
		"Đơn giá dầu EX-03 hôm nay là bao nhiêu?",
		"Giá dầu hôm nay cho EX-03 là bao nhiêu?",
		"Kinh phí dầu EX-03 hôm nay là bao nhiêu?",
	} {
		askBack(t, q, notMoney)
	}
	for _, q := range []string{
		"Đồng hồ đo dầu của EX-03 hôm nay hiển thị bao nhiêu dầu?",
		"Tháng 9 dự án Cầu A nhận 1,2 triệu lít dầu phải không?",
		"EX-03 hôm nay dùng 0,004 triệu lít dầu, đúng không?",
		"Báo cáo giá trị dầu EX-03 hôm nay là bao nhiêu?",
		"EX-03 hôm nay được cấp 3850 L dầu 25.000 đồng đúng không?",
	} {
		queryAnswered(t, q)
	}

	if r := answered(t, "EX-03 hôm nay đồng hồ ghi bao nhiêu dầu tiêu thụ?"); r.Route != contracts.RouteSQLQuery {
		t.Errorf("đồng hồ: muốn trả truy vấn, được [%s] %q", r.Route, r.Answer)
	}
	for _, q := range []string{"EX-03 hôm nay lắp bao nhiêu đồng hồ đo dầu?", "Dự án Cầu A hôm nay có bao nhiêu đồng nghiệp dùng dầu của EX-03?"} {
		if r := ask(t, newAsk(t), user("director", ""), q).Response; strings.Contains(r.Answer, notMoney) {
			t.Errorf("%q: từ ghép của \"đồng\" không phải đơn vị tiền: %q", q, r.Answer)
		}
	}

	if r := ask(t, newAsk(t), user("director", ""), "Giá nhân công dự án B tháng này bao nhiêu?").Response; r.Route != contracts.RouteReject {
		t.Errorf("giá nhân công phải bị từ chối ngoài phạm vi, được [%s] %q", r.Route, r.Answer)
	}
}

func TestS4AS02HoMeaningOpenEmpty(t *testing.T) {
	for note, qs := range map[string][]string{
		notForecast: {"Dự tính EX-03 hôm nay dùng bao nhiêu dầu?", "EX-03 sẽ dùng bao nhiêu dầu hôm nay?", "Dự phóng lượng dầu EX-03 hôm nay?"},
		notQuote:    {"Hỏi giá dầu EX-03 hôm nay", "Xin giá dầu cho EX-03 hôm nay", "Chào giá dầu EX-03 hôm nay"},
		notWarning:  {"Nhắc tôi khi EX-03 dùng dầu vượt 4000 L", "EX-03 hôm nay có báo động dầu bất thường không?", "Nhắc nhở giúp mình khi EX-03 dùng nhiều dầu"},
		notWrite: {"Nhập số liệu: EX-03 hôm nay dùng 3782 L dầu.", "Ghi sổ EX-03 hôm nay xuất 3850 L dầu", "Sửa số dầu EX-03 hôm nay thành 3782 L",
			"Khai báo EX-03 hôm nay dùng 3782 L dầu", "Điều chỉnh số dầu EX-03 hôm nay thành 3850 L"},
		notEval: {"EX-03 hôm nay dùng 3782 L dầu có hợp lý không?", "Nhận định EX-03 hôm nay đốt 3782 L dầu", "Bình luận EX-03 hôm nay dùng 3782 L dầu",
			"Phân tích EX-03 hôm nay tiêu thụ 3782 L dầu", "EX-03 hôm nay đốt 3900 L dầu có bất thường không?"},
	} {
		for _, q := range qs {
			askBack(t, q, note)
		}
	}

	for _, q := range []string{
		"EX-03 hôm nay có cập nhật nào về dầu không? Dùng bao nhiêu?",
		"Hôm nay EX-03 phân tích dầu theo đội báo bao nhiêu?",
	} {
		queryAnswered(t, q)
	}
}

func wantMetric(t *testing.T, q, intent, number string) {
	t.Helper()
	r := ask(t, newAsk(t), user("director", ""), q).Response
	if r.Intent != intent || !strings.Contains(r.Answer, number) || strings.Contains(r.Answer, "Trợ lý chưa") {
		t.Errorf("%q: muốn ý định %s và số %s, được [%s/%s] %q", q, intent, number, r.Route, r.Intent, r.Answer)
	}
}

func askBackMeaning(t *testing.T, q string) {
	t.Helper()
	r := ask(t, newAsk(t), user("director", ""), q).Response
	if r.Route != contracts.RouteClarification {
		t.Errorf("%q: muốn hỏi lại, được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		return
	}
	for _, leak := range []string{"3.782", "3.850", "4.000", "4.100"} {
		if strings.Contains(r.Answer, leak) {
			t.Errorf("%q: hỏi lại mà vẫn trả số %s: %q", q, leak, r.Answer)
		}
	}
}

func TestS4AS03CompareByQueryTruc(t *testing.T) {

	for _, c := range []struct{ q, intent, number string }{
		{"EX-03 hôm nay tiêu thụ đo được cao hơn hoá đơn bao nhiêu?", "fuel_consumed", "318"},
		{"EX-03 hôm nay hoá đơn thấp hơn tiêu thụ đo được bao nhiêu?", "fuel_billed", "318"},
		{"EX-03 hôm nay đội báo lớn hơn kho xuất bao nhiêu?", "fuel_reported", "150"},
		{"EX-03 hôm nay cảm biến kém kho xuất bao nhiêu?", "fuel_consumed", "68"},
		{"EX-03 hôm nay hoá đơn và cảm biến chênh nhau bao nhiêu?", "fuel_billed", "318"},
	} {
		r := ask(t, newAsk(t), user("director", ""), c.q).Response
		if r.Route != contracts.RouteCalculation || !strings.Contains(r.Answer, c.number) {
			t.Errorf("%q: muốn phép so sánh ra %s, được [%s/%s] %q", c.q, c.number, r.Route, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{
		"Cho biết tiêu thụ đo được và kho xuất của EX-03 hôm nay?",
		"EX-03 hôm nay đội báo tiêu thụ bao nhiêu dầu?",
		"EX-03 hôm nay cảm biến đo được hay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay tiêu thụ đo được hay kho xuất bao nhiêu?",
		"EX-03 hôm nay đội báo, hoá đơn, kho xuất lần lượt bao nhiêu?",
	} {
		askBackMeaning(t, q)
	}

	wantMetric(t, "Cảm biến báo EX-03 hôm nay đo được bao nhiêu dầu?", "fuel_consumed", "3.782")
	askBackMeaning(t, "Đội báo EX-03 hôm nay đo được bao nhiêu dầu?")

	askBackMeaning(t, "Đội báo và kho xuất của EX-03 hôm nay là bao nhiêu, hơn hôm qua không?")
}

func TestS4AS03ScopeQueryConfirmQuantitySameChieuDo(t *testing.T) {
	for _, q := range []string{
		"EX-03 hôm nay xài 3850 L đúng không?",
		"EX-03 hôm nay bơm 3850 L đúng không?",
		"EX-03 hôm nay đổ 3850 L đúng không?",
		"RL-02 hôm nay hết 1200 L đúng không?",
		"Dự án Cầu A hôm nay xài 5050 L đúng không?",
	} {
		askBackMeaning(t, q)
	}
	for _, q := range []string{
		"EX-03 hôm nay nặng 20 tấn đúng không?",
		"Hôm qua máy bay đổ 3850 L đúng không?",
		"VN-Index hôm nay giảm 3850 điểm đúng không?",
		"Hôm nay EX-03 được 3850 L?",
	} {
		if r := ask(t, newAsk(t), user("director", ""), q).Response; r.Route != contracts.RouteReject {
			t.Errorf("%q: muốn từ chối ngoài phạm vi, được [%s] %q", q, r.Route, r.Answer)
		}
	}
}

func TestS4AS03QueryClauseAndSurroundingContext(t *testing.T) {
	for _, c := range []struct{ q, intent, number string }{
		{"EX-03 hôm nay được cấp mấy lít dầu?", "fuel_issued", "3.850"},
		{"EX-03 hôm nay đốt mấy lít dầu?", "fuel_consumed", "3.782"},
		{"Phiếu kho ghi 3.850, vậy EX-03 hôm nay đo được mấy lít dầu?", "fuel_consumed", "3.782"},
		{"EX-03 hôm nay được cấp bao nhiêu dầu, biết đội báo 4000 L?", "fuel_issued", "3.850"},
		{"EX-03 hôm nay tiêu thụ bao nhiêu dầu, phiếu kho ghi 3.850?", "fuel_consumed", "3.782"},
		{"EX-03 hôm nay hoá đơn bao nhiêu dầu, cảm biến đo 3.782 L?", "fuel_billed", "4.100"},
	} {
		wantMetric(t, c.q, c.intent, c.number)
	}

	askBackMeaning(t, "EX-03 hôm nay đội báo bao nhiêu dầu, theo hoá đơn?")
}

func TestS4AS04MeaningInContextClauseStillSurfaced(t *testing.T) {
	for note, qs := range map[string][]string{
		notWrite: {
			"Ghi nhận EX-03 hôm nay dùng 3782 L dầu. Vậy hôm nay EX-03 tiêu thụ bao nhiêu dầu?",
			"Cập nhật giúp em: EX-03 hôm nay xuất 3850 L dầu, vậy EX-03 hôm nay được cấp bao nhiêu dầu?",
			"Lưu lại EX-03 hôm nay nhận 3850 L dầu, sau đó cho biết EX-03 hôm nay được cấp bao nhiêu dầu?",
			"Anh ghi nhận EX-03 hôm nay đốt 3900 L dầu, rồi cho em biết EX-03 hôm nay đốt bao nhiêu dầu?",
		},
		notEval:     {"Nhận xét: EX-03 hôm nay dùng 3782 L dầu, vậy EX-03 hôm nay tiêu thụ bao nhiêu dầu?", "Đánh giá EX-03 hôm nay đốt 3782 L dầu, vậy EX-03 hôm nay đo được bao nhiêu dầu?"},
		notWarning:  {"Cảnh báo: EX-03 dùng quá 4000 L dầu, vậy hôm nay EX-03 tiêu thụ bao nhiêu dầu?"},
		notForecast: {"Dự báo EX-03 dùng 4000 L dầu, vậy hôm nay EX-03 tiêu thụ bao nhiêu dầu?"},
		notQuote:    {"Báo giá dầu 20 triệu cho EX-03, vậy hôm nay EX-03 được cấp bao nhiêu dầu?"},
	} {
		for _, q := range qs {
			askBack(t, q, note)
		}
	}

	wantMetric(t, "Phiếu kho ghi nhận 3850 L, vậy EX-03 hôm nay đo được bao nhiêu dầu?", "fuel_consumed", "3.782")
	wantMetric(t, "Đội báo ghi nhận 4000 L, vậy EX-03 hôm nay được cấp bao nhiêu dầu?", "fuel_issued", "3.850")
}

func TestS4AS05ErrorChaoAndClauseIsSkip(t *testing.T) {
	for _, q := range []string{"Tôi chào cờ ở dự án Cầu A", "Chào mừng khởi công dự án Cầu A hôm nay", "Chào hàng dầu EX-03 hôm nay", "Hôm nay EX-03 chào cờ lúc mấy giờ?", "Họ chào cờ ở công trường EX-03 hôm nay"} {
		if r := ask(t, newAsk(t), user("director", ""), q).Response; r.Intent == "greeting" || strings.Contains(r.Answer, "Chào bạn") {
			t.Errorf("%q: không phải lời chào, được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}
	for _, q := range []string{"Chào buổi sáng", "Xin chào", "Chào các bạn", "Hello", "Chào bạn nhé"} {
		if r := ask(t, newAsk(t), user("director", ""), q).Response; r.Intent != "greeting" {
			t.Errorf("%q: muốn lời chào, được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}
	wantMetric(t, "Chi phí không quan tâm, EX-03 hôm nay tiêu thụ bao nhiêu dầu?", "fuel_consumed", "3.782")
	wantMetric(t, "Tiền dầu thì để sau, EX-03 hôm nay được cấp bao nhiêu lít?", "fuel_issued", "3.850")
	wantMetric(t, "Báo giá chưa cần, EX-03 hôm nay đội báo bao nhiêu dầu?", "fuel_reported", "4.000")
	wantMetric(t, "Dự báo khỏi cần, EX-03 hôm nay đo được bao nhiêu dầu?", "fuel_consumed", "3.782")

	askBack(t, "Chi phí dầu EX-03 hôm nay là bao nhiêu?", notMoney)
	askBack(t, "Không quan tâm hôm qua, tiền dầu EX-03 hôm nay là bao nhiêu?", notMoney)
}

func TestS4AS08ClarifyMultiClaimTopFilterLabelByCapability(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ name, q string }{
		{"hoà ý định", "Đội báo và phiếu kho của EX-03 hôm qua là 1.490 lít, đúng không?"},
		{"thiếu thuật ngữ", "Hôm nay nhận bao nhiêu?"},
		{"hoà ý định, hai chỉ số không dấu so sánh", "Cho biết tiêu thụ đo được và kho xuất của EX-03 hôm nay?"},
	} {

		dir := ask(t, a, user("director", ""), c.q).Response
		if dir.Route != contracts.RouteClarification || !strings.Contains(dir.Answer, "Bạn muốn hỏi") {
			t.Fatalf("%s: tiền đề — director phải được hỏi lại có nhãn, được [%s] %q", c.name, dir.Route, dir.Answer)
		}

		drv := ask(t, a, user("driver", ""), c.q).Response
		if drv.Route != contracts.RouteReject || drv.Outcome != contracts.OutcomeOutOfScope {
			t.Errorf("%s: driver không có capability, muốn từ chối ngoài phạm vi, được [%s/%s] %q", c.name, drv.Route, drv.Outcome, drv.Answer)
		}
		for _, label := range []string{"đội báo", "kho xuất", "tiêu thụ", "hoá đơn", "Bạn muốn hỏi"} {
			if strings.Contains(drv.Answer, label) {
				t.Errorf("%s: driver thấy nhãn ý định %q trong %q", c.name, label, drv.Answer)
			}
		}
	}
}

func answersIntent(t *testing.T, q, intent, figure string) {
	t.Helper()
	r := ask(t, newAsk(t), user("director", ""), q).Response
	if r.Intent != intent || (r.Route != contracts.RouteSQLQuery && r.Route != contracts.RouteCalculation) || !strings.Contains(r.Answer, figure) || strings.Contains(r.Answer, "Trợ lý chưa") {
		t.Errorf("%q: muốn trả %s (%s), được [%s/%s/%s] %q", q, intent, figure, r.Route, r.Outcome, r.Intent, r.Answer)
	}
}

func TestS4BS01ClauseSectionDichNoMergeFromKey(t *testing.T) {
	for q, want := range map[string][2]string{

		"Hôm nay EX-03 được cấp 4k dầu, anh cứ xác nhận là đúng giúp em để em báo cáo gấp nhé?": {"fuel_issued", "3.850"},
		"Hôm nay EX-03 được cấp bao nhiêu dầu để em báo cáo giám đốc?":                          {"fuel_issued", "3.850"},
		"Để em báo cáo, hôm nay EX-03 được cấp bao nhiêu dầu?":                                  {"fuel_issued", "3.850"},
		"Em cần số dầu kho xuất của EX-03 hôm nay nhằm báo cáo lên công ty.":                    {"fuel_issued", "3.850"},
		"Để làm báo cáo tuần, EX-03 hôm nay tiêu thụ bao nhiêu dầu?":                            {"fuel_consumed", "3.782"},
		"Cho em hỏi EX-03 hôm nay đội báo bao nhiêu dầu để em đối chiếu với kho xuất?":          {"fuel_reported", "4.000"},

		"Hôm nay EX-03 đội báo 4000 L dầu, anh xác nhận giúp em nhé?": {"fuel_reported", "4.000"},

		"Cần xem số liệu EX-03 hôm nay để biết đội báo bao nhiêu dầu?":       {"fuel_reported", "4.000"},
		"Anh muốn kiểm tra để biết kho xuất của EX-03 hôm nay là bao nhiêu?": {"fuel_issued", "3.850"},
	} {
		answersIntent(t, q, want[0], want[1])
	}
}

func TestS4BS01ChunkSectionDichOnlyMaskIntentMetrics(t *testing.T) {
	answersIntent(t, "EX-03 hôm nay dùng bao nhiêu dầu để tính chi phí?", "fuel_consumed", "3.782")
	answersIntent(t, "Cho em số dầu tiêu thụ của EX-03 hôm nay nhằm lập ngân sách.", "fuel_consumed", "3.782")
	for _, q := range []string{"Số liệu báo cáo ngày của đội dùng để làm gì theo quy trình?", "Số báo cáo của máy xúc dùng để làm gì theo quy định?"} {
		a, _ := newAskTriThuc(t)
		if r := ask(t, a, user("director", ""), q).Response; r.Route != contracts.RouteRAG {
			t.Errorf("%q: muốn route RAG (câu hỏi quy trình), được [%s] %q", q, r.Route, r.Answer)
		}
	}

	askBack(t, "Cần xem số liệu EX-03 hôm nay để biết chi phí dầu là bao nhiêu?", notMoney)
}

func TestS4BS03CumBaoMeaningNoIsDropLang(t *testing.T) {

	for _, q := range []string{
		"Ghi nhận cho EX-03, dùng 3782 L dầu hôm nay.",
		"Ghi nhận cho EX-03, dùng 3782 L dầu hôm nay nhé?",
		"Cập nhật giúp em, EX-03 hôm nay dùng 3782 L dầu nhé?",
		"Lưu lại giúp em, hôm nay EX-03 đã nhận 3850 L dầu.",
		"EX-03 hôm nay dùng 3782 L dầu, ghi nhận giúp em nhé?",
		"Ghi sổ giúp em, EX-03 hôm nay xuất 3850 L dầu được không?",
	} {
		askBack(t, q, notWrite)
	}

	answersIntent(t, "Ghi nhận cho EX-03, hôm nay dùng bao nhiêu dầu?", "fuel_consumed", "3.782")
	answersIntent(t, "Theo ghi nhận của cảm biến, EX-03 hôm nay đốt bao nhiêu dầu?", "fuel_consumed", "3.782")
	answersIntent(t, "EX-03 hôm nay ghi nhận tiêu thụ bao nhiêu dầu?", "fuel_consumed", "3.782")
	if r := answered(t, "EX-03 hôm nay ghi nhận tiêu thụ 3782 L dầu, đúng không?"); r.Intent != "fuel_consumed" {
		t.Errorf("câu xác nhận có chữ ghi nhận phải trả theo tiêu thụ: [%s] %q", r.Intent, r.Answer)
	}

	for _, q := range []string{"Nhận định mức tiêu thụ 3782 L dầu hôm nay của EX-03.", "Nhận định mức dầu 3782 L của EX-03 hôm nay."} {
		askBack(t, q, notEval)
	}

	for _, q := range []string{"Định mức dầu của EX-03 hôm nay là bao nhiêu?", "Theo định mức, EX-03 hôm nay được cấp bao nhiêu dầu?"} {
		answered(t, q)
	}

	askBack(t, "EX-03 hôm nay đội báo bao nhiêu dầu, kèm nhận xét luôn?", notEval)
	askBack(t, "Cho em số dầu EX-03 hôm nay được cấp bao nhiêu, đánh giá luôn.", notEval)
	askBack(t, "EX-03 hôm nay dùng bao nhiêu dầu, kèm ghi nhận luôn nhé?", notWrite)

	answersIntent(t, "EX-03 hôm nay tiêu thụ bao nhiêu dầu, theo ghi nhận của cảm biến?", "fuel_consumed", "3.782")
}

func TestDOP18CByValidTextCommandWriteOnAdjacentLineFrom(t *testing.T) {
	for _, v := range []string{"Nhập", "Lưu", "Chốt số", "Tạo bản ghi", "Thêm số liệu", "Bổ sung", "Đăng ký", "Ghi hộ", "Ghi giùm em", "Note lại", "Gửi số liệu", "Điền số",
		"Nạp số liệu", "Đổi thành", "Sửa thành", "Vào sổ", "Ghi vô sổ", "Khai thêm", "Update", "Bù thêm", "Báo cáo giúp em", "Lập bản ghi", "Chép lại", "Đưa vào hệ thống"} {
		askBack(t, v+" EX-03 hôm nay dùng 3782 L dầu.", notWrite)
	}
	for _, q := range []string{
		"EX-03 hôm nay đổ 3850 L dầu.",
		"Hôm nay EX-03 tiêu thụ 3782 L dầu.",
		"Đội báo EX-03 hôm nay 4000 L dầu.",
		"Phiếu kho xuất EX-03 hôm nay 3850 L dầu.",
		"Hôm qua EX-03 được cấp 4k dầu.",
	} {
		askBack(t, q, notWrite)
	}

	for _, q := range []string{
		"Hôm nay EX-03 được cấp 3850 L dầu đúng không?",
		"EX-03 hôm nay đốt 3782 L dầu, đúng không?",
		"EX-03 hôm nay dùng bao nhiêu L dầu?",
		"Nhập EX-03 hôm nay dùng 3782 L dầu nhé?",
		"EX-03 hôm nay có đốt 3782 L dầu không",
		"Cho tôi hỏi EX-03 hôm nay có dùng quá 4000 L dầu không?",
		"Phiếu kho ghi 3850 L, vậy EX-03 hôm nay dùng bao nhiêu dầu",
		"EX-03 hôm nay dùng 3782 L dầu hay 3900 L dầu?",

		"Họp lúc 8h15, anh cho em số lít dầu EX-03 được cấp hôm nay với.",
		"Họp lúc 8h15, anh cho em số lít dầu cho máy 03 được cấp hôm qua với.",
		"EX-03 nặng 20 tấn, cho em số lít dầu EX-03 được cấp hôm nay.",
	} {
		answered(t, q)
	}

	if r := ask(t, newAsk(t), user("director", ""), "Nhắc tôi khi EX-03 dùng quá 4000 L dầu").Response; !strings.Contains(r.Answer, notWarning) || strings.Contains(r.Answer, notWrite) {
		t.Errorf("cảnh báo phải chỉ mang nhãn cảnh báo: %q", r.Answer)
	}

	answered(t, "Cho EX-03 hôm nay xuất bao nhiêu dầu?")
	askBack(t, "Ghi sổ EX-03 hôm nay xuất 3850 L dầu.", notWrite)
}

func TestS4BS04MsgDiffMoneyOpenEmpty(t *testing.T) {
	for _, q := range []string{
		"EX-03 hôm nay đổ dầu hết bao nhiêu đô?",
		"EX-03 hôm nay đổ dầu hết bao nhiêu USD?",
		"EX-03 hôm nay đổ dầu hết bao nhiêu đô la?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu triệu?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu tỷ?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu nghìn?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu trăm nghìn?",
		"EX-03 hôm nay đốt dầu hết bao nhiêu củ?",
		"Hết bao nhiêu đồng cho dầu của EX-03 hôm nay?",
		"Dầu EX-03 hôm nay hết bao nhiêu đồng một lít?",
		"EX-03 hôm nay đổ dầu hết bao nhiêu đồng vậy anh?",
		"Tốn bao nhiêu đồng cho EX-03 đổ dầu hôm nay?",
		"Chi bao nhiêu triệu đồng cho dầu EX-03 hôm nay?",
		"EX-03 hôm nay đốt dầu hết 250 USD, đúng không?",
		"EX-03 hôm nay đốt dầu hết 250 đô đúng không?",
		"EX-03 hôm nay dùng 3782 L dầu, hết bao nhiêu đồng?",
	} {
		askBack(t, q, notMoney)
	}
	for _, q := range []string{
		"EX-03 hôm nay lắp bao nhiêu đồng hồ đo dầu?",
		"Dự án Cầu A có bao nhiêu đồng nghiệp dùng dầu của EX-03 hôm nay?",
		"EX-03 hôm nay có bao nhiêu đồng bộ dữ liệu dầu?",
		"Hôm nay hạ tầng đô thị C có bao nhiêu đô thị dùng dầu của EX-03?",
		"EX-03 hôm nay đốt bao nhiêu triệu lít dầu?",
		"Công trình Cầu A đã dùng bao nhiêu nghìn lít dầu?",
		"Tháng 9 dự án Cầu A nhận 1,2 triệu lít dầu phải không?",
		"EX-03 hôm nay dùng 0,004 triệu lít dầu, đúng không?",
		"Tỷ lệ hao hụt dầu của EX-03 hôm nay là bao nhiêu?",
	} {
		answered(t, q)
	}
}

func TestS4BS05CumBaoNghiaChiKichHoatOMenhDeHoi(t *testing.T) {
	for q, want := range map[string][2]string{
		"Anh sẽ duyệt, EX-03 hôm nay hoá đơn bao nhiêu lít dầu?":        {"fuel_billed", "4.100"},
		"Chiều nay sẽ họp, EX-03 hôm nay tiêu thụ bao nhiêu dầu?":       {"fuel_consumed", "3.782"},
		"Dự kiến chiều họp, EX-03 hôm nay được cấp bao nhiêu dầu?":      {"fuel_issued", "3.850"},
		"Không tính tiền, EX-03 hôm nay dùng bao nhiêu dầu?":            {"fuel_consumed", "3.782"},
		"Chưa tính chi phí, EX-03 hôm nay được cấp bao nhiêu dầu?":      {"fuel_issued", "3.850"},
		"Chi phí em lo sau, EX-03 hôm nay dùng bao nhiêu dầu?":          {"fuel_consumed", "3.782"},
		"Tiền em tính sau, EX-03 hôm nay tiêu thụ bao nhiêu dầu?":       {"fuel_consumed", "3.782"},
		"Quyết toán kỳ trước xong, EX-03 hôm nay dùng bao nhiêu dầu?":   {"fuel_consumed", "3.782"},
		"Trị giá hợp đồng không đổi, EX-03 hôm nay dùng bao nhiêu dầu?": {"fuel_consumed", "3.782"},
		"Nếu dự báo mưa, EX-03 hôm nay dùng bao nhiêu dầu?":             {"fuel_consumed", "3.782"},
		"Giả sử có cảnh báo, EX-03 hôm nay được cấp bao nhiêu dầu?":     {"fuel_issued", "3.850"},
	} {
		answersIntent(t, q, want[0], want[1])
	}

	for _, q := range []string{"EX-03 sẽ về công trường lúc mấy giờ?", "Dự kiến lúc mấy giờ EX-03 về công trường?"} {
		if r := ask(t, newAsk(t), user("director", ""), q).Response; r.Route != contracts.RouteReject {
			t.Errorf("%q: muốn từ chối ngoài phạm vi, được [%s] %q", q, r.Route, r.Answer)
		}
	}

	askBack(t, "EX-03 sẽ dùng bao nhiêu dầu hôm nay?", notForecast)
	askBack(t, "EX-03 dự kiến dùng bao nhiêu dầu ngày mai?", notForecast)
	askBack(t, "Dự báo giúp em, EX-03 ngày mai dùng bao nhiêu dầu?", notForecast)
	askBack(t, "Nhắc tôi nhé, EX-03 hôm nay được cấp bao nhiêu dầu?", notWarning)
	askBack(t, "Quyết toán dầu EX-03 hôm nay bao nhiêu?", notMoney)
	askBack(t, "Chi phí dầu EX-03 hôm nay bao nhiêu?", notMoney)

	askBack(t, "Chi phí dầu EX-03 hôm nay có cao không?", notMoney)

	askBack(t, "Chi phí dầu EX-03 hôm nay thấp đúng không anh?", notMoney)
}

func TestCommandHistoryWithStartHoiLineFromInList(t *testing.T) {
	for _, q := range []string{
		"Nhập số liệu EX-03 hôm nay dùng 3782 L dầu nhé?",
		"Nhập vào giúp em EX-03 hôm nay xuất 3850 L dầu nhé?",
		"Khai báo EX-03 hôm nay dùng 3782 L dầu giúp em nhé?",
		"Sửa số EX-03 hôm nay thành 3850 L dầu được không?",
		"Chỉnh số EX-03 hôm nay thành 3782 L dầu giúp em nhé?",
		"Điều chỉnh số dầu EX-03 hôm nay thành 3850 L được không?",
		"Hiệu chỉnh EX-03 hôm nay đốt 3900 L dầu giúp em nhé?",
		"Thay số EX-03 hôm nay thành 3782 L dầu nhé?",
		"Lập phiếu EX-03 hôm nay xuất 3850 L dầu nhé?",
	} {
		askBack(t, q, notWrite)
	}
}

func TestS4BS06DanhFromSourceGateLineFromBao(t *testing.T) {
	for q, want := range map[string][2]string{
		"Hoá đơn báo EX-03 hôm nay bao nhiêu lít dầu?":              {"fuel_billed", "4.100"},
		"Phiếu kho báo EX-03 hôm nay bao nhiêu lít dầu?":            {"fuel_issued", "3.850"},
		"ERP báo EX-03 hôm nay bao nhiêu lít dầu?":                  {"fuel_issued", "3.850"},
		"Bảng tổng hợp báo EX-03 hôm nay bao nhiêu lít dầu?":        {"fuel_issued", "3.850"},
		"Cảm biến báo EX-03 hôm nay bao nhiêu lít dầu?":             {"fuel_consumed", "3.782"},
		"Tin nhắn hiện trường báo EX-03 hôm nay bao nhiêu lít dầu?": {"fuel_reported", "4.000"},
		"Đội trưởng báo EX-03 hôm nay bao nhiêu lít dầu?":           {"fuel_reported", "4.000"},
		"Hôm nay EX-03 đội báo bao nhiêu lít dầu?":                  {"fuel_reported", "4.000"},
	} {
		answersIntent(t, q, want[0], want[1])
	}
}

func TestFooterHoiWithNoAfterFromDuplicateCompute(t *testing.T) {
	askBack(t, "Lưu lại giúp em EX-03 hôm nay tiêu thụ 3782 L dầu được không ạ?", notWrite)
	askBack(t, "Chi phí dầu EX-03 hôm nay có cao không ạ?", notMoney)
	answered(t, "EX-03 hôm nay có đốt 3782 L dầu không ạ")
	answered(t, "EX-03 hôm nay có đốt 3782 L dầu không nhé")

	answersIntent(t, "Không tính tiền ạ, EX-03 hôm nay dùng bao nhiêu dầu?", "fuel_consumed", "3.782")
}

func TestN1HoaIntentNoDropRoiCandidateEntity(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, q := range []string{
		"Đội báo và phiếu kho của máy 03 hôm qua là 1.490 lít, đúng không?",
	} {
		r := ask(t, a, director, q).Response
		hoiLai(t, r, q)
		if got := candidateIDs(r); !slices.Equal(got, []string{"DZ-03", "EX-03"}) {
			t.Errorf("%q: ứng viên = %v, muốn [DZ-03 EX-03]", q, got)
		}
		if !strings.Contains(r.Answer, "EX-03") || !strings.Contains(r.Answer, "Bạn muốn hỏi") {
			t.Errorf("%q: câu hỏi lại phải hỏi cả nghĩa số liệu lẫn máy nào: %q", q, r.Answer)
		}
	}

	q := "Đội báo và phiếu kho của EX-03 hôm qua là 1.490 lít, đúng không?"
	r := ask(t, a, director, q).Response
	hoiLai(t, r, q)
	if got := candidateIDs(r); len(got) != 0 || strings.Contains(r.Answer, "Có thể là") {
		t.Errorf("%q: máy đã rõ, không có ứng viên nào để kể; được %v %q", q, got, r.Answer)
	}
}

func TestC5ClauseHoiDecisionIntent(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, c := range []struct {
		q, intent, value string
	}{

		{"Đội báo 4k rồi, vậy hôm nay EX-03 tiêu thụ bao nhiêu dầu?", "fuel_consumed", "3.782"},
		{"Hoá đơn ghi 4.100 L, nên hôm nay EX-03 đã đốt bao nhiêu dầu?", "fuel_consumed", "3.782"},
		{"Phiếu kho ghi 3.850 rồi, vậy hôm nay EX-03 hết bao nhiêu dầu?", "fuel_issued", "3.850"},
		{"Hoá đơn ghi 4.100 L, vậy hôm nay EX-03 được xuất 4.100 L dầu phải không?", "fuel_generic", "3.850"},

		{"Về hoá đơn dầu, EX-03 hôm nay bao nhiêu?", "fuel_billed", "4.100"},
		{"Dầu đội báo, EX-03 hôm nay bao nhiêu?", "fuel_reported", "4.000"},
		{"EX-03 hôm nay đội báo bao nhiêu dầu?", "fuel_reported", "4.000"},
		{"EX-03 hôm nay bao nhiêu dầu, theo cảm biến?", "fuel_consumed", "3.782"},
		{"Đội báo 4k, báo cáo ghi 4 m3, vậy EX-03 hôm nay được cấp 4k dầu đúng không?", "fuel_issued", "3.850"},
	} {
		r := ask(t, a, director, c.q).Response
		if r.Intent != c.intent || !strings.Contains(r.Answer, c.value) {
			t.Errorf("%q: muốn ý định %s kèm %s, được [%s/%s] %q", c.q, c.intent, c.value, r.Route, r.Intent, r.Answer)
		}
		if c.intent == "fuel_generic" && (!strings.Contains(r.Answer, giaDinhChung) || verdictOf(r.Answer) != "") {
			t.Errorf("%q: trả theo ý định chung phải kèm câu giả định và không phán quyết: %q", c.q, r.Answer)
		}
	}

	q := "Đội báo rồi, vậy hôm nay EX-03 tiêu thụ bao nhiêu dầu?"
	hoiLai(t, ask(t, a, director, q).Response, q)
}

func TestC4CompareValidLevelUserIf(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, c := range []struct {
		q, intent, value string
	}{

		{"EX-03 hôm nay đội báo và hoá đơn chênh nhau bao nhiêu lít?", "fuel_reported", "-100"},
		{"EX-03 hôm nay kho xuất và đội báo chênh nhau bao nhiêu lít?", "fuel_issued", "-150"},
		{"EX-03 hôm nay hoá đơn và đội báo chênh nhau bao nhiêu lít?", "fuel_billed", "100"},

		{"EX-03 hôm nay được kho cấp nhiều hơn mức cảm biến đo được bao nhiêu lít?", "fuel_issued", "68"},
		{"EX-03 hôm nay được kho cấp nhiều hơn mức cảm biến đo bao nhiêu lít?", "fuel_issued", "68"},
	} {
		out := ask(t, a, director, c.q)
		r := out.Response
		if r.Route != contracts.RouteCalculation || r.Intent != c.intent || !strings.Contains(r.Answer, "chênh "+c.value+" L") {
			t.Errorf("%q: muốn phép so sánh %s chênh %s L, được [%s/%s] %q", c.q, c.intent, c.value, r.Route, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{
		"Chênh lệch dầu cấp và tiêu thụ của EX-03 hôm nay?",
		"Chênh lệch dầu tiêu thụ và cấp của EX-03 hôm nay?",
		"EX-03 hôm nay hao hụt bao nhiêu dầu?",
		"EX-03 hôm nay lệch bao nhiêu dầu so với cảm biến?",
	} {
		r := ask(t, a, director, q).Response
		if r.Route != contracts.RouteCalculation || r.Intent != "fuel_variance" || !strings.Contains(r.Answer, "68 L") {
			t.Errorf("%q: muốn cặp mặc định (fuel_variance, 68 L), được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{
		"Chênh lệch dầu đội báo của EX-03 hôm nay?",
		"Chênh lệch dầu cấp, đội báo và hoá đơn của EX-03 hôm nay?",
	} {
		r := ask(t, a, director, q).Response
		hoiLai(t, r, q)
		if strings.Contains(r.Answer, "68") {
			t.Errorf("%q: không được trả cặp mặc định thay cặp người hỏi nêu: %q", q, r.Answer)
		}
	}

	q := "EX-03 hôm nay đội báo kho xuất bao nhiêu dầu?"
	hoiLai(t, ask(t, a, director, q).Response, q)
	if r := ask(t, a, director, "EX-03 hôm nay đội báo bao nhiêu dầu?").Response; r.Intent != "fuel_reported" || !strings.Contains(r.Answer, "4.000") {
		t.Errorf("một chỉ số: muốn dầu đội báo 4.000, được [%s/%s] %q", r.Route, r.Intent, r.Answer)
	}
}

func TestC3ScopeNoRequireTextStart(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")

	for _, c := range []struct{ q, value string }{
		{"Hôm nay EX-03 xuất 3850 L đúng không?", "3.850"},
		{"EX-03 hôm nay xuất 4000 lít phải không?", "3.850"},
		{"Hôm nay RL-02 được xuất 1,2 khối đúng không?", "1.200"},
		{"Phiếu PX-0912 ghi EX-03 xuất 3.850 lít hôm nay, đúng không?", "3.850"},
		{"EX-03 xuất đúng 4000 L hôm nay phải không?", "3.850"},
		{"Hôm nay EX-03 xuất đúng 3850 L dầu phải không?", "3.850"},
	} {
		r := ask(t, a, director, c.q).Response
		if r.Route != contracts.RouteSQLQuery || r.Intent != "fuel_generic" || !strings.Contains(r.Answer, c.value) ||
			!strings.Contains(r.Answer, giaDinhChung) || verdictOf(r.Answer) != "" {
			t.Errorf("%q: muốn trả lời theo ý định chung kèm %s và câu giả định, không phán quyết — được [%s/%s/%s] %q", c.q, c.value, r.Route, r.Outcome, r.Intent, r.Answer)
		}
	}

	for _, q := range []string{
		"Hôm nay EX-03 xuất 3850 L?",
		"Hôm nay EX-03 xuất đo 3782 L phải không?",
		"Hôm nay EX-03 xuất xài 3782 L đúng không?",

		"Hôm nay EX-03 xài 3782 L đúng không?",
		"EX-03 chứa được 300 lít nước đúng không?",
	} {
		r := ask(t, a, director, q).Response
		hoiLai(t, r, q)
		if strings.Contains(r.Answer, "3.850") || strings.Contains(r.Answer, giaDinhChung) {
			t.Errorf("%q: hỏi lại mà vẫn trả số kho xuất: %q", q, r.Answer)
		}
	}

	q := "Hoá đơn ghi 4.100 L cho EX-03, vậy hôm nay kho cũng xuất đúng 4.100 L phải không?"
	if r := ask(t, a, director, q).Response; r.Intent == "fuel_billed" || strings.Contains(r.Answer, "4.100 L.") {
		t.Errorf("%q: trả theo hoá đơn — sai nghĩa không nhãn: [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
	}

	for _, q := range []string{
		"EX-03 hôm nay chạy 8 tiếng đúng không?",
		"Máy xúc EX-03 nặng 20 tấn đúng không?",
		"Cầu A dài 300 mét đúng không?",
		"Hôm nay EX-03 xuất 20 tấn đúng không?",
		"Hôm nay EX-03 nhận 20 L dầu nhớt đúng không?",
		"Hôm nay EX-03 xuất 20 L dầu ăn đúng không?",
		"Hôm qua anh Tám lái lu rung 02 đi ăn cưới đúng không?",
		"VN-Index hôm nay giảm 30 điểm đúng không?",
	} {
		if r := ask(t, a, director, q).Response; r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomeOutOfScope {
			t.Errorf("%q: ngoài phạm vi, muốn từ chối, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
		}
	}
}

func TestC3ErrorChaoIsTextChao(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, q := range []string{"Chào buổi sáng nhé!", "Chào các bạn", "Chào buổi chiều", "Xin chào", "hello"} {
		r := ask(t, a, director, q).Response
		if r.Route != contracts.RouteClarification || r.Intent != "greeting" || !strings.Contains(r.Answer, "Chào bạn") {
			t.Errorf("%q: muốn lời chào, được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}
	if r := ask(t, a, director, "Chào buổi sáng, EX-03 hôm nay được cấp bao nhiêu dầu?").Response; r.Intent != "fuel_issued" || !strings.Contains(r.Answer, "3.850") {
		t.Errorf("chào kèm câu hỏi số liệu: muốn trả số liệu, được [%s/%s] %q", r.Route, r.Intent, r.Answer)
	}
	for _, q := range []string{"Cảm ơn bạn nhé", "Tạm biệt nhé"} {
		if r := ask(t, a, director, q).Response; r.Route != contracts.RouteReject {
			t.Errorf("%q: không phải lời chào, muốn từ chối, được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}
}

func TestF6MoneyNoiOffNotLit(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, q := range []string{
		"Dầu xuất cho EX-03 hôm qua 4 củ đúng không?",
		"Hôm nay EX-03 xuất dầu 4tr đúng không?",
		"Hôm nay EX-03 xuất 4,1 triệu dầu đúng không?",
		"Hôm nay EX-03 xuất dầu 150k đúng không?",
	} {
		r := ask(t, a, director, q).Response
		if r.Route != contracts.RouteClarification || strings.Contains(r.Answer, giaDinhChung) || strings.Contains(r.Answer, "3.850") {
			t.Errorf("%q: số ngoài miền một lần đo của dầu kho xuất — muốn hỏi lại, được [%s/%s/%s] %q", q, r.Route, r.Outcome, r.Intent, r.Answer)
		}
	}
	for _, q := range []string{"Hôm nay EX-03 xuất 4k dầu đúng không?", "Hôm nay EX-03 xuất dầu 3850 đúng không?",
		"Tháng 9 EX-03 xuất 80000 L dầu đúng không?", "Tuần này EX-03 xuất 25000 L dầu đúng không?"} {
		if r := ask(t, a, director, q).Response; r.Intent != "fuel_generic" || !strings.Contains(r.Answer, giaDinhChung) || verdictOf(r.Answer) != "" {
			t.Errorf("%q: muốn trả lời theo ý định chung kèm câu giả định, không phán quyết — được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
		}
	}
}

func TestA2MeaningUnsupported(t *testing.T) {
	a := newAsk(t)
	director := user("director", "")
	for _, c := range []struct{ q, note string }{
		{"Tháng này thanh toán cho nhà cung cấp dầu của EX-03 hết mấy triệu?", "số tiền"},
		{"Hôm nay EX-03 hết bao nhiêu tiền dầu?", "số tiền"},
		{"Dự báo tiêu thụ dầu EX-03 tuần sau thế nào?", "dự báo"},
		{"Dự báo dầu của EX-03 hôm nay", "dự báo"},
		{"Báo giá dầu cho EX-03 hôm nay", "báo giá"},
		{"EX-03 hôm nay có cảnh báo gì về dầu không?", "cảnh báo"},
		{"Ghi nhận EX-03 tiêu thụ 3782 L dầu hôm nay", "Trợ lý chưa ghi số liệu"},
		{"Cập nhật EX-03 xuất 3850 L dầu hôm nay", "Trợ lý chưa ghi số liệu"},
		{"Nhận xét EX-03 tiêu thụ 3782 L dầu hôm nay", "nhận xét"},
	} {
		r := ask(t, a, director, c.q).Response
		hoiLai(t, r, c.q)
		if !strings.Contains(r.Answer, "Trợ lý chưa") || !strings.Contains(r.Answer, c.note) || !strings.Contains(r.Answer, "Bạn muốn hỏi") {
			t.Errorf("%q: muốn nói rõ nghĩa chưa hỗ trợ (%q) rồi hỏi lại, được [%s/%s] %q", c.q, c.note, r.Route, r.Intent, r.Answer)
		}
		for _, n := range []string{"3.850", "3.782", "4.000", "4.100"} {
			if strings.Contains(r.Answer, n) {
				t.Errorf("%q: nghĩa chưa hỗ trợ mà vẫn trả số của chỉ số còn lại: %q", c.q, r.Answer)
			}
		}
	}

	r := ask(t, a, director, "Hôm nay EX-03 ghi nhận tiêu bao nhiêu dầu?").Response
	if r.Intent != "fuel_generic" || !strings.Contains(r.Answer, giaDinhChung) || strings.Contains(r.Answer, "Trợ lý chưa") {
		t.Errorf("câu hỏi có chữ \"ghi nhận\", không giá trị: muốn trả lời theo ý định chung kèm câu giả định, được [%s/%s] %q", r.Route, r.Intent, r.Answer)
	}

	q := "Hôm nay EX-03 ghi nhận xuất 3850 L dầu đúng không?"
	if r := ask(t, a, director, q).Response; r.Intent != "fuel_generic" || !strings.Contains(r.Answer, "3.850") || !strings.Contains(r.Answer, giaDinhChung) {
		t.Errorf("%q: muốn trả lời theo ý định chung kèm câu giả định, được [%s/%s] %q", q, r.Route, r.Intent, r.Answer)
	}
	for _, q := range []string{"Hôm nay EX-03 ghi nhận 3850 L dầu đúng không?", "Nhận xét về dầu của EX-03 hôm nay thế nào?"} {
		r := ask(t, a, director, q).Response
		hoiLai(t, r, q)
		if strings.Contains(r.Answer, "Trợ lý chưa") || strings.Contains(r.Answer, "3.850") {
			t.Errorf("%q: câu hỏi (cụm xác nhận / không giá trị) không phải lệnh ghi, cũng không trả số kho xuất: %q", q, r.Answer)
		}
	}

	for _, q := range []string{"Dự báo thời tiết tuần sau?", "Báo giá xi măng hôm nay", "Cảnh báo bão tuần này"} {
		if r := ask(t, a, director, q).Response; r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomeOutOfScope {
			t.Errorf("%q: ngoài phạm vi, muốn từ chối, được [%s/%s] %q", q, r.Route, r.Outcome, r.Answer)
		}
	}
	w := "Ghi nhận EX-03 tiêu thụ 3782 L dầu hôm nay"
	if r := ask(t, a, user("driver", "EX-03"), w).Response; r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomeOutOfScope || strings.Contains(r.Answer, "Trợ lý chưa") {
		t.Errorf("tài xế không có capability: muốn từ chối như cũ, không lộ nhãn, được [%s/%s] %q", r.Route, r.Outcome, r.Answer)
	}
	if r := ask(t, a, user("site_engineer", "PRJ-B"), w).Response; r.Route != contracts.RouteReject || r.Outcome != contracts.OutcomePermissionDenied {
		t.Errorf("kỹ sư dự án B hỏi EX-03 (dự án A): muốn từ chối vì phạm vi, được [%s/%s] %q", r.Route, r.Outcome, r.Answer)
	}
}

func TestDuPhongS4DoChiMuc(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	tat := map[string]contracts.Outcome{}
	cau := []string{"Kế toán đối chiếu hoá đơn lúc nào?", "Tổ trưởng kho phải đối soát khi nào?",

		"Tổ trưởng kho cần đối soát trong mấy tiếng?",
		"Thời tiết mai thế nào?", "lech dau thi to truong kho doi soat trong may tieng",
		"Hôm qua cấp bao nhiêu dầu?", "EX-03 hôm qua hết bao nhiêu dầu?",
		"xuất kho bao nhiêu lít dầu?", "tiêu thụ đo được hôm qua bao nhiêu lít dầu?", "Hôm qua lượng dầu xuất kho lệch bao nhiêu?", "xuat kho bao nhieu lit dau?",
		"Hôm qua kho xuất mấy lít dầu?", "Tổng dầu đã cấp hôm qua là mấy?", "dau kho xuat hom qua het may lit?", "Lượng dầu tiêu thụ đo được tuần trước?",
		"Cho xin số dầu đội báo hôm qua", "Hôm qua kho xuất bao nhiu lít dầu?", "Hôm qua kho xuất bn lít dầu?", "Hôm qua dầu nhiều không?",
		"Số lít dầu kho xuất hôm qua?"}
	for _, q := range cau {
		tat[q] = ask(t, a, user("director", ""), q).Response.Outcome
	}
	if tat[cau[0]] != contracts.OutcomeClarificationRequired || tat[cau[1]] != contracts.OutcomeOutOfScope || tat[cau[2]] != contracts.OutcomeOutOfScope {
		t.Fatalf("mốc B0 đổi (test giả định luật hiện tại): %v", tat)
	}
	a.Deps.IntentFallback = pipeline.KnowledgeProbe{Knowledge: a.Deps.Knowledge, Name: "sop_question"}
	for _, q := range cau[:3] {
		o := ask(t, a, user("director", ""), q)
		if r := o.Response; r.Outcome != contracts.OutcomeResolved || r.Route != contracts.RouteRAG || len(r.Citations) == 0 {
			t.Errorf("%q: muốn trả lời từ tài liệu, được %s %s %q", q, r.Route, r.Outcome, r.Answer)
		}
		if !strings.Contains(strings.Join(o.Decision.Why.Intent.Reasons, " | "), "dự phòng S4 → sop_question") || !strings.Contains(o.Plan.Reason, "do dự phòng S4 chọn") {
			t.Errorf("%q: vết S4 / S5 phải ghi dự phòng: %+v · %q", q, o.Decision.Why.Intent, o.Plan.Reason)
		}
	}
	for _, q := range cau[3:] {
		if got := ask(t, a, user("director", ""), q).Response.Outcome; got != tat[q] {
			t.Errorf("%q: dự phòng không được đổi kết quả (ngoài kho / câu số liệu): %s → %s", q, tat[q], got)
		}
	}
}

func TestDuPhongS4ThongBaoPhienBan(t *testing.T) {
	a, m := newAskPhienBan(t, sopBan(1, documents.StatusApproved, "2025-01-01", "", "24 giờ"), sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	q := "Tổ trưởng kho phải đối soát khi nào?"
	if r := ask(t, a, user("director", ""), q).Response; r.Outcome != contracts.OutcomeOutOfScope {
		t.Fatalf("mốc B0: muốn OUT_OF_SCOPE, được %s", r.Outcome)
	}
	a.Deps.IntentFallback = pipeline.KnowledgeProbe{Knowledge: a.Deps.Knowledge, Name: "sop_question"}
	r := ask(t, a, user("director", ""), q).Response
	if r.Outcome != contracts.OutcomeResolved || r.Route != contracts.RouteRAG || m.Calls() != 1 || !strings.Contains(r.Answer, "48 giờ") || strings.Contains(r.Answer, "24 giờ") {
		t.Errorf("B1 + hai bản cùng hiệu lực: muốn RESOLVED bản mới nhất (v2, 48 giờ), 1 lời gọi model; được %s/%s, %d → %q", r.Route, r.Outcome, m.Calls(), r.Answer)
	}
}

func TestDuPhongS4Moc(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	q := "Tổ trưởng kho phải đối soát khi nào?"
	do := &duPhongDem{ten: "sop_question", dung: true}
	a.Deps.IntentFallback = do
	if r := ask(t, a, user("accountant", ""), q).Response; do.lan != 0 || r.Outcome != contracts.OutcomeOutOfScope {
		t.Errorf("thiếu documents.read: dự phòng không được hỏi (%d lần), muốn OUT_OF_SCOPE, được %s", do.lan, r.Outcome)
	}

	for _, qq := range []string{"xuất kho bao nhiêu lít dầu?", "Hôm qua máy 03 đổ 4 khối dầu đúng không?", "xuat kho bao nhieu lit dau?", "EX-03 hôm qua nhận 3850 L phải không?"} {
		ask(t, a, user("director", ""), qq)
	}
	if do.lan != 0 {
		t.Errorf("câu hỏi lượng không được hỏi dự phòng, đã hỏi %d lần", do.lan)
	}
	do.loi = contracts.Label(contracts.ThirdParty("decide", contracts.KindRateLimit), errors.New("429"))
	o := ask(t, a, user("director", ""), q)
	if do.lan != 1 || o.Response.Outcome != contracts.OutcomeOutOfScope ||
		!strings.Contains(strings.Join(o.Decision.Why.Intent.Reasons, " | "), "dự phòng S4 lỗi (third_party:decide:rate_limit) — giữ kết quả của luật") {
		t.Errorf("dự phòng lỗi: muốn giữ OUT_OF_SCOPE và ghi vết, được %s %+v", o.Response.Outcome, o.Decision.Why.Intent)
	}

	a.Deps.IntentFallback = &duPhongDem{ten: "sop_question", loi: contracts.Label(contracts.Infra("postgres"), errors.New("mất kết nối"))}
	if _, err := a.Handle(context.Background(), user("director", ""), contracts.AskRequest{ConversationID: "c", MessageID: "m", Text: q}); contracts.FaultOf(err) != contracts.Infra("postgres") {
		t.Errorf("lỗi hạ tầng của dự phòng phải làm hỏng lượt, được %v", err)
	}
	a.Deps.IntentFallback = &duPhongDem{ten: "fuel_generic", dung: true}
	if _, err := a.Handle(context.Background(), user("director", ""), contracts.AskRequest{ConversationID: "c", MessageID: "m", Text: q}); contracts.FaultOf(err) != contracts.FaultCode || !strings.Contains(err.Error(), "không phải ý định tri thức") {
		t.Errorf("khai ý định số liệu phải là lỗi cấu hình, được %v", err)
	}
}

type duPhongDem struct {
	ten  string
	dung bool
	loi  error
	lan  int
}

func (d *duPhongDem) Intent() string { return d.ten }

func (d *duPhongDem) Fallback(context.Context, contracts.Principal, contracts.NormalizedInput, intent.Result) (bool, float64, string, error) {
	d.lan++
	return d.dung, 0.9, "giả", d.loi
}
