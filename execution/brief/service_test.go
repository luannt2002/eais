package brief

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

var vn = time.FixedZone("ICT", 7*3600)

func principal(tenant, user string) contracts.Principal {
	return contracts.Principal{ID: user, TenantID: contracts.TenantID(tenant)}
}

func TestObserveExtractsAndPersistsAcrossTurns(t *testing.T) {
	svc := NewService(NewStore(), nil)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	pr := principal("t1", "u1")
	o, err := svc.Observe(context.Background(), pr, "doanh thu thứ 7 tuần sau tối đa 12 triệu", now)
	if err != nil || len(o.Lines) != 2 || o.Question != nil {
		t.Fatalf("%+v %v", o, err)
	}
	if o.Lines[0] != "amount_vnd: 12000000" || o.Lines[1] != "time_range: 2027-01-02" {
		t.Fatalf("lines: %v", o.Lines)
	}
	o, _ = svc.Observe(context.Background(), pr, "còn tháng trước thì sao", now)
	if len(o.Lines) != 2 || o.Question != nil {
		t.Fatalf("slot chưa nhắc lại phải còn trong brief: %+v", o)
	}
}

func TestObserveConflictAsksOnceThenAcceptsReassertion(t *testing.T) {
	svc := NewService(NewStore(), nil)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	pr := principal("t1", "u1")
	svc.Observe(context.Background(), pr, "ngân sách 10 triệu", now)
	o, _ := svc.Observe(context.Background(), pr, "thực ra ngân sách 12 triệu", now)
	if o.Question == nil || len(o.Question.QuickOptions) != 2 || !strings.Contains(o.Question.Text, "10000000") {
		t.Fatalf("phải hỏi 1 câu conflict: %+v", o)
	}
	o, _ = svc.Observe(context.Background(), pr, "ngân sách 12 triệu nhé", now)
	if o.Question != nil || o.Lines[0] != "amount_vnd: 12000000" {
		t.Fatalf("nhắc lại giá trị mới phải được chấp nhận: %+v", o)
	}
}

func TestObserveIgnoresNoiseAndTinyAmounts(t *testing.T) {
	svc := NewService(NewStore(), nil)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	o, _ := svc.Observe(context.Background(), principal("t1", "u1"), "10 đồng nghiệp hỏi 2 phương án", now)
	if len(o.Lines) != 0 {
		t.Fatalf("không được sinh slot từ nhiễu: %v", o.Lines)
	}
}

func TestObserveTenantIsolationAndFailClosedKey(t *testing.T) {
	svc := NewService(NewStore(), nil)
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	svc.Observe(context.Background(), principal("t1", "u1"), "ngân sách 10 triệu", now)
	o, _ := svc.Observe(context.Background(), principal("t2", "u1"), "xin chào", now)
	if len(o.Lines) != 0 {
		t.Fatal("rò brief giữa tenant")
	}
	if _, err := svc.Observe(context.Background(), contracts.Principal{}, "ngân sách 10 triệu", now); err == nil {
		t.Fatal("principal rỗng phải lỗi")
	}
}

func TestObserveHonorsContextClock(t *testing.T) {
	svc := NewService(NewStore(), nil)
	ctx := WithClock(context.Background(), normalization.FixedClock{T: time.Date(2026, 12, 27, 23, 0, 0, 0, vn)})
	o, _ := svc.Observe(ctx, principal("t1", "u1"), "thứ 7 này", time.Now())
	if len(o.Lines) != 1 || o.Lines[0] != "time_range: 2027-01-02" {
		t.Fatalf("%v", o.Lines)
	}
}

func TestPIIValueNeverStored(t *testing.T) {
	svc := NewService(NewStore(), func(s string) bool { return strings.Contains(s, "2027") })
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	o, _ := svc.Observe(context.Background(), principal("t1", "u1"), "thứ 7 tuần sau", now)
	if len(o.Lines) != 0 {
		t.Fatalf("giá trị bị PII checker chặn không được lưu: %v", o.Lines)
	}
}

func TestSlotCaps(t *testing.T) {
	b := New()
	for i := 0; i < MaxSlots+10; i++ {
		b.Apply("k"+strings.Repeat("x", i), "v", SrcUserExplicit, 0, t0, nil)
	}
	if len(b.Slots) > MaxSlots {
		t.Fatalf("vượt trần slot: %d", len(b.Slots))
	}
	if o := b.Apply("big", strings.Repeat("a", MaxValueRunes+1), SrcUserExplicit, 0, t0, nil); o.Kind != OutIgnored {
		t.Fatal("giá trị quá dài phải bị bỏ qua")
	}
}

func TestBuiltinPIIBlocksPhoneAndEmailWithoutDLP(t *testing.T) {
	svc := NewService(NewStore(), nil)
	for _, v := range []string{"gọi 090 123 4567", "a@b.com", "+84901234567", "012345678901", "cccd 079203001234"} {
		if !svc.PII(v) {
			t.Errorf("%q phải bị coi là PII", v)
		}
	}
	for _, v := range []string{"12000000", "2027-01-02", "Bình Thạnh", "1012345678901", "0123456"} {
		if svc.PII(v) {
			t.Errorf("%q không phải PII", v)
		}
	}
}

func TestObserveKeepOldClearsPendingConflict(t *testing.T) {
	st := NewStore()
	svc := NewService(st, nil)
	pr := principal("t1", "u1")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	if _, err := svc.Observe(context.Background(), pr, "dưới 500 triệu", now); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Observe(context.Background(), pr, "nâng lên 700 triệu", now); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Observe(context.Background(), pr, "à thôi giữ mức cũ", now); err != nil {
		t.Fatal(err)
	}
	b, err := st.View(context.Background(), KeyOf(pr))
	if err != nil {
		t.Fatal(err)
	}
	if len(b.Conflicts) != 0 {
		t.Fatalf("expected conflicts cleared, got %+v", b.Conflicts)
	}
	if b.Slots[SlotAmountVND] == nil || b.Slots[SlotAmountVND].Value != "500000000" {
		t.Fatalf("expected old value kept, got %+v", b.Slots[SlotAmountVND])
	}
}

func TestRecordResultRefsAndOrdinalResolution(t *testing.T) {
	svc := NewService(NewStore(), nil)
	pr := principal("t1", "u1")
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, vn)
	if err := svc.RecordResultRefs(context.Background(), pr, []string{"doc-1", "doc-2", "0901234567"}); err != nil {
		t.Fatal(err)
	}
	o, err := svc.Observe(context.Background(), pr, "cho xem cái thứ 2 đi", now)
	if err != nil {
		t.Fatal(err)
	}
	if o.ResolvedRef != "doc-2" {
		t.Fatalf("expected doc-2, got %q", o.ResolvedRef)
	}
	oOut, err := svc.Observe(context.Background(), pr, "cho xem cái thứ 3 đi", now)
	if err != nil {
		t.Fatal(err)
	}
	if oOut.ResolvedRef != "" {
		t.Fatalf("PII ref must be filtered out before storing, got %q", oOut.ResolvedRef)
	}
}
