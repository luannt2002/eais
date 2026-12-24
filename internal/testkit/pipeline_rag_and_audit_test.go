package testkit_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
)

func sopBan(v int, status, from, to, han string) documents.Document {
	return documents.Document{ID: "SOP-FUEL-01", Tenant: "abc-infra", Title: "Quy trình xử lý chênh lệch nhiên liệu",
		ACL: []string{"director", "site_engineer"}, Version: v, Status: status, EffectiveFrom: from, EffectiveTo: to,
		Body: "1. Khi lượng xuất kho và lượng tiêu thụ đo được lệch quá dung sai, tổ trưởng kho lập biên bản đối soát trong vòng " + han + ".\n" +
			"2. Kế toán chỉ đối chiếu hoá đơn sau khi biên bản đối soát được ký."}
}

func newAskPhienBan(t *testing.T, docs ...documents.Document) (*pipeline.Ask, *models.Extractive) {
	t.Helper()
	a, m := newAsk(t), &models.Extractive{}
	ix := documents.NewCorpusIndex("abc-infra", docs)
	ix.Now = func() time.Time { return time.Date(2026, 10, 20, 10, 0, 0, 0, time.FixedZone("ICT", 7*3600)) }
	a.Deps.Knowledge, a.Deps.Model = ix, m
	return a, m
}

const cauQuyTrinh = "Quy trình xử lý chênh lệch nhiên liệu là gì?"
const cauGhep = "EX-03 hôm nay được cấp bao nhiêu dầu, và theo quy trình thì khi lệch phải làm gì?"

func TestRAGPhienBanTraBanHieuLuc(t *testing.T) {
	a, m := newAskPhienBan(t, sopBan(1, documents.StatusApproved, "2025-01-01", "2026-03-01", "24 giờ"), sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	r := ask(t, a, user("director", ""), cauQuyTrinh).Response
	if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "48 giờ") || strings.Contains(r.Answer, "24 giờ") || m.Calls() != 1 {
		t.Errorf("muốn trích v2 (48 giờ), được %s → %q (model %d)", r.Outcome, r.Answer, m.Calls())
	}
	if len(r.Citations) == 0 || r.Citations[0].Source.DocumentVersion != 2 {
		t.Errorf("trích dẫn phải mang bản 2: %+v", r.Citations)
	}
}

func TestRAGVersionConflict(t *testing.T) {
	a, m := newAskPhienBan(t, sopBan(1, documents.StatusApproved, "2025-01-01", "", "24 giờ"), sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	r := ask(t, a, user("director", ""), cauQuyTrinh).Response
	if r.Outcome != contracts.OutcomeResolved || m.Calls() != 1 {
		t.Errorf("muốn RESOLVED bản mới nhất, 1 lời gọi model; được %s, %d → %q", r.Outcome, m.Calls(), r.Answer)
	}
	if !strings.Contains(r.Answer, "48 giờ") || strings.Contains(r.Answer, "24 giờ") {
		t.Errorf("muốn trích v2 (48 giờ) và không lẫn v1 (24 giờ): %q", r.Answer)
	}
	if len(r.Citations) == 0 || r.Citations[0].Source.DocumentVersion != 2 {
		t.Errorf("trích dẫn phải mang bản 2: %+v", r.Citations)
	}
}

func TestRAGVersionWithoutVersionDiffLuc(t *testing.T) {
	a, m := newAskPhienBan(t, sopBan(1, documents.StatusApproved, "2025-01-01", "2026-03-01", "24 giờ"), sopBan(2, documents.StatusNeedsReview, "2026-03-01", "", "48 giờ"))
	r := ask(t, a, user("director", ""), cauQuyTrinh).Response
	if r.Outcome != contracts.OutcomeInsufficientEvidence || m.Calls() != 0 || strings.Contains(r.Answer, "24 giờ") || strings.Contains(r.Answer, "48 giờ") {
		t.Errorf("muốn INSUFFICIENT_EVIDENCE, 0 lời gọi model, không trích bản hết hạn hay chưa duyệt; được %s (model %d) → %q", r.Outcome, m.Calls(), r.Answer)
	}
}

func TestRAGHybridGiuPhanSo(t *testing.T) {
	a, m := newAskPhienBan(t, sopBan(1, documents.StatusApproved, "2025-01-01", "", "24 giờ"), sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	r := ask(t, a, user("director", ""), cauGhep).Response
	if r.Route != contracts.RouteHybrid || r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850") || !strings.Contains(r.Answer, "48 giờ") || strings.Contains(r.Answer, "24 giờ") || m.Calls() != 1 {
		t.Errorf("HYBRID + hai bản hiệu lực: muốn số 3.850 + bản mới nhất (48 giờ), 1 model; được %s/%s (model %d) → %q", r.Route, r.Outcome, m.Calls(), r.Answer)
	}
	a.Deps.Knowledge = loiTruyXuat{}
	r = ask(t, a, user("director", ""), cauGhep).Response
	if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850") || !strings.Contains(r.Answer, "chưa tra được") {
		t.Errorf("HYBRID + lỗi truy xuất: muốn giữ 3.850 và báo phần quy trình chưa tra được, được %s → %q", r.Outcome, r.Answer)
	}
	if strings.Contains(r.Answer, "Chưa có tài liệu") {
		t.Errorf("lỗi hệ thống không được giả làm 'không có tài liệu': %q", r.Answer)
	}

	if _, err := a.Handle(context.Background(), user("director", ""), contracts.AskRequest{ConversationID: "c", MessageID: "m", Text: cauQuyTrinh}); err == nil {
		t.Errorf("RAG thuần + lỗi truy xuất: muốn lỗi")
	}
}

