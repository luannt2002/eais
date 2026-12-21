package discrepancy

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/decimal"
	"github.com/luannt2002/eais/data/sourceoftruth"
)

func (r *run) rules(ctx context.Context) bool {
	in := []string{"subject_key=" + r.ent.Key, "metric=" + r.req.Metric, "day=" + r.req.Day}
	def, ok := r.validateDerivedMetric(in)
	if !ok {
		return false
	}
	res, ok := r.deriveDiscrepancy(ctx, in)
	if !ok {
		return false
	}
	diff := res.Total.Number
	if !r.exceedsThreshold(in, diff) {
		return false
	}
	if !r.checkNoOpenTicket(ctx, in, diff, res.Approx) {
		return false
	}
	return r.buildTicketDraft(in, def, res, diff)
}

func (r *run) rulesInternal(in []string, err error, why string) bool {
	r.fail(stRules, internalResult(StatusFailed), err, Step{Input: in, Decision: "lỗi mã", Reason: why}, "chưa mở giao dịch ghi")
	return false
}

func (r *run) validateDerivedMetric(in []string) (sourceoftruth.DerivedDef, bool) {
	d := r.p.d
	def, ok := d.Catalog.Derived(r.req.Metric)
	if !ok {
		r.rulesInternal(in, fmt.Errorf("chỉ số %q không phải chỉ số dẫn xuất đã khai", r.req.Metric), "chỉ số không có trong danh mục dẫn xuất")
		return sourceoftruth.DerivedDef{}, false
	}
	for _, side := range [2]string{def.Left, def.Right} {
		m, ok := d.Catalog.Metric(side)
		if !ok {
			r.rulesInternal(in, fmt.Errorf("vế %q của %q chưa khai", side, def.ID), "vế của chỉ số dẫn xuất không có trong danh mục")
			return sourceoftruth.DerivedDef{}, false
		}
		if !slices.Contains(m.EntityTypes, r.ent.Type) {
			r.refuse(stRules, resultFor(ReasonInvalidRequest).withFields([]string{"subject_key"}), Step{
				Input: in, Output: []string{"entity_type=" + r.ent.Type},
				Decision: "từ chối", Reason: "loại thực thể không hợp lệ cho chỉ số",
			}, fmt.Sprintf("loại thực thể %s không nằm trong entity_types của %s", r.ent.Type, side))
			return sourceoftruth.DerivedDef{}, false
		}
	}
	return def, true
}

func (r *run) deriveDiscrepancy(ctx context.Context, in []string) (sourceoftruth.Result, bool) {
	d := r.p.d
	day, err := time.ParseInLocation(time.DateOnly, r.req.Day, d.Location)
	if err != nil {
		r.rulesInternal(in, err, "ngày đã qua C3 mà không đọc được")
		return sourceoftruth.Result{}, false
	}
	res, err := d.Catalog.Derive(ctx, d.Facts, r.req.Metric, []string{r.ent.ID}, day, day)
	if err != nil {
		if strings.HasPrefix(contracts.FaultOf(err), "infra:") {
			r.infra(stRules, err, in, "không đọc được số liệu")
			return sourceoftruth.Result{}, false
		}
		r.rulesInternal(in, err, "số liệu hỏng hoặc chỉ số khai sai, không tính được chênh lệch")
		return sourceoftruth.Result{}, false
	}
	if res.NeedsReview {
		var rejected []string
		for _, c := range res.Conflicts {
			if c.NeedsReview {
				rejected = append(rejected, c.Reason)
			}
		}
		r.refuse(stRules, resultFor(ReasonHumanReviewRequired), Step{
			Input: in, Output: []string{"không chọn số nào"}, Rejected: rejected,
			Decision: "từ chối", Reason: "hai nguồn ngang thẩm quyền lệch quá dung sai ở một vế",
		}, "xung đột ngang thẩm quyền: "+strings.Join(rejected, "; "))
		return sourceoftruth.Result{}, false
	}
	if res.Total == nil {
		r.refuse(stRules, resultFor(ReasonInsufficientEvidence), Step{
			Input: in, Output: []string{"thiếu ít nhất một vế"}, Decision: "từ chối", Reason: "không có đủ số liệu có thẩm quyền cho hai vế",
		}, "thiếu số liệu có thẩm quyền ở ít nhất một vế")
		return sourceoftruth.Result{}, false
	}
	return res, true
}

func (r *run) exceedsThreshold(in []string, diff string) bool {
	absDiff := strings.TrimPrefix(diff, "-")
	cmp, err := decimal.Cmp(absDiff, r.p.d.Tool.MinAbsDiff)
	if err != nil {
		return r.rulesInternal(in, err, "so sánh với ngưỡng không được")
	}
	if cmp <= 0 {
		r.refuse(stRules, resultFor(ReasonNoDiscrepancy), Step{
			Input: in, Output: []string{"diff=" + diff, "min_abs_diff=" + r.p.d.Tool.MinAbsDiff},
			Decision: "từ chối", Reason: "|chênh lệch| không vượt ngưỡng",
		}, "|chênh lệch| = "+absDiff+" không vượt ngưỡng "+r.p.d.Tool.MinAbsDiff)
		return false
	}
	return true
}

