package brief

import (
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 21, 9, 0, 0, 0, time.UTC)

func TestTransitions(t *testing.T) {
	b := New()
	if o := b.Apply("budget", "12tr", SrcInferred, 0, t0, nil); o.Kind != OutSet || b.Slots["budget"].Status != Inferred {
		t.Fatalf("missing→inferred: %+v", o)
	}
	if o := b.Apply("budget", "12tr", SrcUserExplicit, 0, t0, nil); o.Kind != OutConfirmed || b.Slots["budget"].Status != Confirmed {
		t.Fatalf("inferred→confirmed: %+v", o)
	}

	if o := b.Apply("budget", "20tr", SrcInferred, 0, t0, nil); o.Kind != OutIgnored || b.Slots["budget"].Value != "12tr" {
		t.Fatalf("inferred không được đè confirmed: %+v", o)
	}
}

func TestConflictNoSilentOverwrite(t *testing.T) {
	b := New()
	b.Apply("budget", "10tr", SrcUserExplicit, 0, t0, nil)
	o := b.Apply("budget", "12tr", SrcUserExplicit, 0, t0, nil)
	if o.Kind != OutConflict || o.Conflict.OldValue != "10tr" || o.Conflict.NewValue != "12tr" {
		t.Fatalf("phải conflict: %+v", o)
	}
	if b.Slots["budget"].Value != "10tr" {
		t.Fatal("không được ghi đè ngầm")
	}
	b.ResolveConflict("budget", true, t0)
	if b.Slots["budget"].Value != "12tr" || len(b.Conflicts) != 0 {
		t.Fatal("resolve useNew phải ghi giá trị mới")
	}
}

func TestTTLStale(t *testing.T) {
	b := New()
	b.Apply("area", "Bình Thạnh", SrcUserExplicit, time.Hour, t0, nil)
	b.Expire(t0.Add(2 * time.Hour))
	if b.Slots["area"].Status != Stale {
		t.Fatal("quá TTL phải stale")
	}
	if len(b.Snapshot()) != 0 {
		t.Fatal("stale không được vào snapshot prompt")
	}

	if o := b.Apply("area", "Phú Nhuận", SrcUserExplicit, 0, t0.Add(3*time.Hour), nil); o.Kind != OutSet {
		t.Fatalf("stale→set: %+v", o)
	}
}

func TestPIIRejected(t *testing.T) {
	b := New()
	pii := func(s string) bool { return strings.Contains(s, "090") }
	if o := b.Apply("contact", "gọi 0901234567", SrcUserExplicit, 0, t0, pii); o.Kind != OutRejectedPII {
		t.Fatalf("PII phải bị từ chối: %+v", o)
	}
	if len(b.Slots) != 0 {
		t.Fatal("PII lọt vào brief")
	}
}

func TestOrdinalAndSessions(t *testing.T) {
	b := New()
	b.Apply("budget", "12tr", SrcUserExplicit, 0, t0, nil)
	b.SetResultRefs([]string{"L1", "L2", "L3"})
	for in, want := range map[string]string{"Căn thứ 2 đi": "L2", "số 3": "L3", "cái đầu tiên": "L1", "cái cuối": "L3"} {
		if got, ok := b.ResolveOrdinal(in); !ok || got != want {
			t.Errorf("%q → %q %v", in, got, ok)
		}
	}
	if _, ok := b.ResolveOrdinal("căn thứ 9"); ok {
		t.Fatal("ngoài phạm vi phải không giải nghĩa được")
	}
	for _, nonOrdinal := range []string{"bắt đầu quy trình thế nào", "đầu tư bao nhiêu", "cuối tuần này họp lúc mấy giờ"} {
		if got, ok := b.ResolveOrdinal(nonOrdinal); ok {
			t.Errorf("%q must not match ordinal ref, got %q", nonOrdinal, got)
		}
	}
	b.NewSession()
	if _, ok := b.ResolveOrdinal("thứ 1"); ok || b.Slots["budget"] == nil {
		t.Fatal("NewSession: xóa refs, giữ slots")
	}
	b.FullReset()
	if len(b.Slots) != 0 {
		t.Fatal("FullReset phải xóa sạch")
	}
}