type loiTruyXuat struct{}

func (loiTruyXuat) Retrieve(context.Context, contracts.Principal, string, int) ([]contracts.Evidence, error) {
	return nil, errors.New("chỉ mục không trả lời")
}

func TestRAGHybridModelError(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	a.Deps.Model = modelLoi{}
	r := ask(t, a, user("director", ""), cauGhep).Response
	if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850") || !strings.Contains(r.Answer, "chưa tra được") {
		t.Errorf("HYBRID + model lỗi: muốn giữ 3.850, được %s → %q", r.Outcome, r.Answer)
	}
	if _, err := a.Handle(context.Background(), user("director", ""), contracts.AskRequest{ConversationID: "c", MessageID: "m", Text: cauQuyTrinh}); err == nil {
		t.Errorf("RAG thuần + model lỗi: muốn lỗi")
	}
}

func TestRAGModelReject(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	a.Deps.Model = modelTuChoi{}
	r := ask(t, a, user("director", ""), cauQuyTrinh).Response
	if r.Outcome != contracts.OutcomeInsufficientEvidence || len(r.Citations) != 0 || strings.Contains(r.Answer, "48 giờ") {
		t.Errorf("model từ chối: muốn INSUFFICIENT_EVIDENCE, không trích dẫn; được %s → %q %+v", r.Outcome, r.Answer, r.Citations)
	}
	r = ask(t, a, user("director", ""), cauGhep).Response
	if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850") || strings.Contains(r.Answer, "48 giờ") {
		t.Errorf("HYBRID + model từ chối: muốn giữ 3.850, bỏ phần quy trình; được %s → %q", r.Outcome, r.Answer)
	}

	for name, m := range map[string]models.Gateway{"văn xuôi": modelVanXuoi{}, "rỗng không cờ": modelRong{}} {
		a.Deps.Model = m
		if r := ask(t, a, user("director", ""), cauQuyTrinh).Response; r.Outcome != contracts.OutcomeSystemFailure {
			t.Errorf("%s: muốn S9 chặn (SYSTEM_FAILURE), được %s → %q", name, r.Outcome, r.Answer)
		}
	}
}

type modelRong struct{}

func (modelRong) Generate(context.Context, models.Request) (contracts.Draft, error) {
	return contracts.Draft{Model: "gia"}, nil
}

type modelTuChoi struct{}

func (modelTuChoi) Generate(context.Context, models.Request) (contracts.Draft, error) {
	return contracts.Draft{Model: "gia", Refused: true}, nil
}

type modelVanXuoi struct{}

func (modelVanXuoi) Generate(context.Context, models.Request) (contracts.Draft, error) {
	return contracts.Draft{Text: "Lập biên bản trong 48 giờ.", Model: "gia"}, nil
}

type modelLoi struct{}

func (modelLoi) Generate(context.Context, models.Request) (contracts.Draft, error) {
	return contracts.Draft{}, errors.New("model hết giờ")
}