func (r *run) checkNoOpenTicket(ctx context.Context, in []string, diff string, approx bool) bool {
	ref, found, err := r.p.d.Store.FindOpenTicket(ctx, r.ent.Key, r.req.Metric, r.req.Day)
	if err != nil {
		r.infra(stRules, err, in, "không tìm được phiếu đang mở")
		return false
	}
	if !found {
		return true
	}
	if !r.consultLedger(ctx, true) {
		if r.replay != nil {
			r.setStep(stRules, Step{Status: StepOK, Input: in,
				Output:   []string{"diff=" + diff, fmt.Sprintf("approx=%t", approx), "open_ticket=" + ref.ID},
				Decision: "phát lại",
				Reason: "Derive đã chạy, chênh lệch vượt ngưỡng; R5 thấy phiếu OPEN của chính khoá lệnh này (lượt gửi trước cùng khoá ghi xong " +
					"sau C4b) nên phát lại, không ghi"})
		}
		return false
	}
	r.refuse(stRules, duplicateResult(ref), Step{
		Input: in, Output: []string{"open_ticket=" + ref.ID}, Decision: "từ chối", Reason: "đã có phiếu OPEN cùng khoá nghiệp vụ",
	}, "đã có phiếu OPEN "+ref.ID)
	return false
}

func (r *run) buildTicketDraft(in []string, def sourceoftruth.DerivedDef, res sourceoftruth.Result, diff string) bool {
	d := r.p.d
	left, right, formula, ok := extractCalcEvidence(res.Evidence, def.Left, def.Right, def.ID)
	if !ok {
		return r.rulesInternal(in, fmt.Errorf("kết quả Derive thiếu bằng chứng phép tính của hai vế"), "không đọc được giá trị hai vế")
	}
	snap := snapshot(res.Evidence)
	r.evidence = make([]string, 0, len(snap))
	for _, e := range snap {
		r.evidence = append(r.evidence, e.ID)
	}
	r.draft = &TicketRecord{
		Status: TicketOpen, EntityID: r.ent.ID, SubjectKey: r.ent.Key, Metric: r.req.Metric, Day: r.req.Day,
		Left:  Operand{Metric: def.Left, Value: left.Number, Unit: left.Unit},
		Right: Operand{Metric: def.Right, Value: right.Number, Unit: right.Unit},
		Diff:  diff, Approx: res.Approx, Formula: formula, Evidence: snap,
		CreatedBy: r.caller.ID, PackVersion: d.PackVersion, CodeVersion: d.CodeVersion, CommandID: r.req.CommandID,
	}
	r.setStep(stRules, Step{Status: StepOK, Input: in,
		Output: []string{
			fmt.Sprintf("left %s=%s %s", def.Left, left.Number, left.Unit), fmt.Sprintf("right %s=%s %s", def.Right, right.Number, right.Unit),
			"diff=" + diff, fmt.Sprintf("approx=%t", res.Approx),
		},
		Evidence: r.evidence, Decision: "đủ điều kiện tạo phiếu",
		Reason: "hai vế có số liệu có thẩm quyền, chênh lệch vượt ngưỡng, chưa có phiếu mở cùng khoá nghiệp vụ"})
	return true
}

func duplicateResult(ref TicketRef) Result {
	res := resultFor(ReasonDuplicateOpenTicket)
	status := ref.Status
	if status == "" {
		status = TicketOpen
	}
	res.Ticket = &Ticket{ID: ref.ID, Status: status}
	return res
}

func extractCalcEvidence(ev []contracts.Evidence, leftMetric, rightMetric, derivedID string) (left, right contracts.Value, formula string, ok bool) {
	leftID, rightID, derivedCalcID := "calc:"+leftMetric, "calc:"+rightMetric, "calc:"+derivedID
	var hasL, hasR bool
	for _, e := range ev {
		if e.ID == leftID && len(e.Values) == 1 && !hasL {
			left, hasL = e.Values[0], true
		}
		if e.ID == rightID && len(e.Values) == 1 && !hasR {
			right, hasR = e.Values[0], true
		}
		if e.ID == derivedCalcID && formula == "" {
			formula = e.Formula
		}
	}
	return left, right, formula, hasL && hasR
}

func snapshot(ev []contracts.Evidence) []EvidenceSnap {
	out := make([]EvidenceSnap, 0, len(ev))
	for _, e := range ev {
		s := EvidenceSnap{ID: e.ID, Kind: string(e.Kind), SourceType: e.Source.SourceType, SourceRef: e.Source.Name, Day: e.Period, Authority: e.Authority}
		if len(e.Values) > 0 {
			s.Value, s.Unit = e.Values[0].Number, e.Values[0].Unit
		}
		out = append(out, s)
	}
	return out
}
