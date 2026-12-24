package pipeline

import (
	"slices"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

func TestKnowledgeMultiClaim(t *testing.T) {
	a, m := soTayAsk(t)
	for _, c := range []struct {
		vai, cau string
		chua     []string
		tai      []string
		calls    int
	}{
		{"nhan-vien", "Theo quy trình mua sắm, cần mấy báo giá và khoản trên 50 triệu ai duyệt?", []string{"hai nhà cung cấp", "Giám đốc điều hành"}, []string{"QT-MUA-SAM"}, 1},
		{"quan-tri", "Theo quy định, nghỉ phép phải báo trước bao lâu và mật khẩu quản trị đổi sau bao nhiêu ngày?", []string{"5 ngày làm việc", "90 ngày"}, []string{"QT-NGHI-PHEP", "QT-BAO-MAT"}, 2},
	} {
		m.Reset()
		out := hoiSoTay(t, a, c.vai, "c1", c.cau)
		r := out.Response
		if r.Outcome != contracts.OutcomeResolved || !r.Verdict.Pass {
			t.Errorf("%q: muốn RESOLVED, được %s %+v %q", c.cau, r.Outcome, r.Verdict, r.Answer)
			continue
		}
		for _, x := range c.chua {
			if !strings.Contains(r.Answer, x) {
				t.Errorf("%q: câu giao thiếu %q: %q", c.cau, x, r.Answer)
			}
		}
		var docs, ids []string
		for _, ci := range r.Citations {
			docs, ids = append(docs, ci.Source.DocumentID), append(ids, ci.EvidenceID)
		}
		for _, d := range c.tai {
			if !slices.Contains(docs, d) {
				t.Errorf("%q: trích dẫn thiếu %s: %v", c.cau, d, ids)
			}
		}
		if len(slices.Compact(slices.Sorted(slices.Values(ids)))) != len(ids) {
			t.Errorf("%q: trích dẫn trùng: %v", c.cau, ids)
		}
		if m.Calls() != c.calls {
			t.Errorf("%q: muốn %d lần gọi model, được %d", c.cau, c.calls, m.Calls())
		}
		ex := strings.Join(out.Decision.Why.Execute.Reasons, "\n")
		if c.calls == 1 {
			if !strings.Contains(ex, "cùng đoạn dẫn đầu") {
				t.Errorf("%q: S6 phải nói mọi ý cùng đoạn dẫn đầu: %q", c.cau, out.Decision.Why.Execute.Reasons)
			}
		} else if !strings.Contains(ex, "câu hỏi nhiều ý") || !strings.Contains(ex, "ý 1: ") || !strings.Contains(ex, "ý 2: ") {
			t.Errorf("%q: S6 phải kể các ý đã tách và truy xuất từng ý: %q", c.cau, out.Decision.Why.Execute.Reasons)
		}
		if s := strings.Join(out.Decision.Why.Respond.Reasons, "\n"); strings.Contains(s, traces.DeliveredMismatch) {
			t.Errorf("%q: S10 báo câu giao lệch bản nháp: %q", c.cau, s)
		}
	}
}

func TestKnowledgeMultiClaimMissingClaim(t *testing.T) {
	a, _ := soTayAsk(t)
	cam := hoiSoTay(t, a, "nhan-vien", "c1", "Theo quy định, nghỉ phép phải báo trước bao lâu và mật khẩu quản trị đổi sau bao nhiêu ngày?").Response
	khong := hoiSoTay(t, a, "nhan-vien", "c1", "Theo quy định, nghỉ phép phải báo trước bao lâu và tên máy chủ đặt theo quy tắc nào?").Response
	nk := a.RT.Templates["no_knowledge"]
	if cam.Outcome != contracts.OutcomeResolved || !strings.Contains(cam.Answer, "5 ngày làm việc") {
		t.Errorf("ý được phép đọc phải được trả lời: %s %q", cam.Outcome, cam.Answer)
	}
	if khong.Outcome != contracts.OutcomeResolved || !strings.Contains(khong.Answer, "5 ngày làm việc") || !strings.Contains(khong.Answer, "Về ý “") || !strings.Contains(khong.Answer, nk) {
		t.Errorf("ý thiếu phải được nói rõ: %s %q", khong.Outcome, khong.Answer)
	}
	for _, r := range []contracts.AskResponse{cam, khong} {
		if strings.Contains(r.Answer, "90") || slices.ContainsFunc(r.Citations, func(c contracts.Citation) bool { return c.Source.DocumentID == "QT-BAO-MAT" }) {
			t.Errorf("lọt tài liệu người hỏi không được đọc: %q %v", r.Answer, r.Citations)
		}
	}
	het := hoiSoTay(t, a, "nhan-vien", "c1", "Theo quy định, tên máy chủ đặt theo quy tắc nào và căng tin mở cửa lúc nào?").Response
	if het.Outcome != contracts.OutcomeInsufficientEvidence || het.Answer != nk {
		t.Errorf("mọi ý đều không có: muốn INSUFFICIENT_EVIDENCE + %q, được %s %q", nk, het.Outcome, het.Answer)
	}
}

func TestKnowledgeMultiClaimSameChunk(t *testing.T) {
	a, _ := soTayAsk(t)
	r := hoiSoTay(t, a, "quan-tri", "c1", "Mật khẩu quản trị dài bao nhiêu ký tự và mật khẩu quản trị đổi sau bao nhiêu ngày?").Response
	if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "16 ký tự") || !strings.Contains(r.Answer, "90 ngày") || strings.Count(r.Answer, "16 ký tự") != 1 {
		t.Errorf("muốn một lần đoạn mật khẩu, được %s %q", r.Outcome, r.Answer)
	}
}

func TestKnowledgeMultiClaimSameChunkSingleCall(t *testing.T) {
	a, m := soTayAsk(t)
	out := hoiSoTay(t, a, "quan-tri", "c1", "Mật khẩu quản trị dài bao nhiêu ký tự và mật khẩu quản trị đổi sau bao nhiêu ngày?")
	r := out.Response
	if r.Outcome != contracts.OutcomeResolved || !strings.Contains(r.Answer, "16 ký tự") || !strings.Contains(r.Answer, "90 ngày") || m.Calls() != 1 {
		t.Errorf("muốn RESOLVED, đủ hai ý, 1 lời gọi model; được %s, %d lời gọi → %q", r.Outcome, m.Calls(), r.Answer)
	}
	if ex := strings.Join(out.Decision.Why.Execute.Reasons, "\n"); !strings.Contains(ex, "cùng đoạn dẫn đầu") || strings.Contains(ex, "ý 2: ") {
		t.Errorf("vết S6 phải nói các ý cùng đoạn dẫn đầu và không truy xuất từng ý để trả lời: %q", ex)
	}
}