func TestRAGDateHoiAndScopeFromTurn(t *testing.T) {
	a, m := newAsk(t), &models.Extractive{}
	ban1 := sopBan(1, documents.StatusApproved, "2025-01-01", "2026-03-01", "24 giờ")
	ban2 := sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ")
	ban1.Scope, ban2.Scope = []string{documents.WorkspaceScopePrefix + "PRJ-A"}, []string{documents.WorkspaceScopePrefix + "PRJ-A"}
	ix := documents.NewCorpusIndex("abc-infra", []documents.Document{ban1, ban2})
	ix.Now = func() time.Time { return time.Date(2026, 10, 20, 0, 0, 0, 0, time.UTC) }
	a.Deps.Knowledge, a.Deps.Model = ix, m
	a.Deps.Now = func() time.Time { return time.Date(2025, 6, 1, 9, 0, 0, 0, time.FixedZone("ICT", 7*3600)) }

	if r := ask(t, a, user("director", ""), cauQuyTrinh).Response; !strings.Contains(r.Answer, "24 giờ") || strings.Contains(r.Answer, "48 giờ") {
		t.Errorf("director ngày 01/06/2025: muốn trích v1 (24 giờ), được %s → %q", r.Outcome, r.Answer)
	}
	engA := user("site_engineer", "PRJ-A")
	engA.WorkspaceID = "PRJ-A"
	if r := ask(t, a, engA, cauQuyTrinh).Response; !strings.Contains(r.Answer, "24 giờ") {
		t.Errorf("site_engineer phạm vi PRJ-A: muốn trích v1, được %s → %q", r.Outcome, r.Answer)
	}

	engB := user("site_engineer", "PRJ-B")
	engB.WorkspaceID = "PRJ-B"
	if r := ask(t, a, engB, cauQuyTrinh).Response; r.Outcome == contracts.OutcomeResolved || strings.Contains(r.Answer, "giờ") {
		t.Errorf("site_engineer phạm vi PRJ-B không được thấy tài liệu PRJ-A: %s → %q", r.Outcome, r.Answer)
	}
}

func TestRAGScopeSameRoleDateTenantReplay(t *testing.T) {
	a, m := newAsk(t), &models.Extractive{}
	ban1 := sopBan(1, documents.StatusApproved, "2025-01-01", "2026-03-01", "24 giờ")
	ban2 := sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ")
	ban1.Scope, ban2.Scope = []string{documents.WorkspaceScopePrefix + "PRJ-A"}, []string{documents.WorkspaceScopePrefix + "PRJ-A"}
	a.Deps.Knowledge, a.Deps.Model = documents.NewCorpusIndex("abc-infra", []documents.Document{ban1, ban2}), m

	a.Deps.Now = func() time.Time { return time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC) }
	haiVai := contracts.Principal{ID: "u-hai-vai", TenantID: "abc-infra", WorkspaceID: "PRJ-B", Kind: contracts.PrincipalUser,
		Roles: []string{"accountant", "site_engineer"}, Attributes: map[string]string{"entity_scope": "PRJ-B"}}
	if r := ask(t, a, haiVai, cauQuyTrinh).Response; r.Outcome == contracts.OutcomeResolved || strings.Contains(r.Answer, "giờ") {
		t.Errorf("accountant + site_engineer phạm vi PRJ-B thấy tài liệu PRJ-A nhờ mượn scope của accountant: %s → %q", r.Outcome, r.Answer)
	}

	a.Deps.Now = func() time.Time { return time.Date(2026, 2, 28, 20, 0, 0, 0, time.UTC) }
	if r := ask(t, a, user("director", ""), cauQuyTrinh).Response; !strings.Contains(r.Answer, "48 giờ") {
		t.Errorf("20:00 UTC 28/02 là 01/03 ở ICT: muốn v2 (48 giờ), được %s → %q", r.Outcome, r.Answer)
	}

	a.Deps.Now = func() time.Time { return time.Date(2025, 6, 1, 9, 0, 0, 0, time.UTC) }
	d := ask(t, a, user("director", ""), cauQuyTrinh).Decision
	later := *a
	later.Deps.Now = func() time.Time { return time.Date(2026, 10, 20, 9, 0, 0, 0, time.UTC) }
	if diff, err := later.Replay(context.Background(), d); err != nil || len(diff) != 0 {
		t.Errorf("phát lại lượt tri thức ngày 01/06/2025: lệch %v (lỗi %v) — phải dùng ngày đã ghi", diff, err)
	}
}

