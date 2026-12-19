package discrepancy

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
)

func (r *run) ledger(ctx context.Context) bool { return r.consultLedger(ctx, false) }

func (r *run) consultLedger(ctx context.Context, late bool) bool {
	in := []string{"caller=" + r.caller.ID, "command_id=" + r.req.CommandID, "fingerprint=" + r.fp}
	led, found, err := r.p.d.Store.FindLedger(ctx, r.caller.ID, r.req.CommandID)
	switch {
	case err != nil:
		r.infra(stLedger, err, in, "không đọc được sổ lệnh")
		return false
	case !found:
		if !late {
			r.setStep(stLedger, Step{Status: StepOK, Input: in, Output: []string{"new"},
				Decision: "mới", Reason: "chưa có trong sổ lệnh"})
		}
		return true
	case led.Fingerprint != r.fp:
		r.refuse(stLedger, resultFor(ReasonIdempotencyKeyReused), Step{
			Input: in, Output: []string{"key_reused"}, Decision: "từ chối", Reason: "cùng command_id, khác nội dung",
		}, "cùng (người gọi, command_id) nhưng khác fingerprint")
		return false
	}
	r.replay = &led
	reason := "cùng command_id, cùng nội dung: không tính lại, không ghi"
	if late {
		reason += " (thấy ở lần tra lại của R5: lượt gửi trước cùng khoá đã ghi xong sau lần tra đầu)"
	}
	r.setStep(stLedger, Step{Status: StepOK, Input: in, Output: []string{"replay ticket=" + led.TicketID},
		Decision: "phát lại", Reason: reason})
	r.stop = stLedger
	return false
}

func fingerprint(req Request) string {
	sum := sha256.Sum256([]byte(req.SubjectKey + "\x00" + req.Metric + "\x00" + req.Day))
	return hex.EncodeToString(sum[:])
}