func TestStoreIsolation(t *testing.T) {
	s := NewStore()
	a, b := Key{"t1", "w", "u1"}, Key{"t2", "w", "u1"}
	s.With(a, func(x *Brief) { x.Apply("k", "v", SrcUserExplicit, 0, t0, nil) })
	s.With(b, func(x *Brief) {
		if len(x.Slots) != 0 {
			t.Error("rò brief giữa tenant")
		}
	})
	if s.With(Key{}, func(*Brief) {}) {
		t.Fatal("khóa rỗng phải bị từ chối")
	}
}

func TestBriefAdversarialCapsPIISmugglingAndConcurrency(t *testing.T) {
	b := New()
	pii := func(s string) bool { return strings.Contains(s, "090") || strings.Contains(s, "CCCD") }

	if o := b.Apply("0901234567", "preferred", SrcUserExplicit, 0, t0, pii); o.Kind != OutRejectedPII {
		t.Fatalf("PII smuggled in key must be rejected, got %+v", o)
	}
	if o := b.Apply(strings.Repeat("k", MaxKeyRunes+1), "ok", SrcUserExplicit, 0, t0, nil); o.Kind != OutIgnored {
		t.Fatalf("oversized key must be ignored, got %+v", o)
	}
	if o := b.Apply("k", strings.Repeat("v", MaxValueRunes+1), SrcUserExplicit, 0, t0, nil); o.Kind != OutIgnored {
		t.Fatalf("oversized value must be ignored, got %+v", o)
	}

	for i := 0; i < MaxSlots+10; i++ {
		o := b.Apply(fmt.Sprintf("slot_%02d", i), "val", SrcUserExplicit, 0, t0, nil)
		if i < MaxSlots && o.Kind != OutSet {
			t.Fatalf("slot %d should be set, got %+v", i, o)
		}
		if i >= MaxSlots && o.Kind != OutIgnored {
			t.Fatalf("slot %d beyond MaxSlots (%d) must be ignored, got %+v", i, MaxSlots, o)
		}
	}
	if len(b.Slots) != MaxSlots {
		t.Fatalf("expected exactly %d slots, got %d", MaxSlots, len(b.Slots))
	}

	b.Apply("slot_00", "new_val", SrcUserExplicit, 0, t0, nil)
	if len(b.Conflicts) != 1 {
		t.Fatalf("expected conflict on slot_00, got %+v", b.Conflicts)
	}
	b.ResolveConflict("slot_00", false, t0)
	if b.Slots["slot_00"].Value != "val" || len(b.Conflicts) != 0 {
		t.Fatalf("keep-old resolution failed: slot=%+v conflicts=%+v", b.Slots["slot_00"], b.Conflicts)
	}
	b.ResolveConflict("non_existent", true, t0)

	store := NewStore()
	k := Key{Tenant: "t1", Workspace: "w1", User: "u1"}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			store.With(k, func(x *Brief) {
				x.Apply(fmt.Sprintf("k_%d", idx), "v", SrcUserExplicit, 0, t0, nil)
				_ = x.Snapshot()
			})
		}(i)
	}
	wg.Wait()
	store.With(k, func(x *Brief) {
		if len(x.Slots) != 20 {
			t.Fatalf("expected 20 concurrent slots preserved, got %d", len(x.Slots))
		}
	})
}

func TestStudyCase_BatDauAndCuoiTuanAreNotOrdinals(t *testing.T) {
	refs := []string{"L1", "L2", "L3", "L4", "L5", "L6", "L7", "L8"}
	phrases := []string{
		"bắt đầu", "bat dau", "cuối tuần", "cuoi tuan",
		"bắt đầu từ tháng 3", "cuối tuần này đi xem nhà",
		"Bắt Đầu lại", "CUỐI TUẦN",
		"cuối tháng", "cuối năm", "đầu tháng sau", "đầu năm",
	}
	for _, p := range phrases {
		t.Run(p, func(t *testing.T) {
			b := New()
			b.SetResultRefs(refs)
			if got, ok := b.ResolveOrdinal(p); ok {
				t.Fatalf("%q must not resolve to an ordinal, got %q", p, got)
			}
		})
	}
}