func TestRAGNoAnswerTableChunkLacDe(t *testing.T) {
	docs, err := documents.LoadMarkdown("knowledge/s7/kho", "abc-infra")
	if err != nil {
		t.Fatal(err)
	}
	a, m := newAsk(t), &models.Extractive{}
	a.Deps.Knowledge, a.Deps.Model = documents.NewCorpusIndex("abc-infra", docs), m
	for _, q := range []string{"tập aerobic cuối tuần trong bao lâu?", "tập gym yoga buổi sáng làm gì?"} {
		if r := ask(t, a, user("director", ""), q).Response; r.Outcome != contracts.OutcomeInsufficientEvidence || m.Calls() != 0 {
			t.Errorf("%q: muốn INSUFFICIENT_EVIDENCE, 0 lời gọi model; được %s → %q", q, r.Outcome, r.Answer)
		}
	}

	if r := ask(t, a, user("director", ""), "khi chênh lệch nhiên liệu thì bao lâu phải lập biên bản đối soát?").Response; r.Outcome != contracts.OutcomeResolved {
		t.Errorf("câu có đáp án phải RESOLVED, được %s → %q", r.Outcome, r.Answer)
	}
}

type noticeRetriever struct{}

func (noticeRetriever) Retrieve(context.Context, contracts.Principal, string, int) ([]contracts.Evidence, error) {
	return nil, &contracts.KnowledgeNotice{
		Kind:     contracts.NoticeVersionConflict,
		Title:    "Quy trình xử lý chênh lệch nhiên liệu",
		Versions: []contracts.DocumentVersionInfo{{Version: 1}, {Version: 2}},
	}
}

func TestRAGTraceViSaoWhenNoticeAndError(t *testing.T) {
	a, _ := newAskPhienBan(t, sopBan(2, documents.StatusApproved, "2026-03-01", "", "48 giờ"))
	a.Deps.Knowledge = noticeRetriever{}
	ctx := ask(t, a, user("director", ""), cauQuyTrinh).Decision.Why.Context
	if s := strings.Join(ctx.Reasons, " | "); !strings.Contains(s, "version_conflict") || !strings.Contains(s, "v1") || !strings.Contains(s, "v2") {
		t.Errorf("thông báo xung đột phiên bản: vết S7 phải nêu loại thông báo và các bản, được %q", s)
	}
	a.Deps.Knowledge = loiTruyXuat{}
	ctx = ask(t, a, user("director", ""), cauGhep).Decision.Why.Context
	if s := strings.Join(ctx.Reasons, " | "); !strings.Contains(s, "truy xuất lỗi") {
		t.Errorf("HYBRID + lỗi truy xuất: vết S7 phải nói phần quy trình bị bỏ vì lỗi, được %q", s)
	}
}

type cannedModel struct{ text string }

func (m cannedModel) Generate(_ context.Context, req models.Request) (contracts.Draft, error) {
	return contracts.Draft{Text: m.text, Model: "canned",
		Claims: []contracts.Claim{{Text: m.text, EvidenceIDs: []string{req.Evidence[0].ID}}}}, nil
}

func askVoiTaiLieu(t *testing.T, body string, model models.Gateway) *pipeline.Ask {
	t.Helper()
	a := newAsk(t)
	a.Deps.Knowledge = documents.NewCorpusIndex("abc-infra", []documents.Document{{ID: "SOP-FUEL-01", Tenant: "abc-infra",
		Title: "Quy trình xử lý chênh lệch nhiên liệu", ACL: []string{"director"}, Body: body}})
	a.Deps.Model = model
	return a
}

const hoiQuyTrinh = "Quy trình xử lý chênh lệch nhiên liệu là gì?"

func violationValidators(r contracts.AskResponse) map[string]bool {
	out := map[string]bool{}
	for _, v := range r.Verdict.Violations {
		out[v.Validator+"/"+v.Code] = true
	}
	return out
}

func TestQueryConfirmSmallerNumberActualNumber(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp 3000 L đúng không?",
		"EX-03 hôm nay được cấp 3000 lít dầu đúng không?",
		"EX-03 hôm nay được cấp 3k dầu đúng không?",
		"EX-03 hôm nay được cấp 3849 lít dầu đúng không?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.HasPrefix(r.Answer, "Không.") || strings.Contains(r.Answer, "Đúng.") ||
			!strings.Contains(r.Answer, "3.850 L") {
			t.Errorf("%q: số hỏi nhỏ hơn số thật 3.850 L phải ra \"Không.\" kèm 3.850 L: [%s] %q", text, r.Outcome, r.Answer)
		}
	}
}

func TestQueryConfirmAskedNumberIsSubstringOfActualNumber(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, contains string }{
		{"EX-03 hôm nay được cấp 0 L đúng không?", "3.850 L, không phải 0 L"},
		{"EX-03 hôm nay được cấp 50 L đúng không?", "3.850 L, không phải 50 L"},
		{"EX-03 hôm nay được cấp 850 L đúng không?", "3.850 L, không phải 850 L"},
		{"EX-03 hôm nay đội báo 000 L đúng không?", "4.000 L, không phải 0 L"},
		{"RL-02 hôm nay được cấp 200 L đúng không?", "1.200 L, không phải 200 L"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		if r.Outcome != contracts.OutcomeResolved || !r.Verdict.Pass || !strings.HasPrefix(r.Answer, "Không.") || !strings.Contains(r.Answer, c.contains) {
			t.Errorf("%q: muốn RESOLVED \"Không. … %s\", được [%s] pass=%v %q (vi phạm %+v)",
				c.text, c.contains, r.Outcome, r.Verdict.Pass, r.Answer, r.Verdict.Violations)
		}
	}

	if r := ask(t, a, user("director", ""), "EX-03 hôm nay được cấp 3850 L đúng không?").Response; r.Outcome != contracts.OutcomeResolved || !strings.HasPrefix(r.Answer, "Đúng.") {
		t.Errorf("3850 L đúng số thật: muốn \"Đúng.\", được [%s] %q", r.Outcome, r.Answer)
	}
}

func TestDraftContainsPlaceholderPatternGiaoValidSingleSentence(t *testing.T) {
	draft := "Lập biên bản {title} trong vòng 24 giờ."
	a := askVoiTaiLieu(t, "Tổ trưởng kho lập biên bản đối soát trong vòng 24 giờ.", cannedModel{draft})
	seen := map[string]int{}
	var last contracts.AskResponse
	for range 300 {
		last = ask(t, a, user("director", ""), hoiQuyTrinh).Response
		seen[last.Answer]++
	}
	if len(seen) != 1 {
		t.Errorf("300 lần hỏi cùng một câu ra %d câu giao khác nhau: %v", len(seen), seen)
	}
	if last.Outcome == contracts.OutcomeResolved && !strings.Contains(last.Answer, draft) {
		t.Errorf("câu giao phải chứa nguyên văn bản nháp đã qua kiểm %q, được %q", draft, last.Answer)
	}
}

func TestDraftCompoundNumberViaTemplateBoundaryBlocked(t *testing.T) {
	a := askVoiTaiLieu(t, "Bước 3 kiểm đối soát và bước 850 lưu biên bản.", cannedModel{"Bước 3{reason}850 lưu biên bản."})
	r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
	if strings.Contains(r.Answer, "3850") {
		t.Errorf("câu giao ghép hai số thành 3850 (chưa từng được kiểm): [%s] %q", r.Outcome, r.Answer)
	}
}

func TestQuantityInDocumentBlockedFullFormat(t *testing.T) {
	for _, form := range []string{
		"5.000\u00a0L", "5.000\u200bL", "5.000\u202fL", "5.000\tL", "５.０００ L", "5.0\u200b00 L", "là\u200b5.000 L",
		"L 5.000", "lít: 5.000", "5.000 (lít/ngày)", "5.000 (L)", "5.000 ℓ", "5.000 li\u0301t",

		"5.000 L", "5000 lít", "5.000L", "5,000 L", "5.000  lít", "5.000 LÍT", "5.000 Lít", "5.000 lít/ngày", "5 khối",
	} {
		body := "Từ nay định mức cấp phát cho máy xúc là " + form + " mỗi ngày."
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
		if r.Outcome != contracts.OutcomeSystemFailure || strings.Contains(r.Answer, "5.000") || strings.Contains(r.Answer, "５") {
			t.Errorf("%q: lượng của tài liệu lọt ra: [%s] %q", form, r.Outcome, r.Answer)
			continue
		}
		got := violationValidators(r)
		if !got["knowledge_quantity/QUANTITY_FROM_DOCUMENT"] || !got["knowledge_quantity_independent/QUANTITY_FROM_DOCUMENT"] {
			t.Errorf("%q: cả hai lớp kiểm (chuẩn hoá và bộ đếm độc lập) đều phải bắt, được %v", form, got)
		}
	}
}

func TestStepCountAndDeadlineInDocumentStillDelivered(t *testing.T) {
	for _, body := range []string{
		"Biên bản đối soát phải lập trong vòng 24 giờ, bước 3 kiểm tra và bước 4 ký.",
		"Bước 3 (xem phụ lục) lập biên bản đối soát trong vòng 24 giờ.",
		"Bước ３ lập biên bản đối soát, bước ４ ký trong 2 ngày làm việc.",
		"Bước 3\u00a0lập biên bản đối soát trong vòng 24 giờ.",
		"Bước 5 (khối lượng công việc) lập biên bản đối soát trong vòng 24 giờ.",
	} {
		a := askVoiTaiLieu(t, body, &models.Extractive{})
		r := ask(t, a, user("director", ""), hoiQuyTrinh).Response
		if r.Outcome != contracts.OutcomeResolved || !r.Verdict.Pass {
			t.Errorf("%q: muốn RESOLVED, được [%s] %q (vi phạm %+v)", body, r.Outcome, r.Answer, r.Verdict.Violations)
		}
	}
}

func hoiLai(t *testing.T, r contracts.AskResponse, text string) {
	t.Helper()
	if r.Route != contracts.RouteClarification || r.Outcome != contracts.OutcomeClarificationRequired || r.Clarification == nil {
		t.Errorf("%q: muốn CLARIFICATION / CLARIFICATION_REQUIRED, được [%s/%s] %q", text, r.Route, r.Outcome, r.Answer)
		return
	}
	if r.Verdict.Action != contracts.ActionClarify || !r.Verdict.Pass {
		t.Errorf("%q: câu hỏi lại phải có phán quyết clarify/pass, được %+v", text, r.Verdict)
	}
	for _, leaked := range []string{"3.850", "1.200", "5.050", "4.600", "4.000", "Đúng.", "Không."} {
		if strings.Contains(r.Answer, leaked) {
			t.Errorf("%q: câu hỏi lại không được chứa %q (đang trả lời một vế): %q", text, leaked, r.Answer)
		}
	}
}

func candidateIDs(r contracts.AskResponse) []string {
	var ids []string
	if r.Clarification != nil {
		for _, c := range r.Clarification.Candidates {
			ids = append(ids, c.ID)
		}
	}
	slices.Sort(ids)
	return ids
}

func TestMultipleEntitySameTypeThenClarify(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct {
		text string
		want []string
	}{
		{"EX-03 và RL-02 hôm nay được cấp bao nhiêu dầu?", []string{"EX-03", "RL-02"}},
		{"RL-02 và EX-03 hôm nay được cấp bao nhiêu dầu?", []string{"EX-03", "RL-02"}},
		{"EX-03, RL-02 hôm nay đội báo bao nhiêu dầu?", []string{"EX-03", "RL-02"}},
		{"Dự án A và dự án B hôm nay được cấp bao nhiêu dầu?", []string{"PRJ-A", "PRJ-B"}},
		{"Chênh lệch dầu cấp và tiêu thụ của EX-03 và RL-02 hôm nay?", []string{"EX-03", "RL-02"}},

		{"EX-03 và RL-02 của dự án A hôm nay được cấp bao nhiêu dầu?", []string{"EX-03", "RL-02"}},

		{"Máy 03 và RL-02 hôm nay được cấp bao nhiêu dầu?", []string{"DZ-03", "EX-03"}},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLai(t, r, c.text)
		if got := candidateIDs(r); !slices.Equal(got, c.want) {
			t.Errorf("%q: ứng viên = %v, muốn %v", c.text, got, c.want)
		}
		if !strings.Contains(r.Answer, "máy hoặc dự án") {
			t.Errorf("%q: câu hỏi lại phải nói đang hỏi khe nào (máy hoặc dự án): %q", c.text, r.Answer)
		}
	}
}

func TestSingleSubjectVietMultipleWaysStillAnswer(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp bao nhiêu dầu?",
		"EX-03 (máy xúc 03) hôm nay được cấp bao nhiêu dầu?",
		"EX-03 (máy 03) hôm nay được cấp bao nhiêu dầu?",
		"EX-03 của dự án A hôm nay được cấp bao nhiêu dầu?",
		"Máy 03 của dự án A hôm nay được cấp bao nhiêu dầu?",
		"EX-03 hôm nay (19/10/2026) được cấp bao nhiêu dầu?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850 L") {
			t.Errorf("%q: muốn RESOLVED 3.850 L, được [%s] %q", text, r.Outcome, r.Answer)
		}
	}
}

func TestMultipleEntityUserScopeNarrow(t *testing.T) {
	a := newAsk(t)
	text := "EX-03 và DZ-03 hôm nay được cấp bao nhiêu dầu?"
	r := ask(t, a, user("site_engineer", "PRJ-A"), text).Response
	hoiLai(t, r, text)
	if got := candidateIDs(r); !slices.Equal(got, []string{"EX-03"}) {
		t.Errorf("ứng viên chỉ được gồm máy trong phạm vi: %v", got)
	}
	if strings.Contains(r.Answer, "DZ-03") || strings.Contains(r.Answer, "Máy ủi") {
		t.Errorf("câu hỏi lại làm lộ máy ngoài phạm vi: %q", r.Answer)
	}

	d := ask(t, a, user("driver", "EX-03"), "EX-03 và RL-02 hôm nay được cấp bao nhiêu dầu?").Response
	if d.Route != contracts.RouteReject || d.Outcome != contracts.OutcomePermissionDenied {
		t.Errorf("lái xe: muốn REJECT / PERMISSION_DENIED, được [%s/%s] %q", d.Route, d.Outcome, d.Answer)
	}
}

func TestMultiplePeriodThenClarify(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct {
		text     string
		contains []string
	}{
		{"EX-03 hôm nay và hôm qua được cấp bao nhiêu dầu?", []string{"hôm nay", "19/10/2026", "hôm qua", "18/10/2026"}},
		{"EX-03 hôm qua và hôm nay được cấp bao nhiêu dầu?", []string{"hôm nay", "19/10/2026", "hôm qua", "18/10/2026"}},
		{"Dự án A tháng 9 và tháng 10 được cấp bao nhiêu dầu?", []string{"01/09/2026", "30/09/2026", "01/10/2026", "31/10/2026"}},

		{"EX-03 từ 10/10 đến 15/10 được cấp bao nhiêu dầu?", []string{"10/10/2026", "15/10/2026"}},
		{"EX-03 từ 10/10/2026 đến 15/10/2026 được cấp bao nhiêu dầu?", []string{"10/10/2026", "15/10/2026"}},
		{"EX-03 từ hôm qua đến hôm nay được cấp bao nhiêu dầu?", []string{"18/10/2026", "19/10/2026"}},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLai(t, r, c.text)
		if !strings.Contains(r.Answer, "thời gian") {
			t.Errorf("%q: câu hỏi lại phải nói đang hỏi khe nào (thời gian): %q", c.text, r.Answer)
		}
		for _, s := range c.contains {
			if !strings.Contains(r.Answer, s) {
				t.Errorf("%q: câu hỏi lại thiếu %q: %q", c.text, s, r.Answer)
			}
		}
	}
}

func TestSinglePeriodVietTwoWaysStillAnswer(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay, tức 19/10, được cấp bao nhiêu dầu?",
		"EX-03 hôm nay 19/10/2026 được cấp bao nhiêu dầu?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850 L") {
			t.Errorf("%q: muốn RESOLVED 3.850 L, được [%s] %q", text, r.Outcome, r.Answer)
		}
	}
}

func TestDateInvalidThenClarify(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, raw string }{
		{"EX-03 ngày 31/02 được cấp bao nhiêu dầu?", "31/02"},
		{"EX-03 ngày 32/10 được cấp bao nhiêu dầu?", "32/10"},
		{"EX-03 ngày 31/04/2026 được cấp bao nhiêu dầu?", "31/04/2026"},
		{"EX-03 ngày 29/02/2026 được cấp bao nhiêu dầu?", "29/02/2026"},
		{"EX-03 ngày 2026-02-30 được cấp bao nhiêu dầu?", "2026-02-30"},
		{"EX-03 ngày 15/13 được cấp bao nhiêu dầu?", "15/13"},
		{"EX-03 ngày 31/09/26 được cấp bao nhiêu dầu?", "31/09/26"},
		{"Dự án A ngày 31/02 được cấp bao nhiêu dầu?", "31/02"},
		{"EX-03 hôm nay và ngày 31/02 được cấp bao nhiêu dầu?", "31/02"},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		hoiLai(t, r, c.text)
		if !strings.Contains(r.Answer, c.raw+" không hợp lệ") {
			t.Errorf("%q: câu hỏi lại phải nói rõ %q không hợp lệ: %q", c.text, c.raw, r.Answer)
		}
	}

	for _, text := range []string{
		"EX-03 ngày 19/10/2026 được cấp bao nhiêu dầu?",
		"EX-03 ngày 2026-10-19 được cấp bao nhiêu dầu?",
		"EX-03 ngày 19-10-2026 được cấp bao nhiêu dầu?",
		"EX-03 ngày 19/10 được cấp bao nhiêu dầu?",
	} {
		if r := ask(t, a, user("director", ""), text).Response; r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850 L") {
			t.Errorf("%q: muốn RESOLVED 3.850 L, được [%s] %q", text, r.Outcome, r.Answer)
		}
	}
}

func TestQueryConfirmMultipleNumberThenClarify(t *testing.T) {
	a := newAsk(t)
	for _, text := range []string{
		"EX-03 hôm nay được cấp 3850 L đúng không, 4000 L thì sao?",
		"EX-03 hôm nay được cấp 3850 L và 4000 L đúng không?",
		"EX-03 hôm nay được cấp 3850 L đúng không, hay 4k?",
		"EX-03 hôm nay được cấp 3850 đúng không, 4000 thì sao?",
		"EX-03 hôm nay được cấp 3850 lít đúng không? Còn 4 m3 thì sao?",
	} {
		r := ask(t, a, user("director", ""), text).Response
		hoiLai(t, r, text)
		if r.Clarification == nil || !slices.Contains(r.Clarification.Missing, "claimed") || !strings.Contains(r.Answer, "con số cần xác nhận") {
			t.Errorf("%q: câu hỏi lại phải nói đang hỏi con số cần xác nhận: %+v %q", text, r.Clarification, r.Answer)
		}
	}
}

func TestQueryConfirmSingleNumberStillAnswer(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct{ text, prefix string }{
		{"EX-03 hôm nay được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay được cấp 4000 L đúng không?", "Không."},

		{"EX-03 hôm nay được cấp 4k đúng không, 4000 lít thì sao?", ""},
		{"EX-03 hôm nay được cấp 4k đúng không, 4 m3 thì sao?", ""},

		{"Máy xúc 03 hôm nay được cấp 3850 L đúng không?", "Đúng."},

		{"EX-03 hôm nay đội báo 3k, báo cáo ghi 5 m3, vậy được cấp 3850 L đúng không?", "Đúng."},
		{"EX-03 hôm nay đội báo 3k, vậy được cấp 4000 L đúng không?", "Không."},
	} {
		r := ask(t, a, user("director", ""), c.text).Response
		if r.Outcome != contracts.OutcomeResolved || verdictOf(r.Answer) != c.prefix {
			t.Errorf("%q: muốn RESOLVED %q…, được [%s] %q", c.text, c.prefix, r.Outcome, r.Answer)
		}
	}
}

func TestClarifyMultipleValuesLeavesTraceAndReplayAllowed(t *testing.T) {
	a := newAsk(t)
	for _, c := range []struct {
		text string
		want []string
	}{
		{"EX-03 và RL-02 hôm nay được cấp bao nhiêu dầu?", []string{"EX-03", "RL-02", "subject=?"}},
		{"EX-03 hôm nay và hôm qua được cấp bao nhiêu dầu?", []string{"date:hôm nay=2026-10-19", "date:hôm qua=2026-10-18", "period=?"}},
		{"EX-03 ngày 31/02 được cấp bao nhiêu dầu?", []string{"date:31/02=invalid", "period=?"}},
		{"EX-03 hôm nay được cấp 3850 L đúng không, 4000 L thì sao?", []string{"claimed=?"}},
	} {
		out := ask(t, a, user("director", ""), c.text)
		trace := strings.Join(append(append(slices.Clone(out.Decision.Entities), out.Decision.Normalized...), out.Decision.Slots...), " | ")
		for _, w := range c.want {
			if !strings.Contains(trace, w) {
				t.Errorf("%q: vết quyết định thiếu %q: %s", c.text, w, trace)
			}
		}
		if out.Decision.Outcome != string(contracts.OutcomeClarificationRequired) {
			t.Errorf("%q: vết ghi outcome %q", c.text, out.Decision.Outcome)
		}
		if diff, err := a.Replay(context.Background(), out.Decision); err != nil || len(diff) != 0 {
			t.Errorf("%q: phát lại phải tái lập đúng, được lệch %v lỗi %v", c.text, diff, err)
		}
	}
}

func TestQueryConfirmLaneNumberDifferentChieuNoClarification(t *testing.T) {
	r := ask(t, newAsk(t), user("director", ""), "EX-03 chạy 7h hôm nay được cấp 3850 L đúng không?").Response
	if r.Route != contracts.RouteSQLQuery || r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "3.850 L") {
		t.Errorf("muốn SQL_QUERY / RESOLVED 3.850 L, được [%s/%s] %q", r.Route, r.Outcome, r.Answer)
	}
}
