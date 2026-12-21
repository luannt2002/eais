package pg

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/brief"
)

func uniqueTenant(prefix string) string { return prefix + "-" + uuid.NewString()[:8] }

func TestBriefStoreRoundTripAndTenantIsolation(t *testing.T) {
	s := openForTx(t, 4)
	bs := s.BriefStore()
	ctx := context.Background()
	a := brief.Key{Tenant: uniqueTenant("bra"), Workspace: "w1", User: "u1"}
	b := brief.Key{Tenant: uniqueTenant("brb"), Workspace: "w1", User: "u1"}
	now := time.Now()
	err := bs.Update(ctx, a, func(x *brief.Brief) error {
		x.Apply(brief.SlotAmountVND, "12000000", brief.SrcUserExplicit, time.Hour, now, nil)
		x.SetResultRefs([]string{"R1", "R2"})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	got, err := bs.View(ctx, a)
	if err != nil || got.Slots[brief.SlotAmountVND].Value != "12000000" || len(got.LastResultRefs) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	other, err := bs.View(ctx, b)
	if err != nil || len(other.Slots) != 0 {
		t.Fatalf("tenant khác không được thấy brief: %+v %v", other, err)
	}
	var visible int
	if err := s.db.Pool().QueryRow(ctx, "SELECT count(*) FROM eais_working_briefs").Scan(&visible); err != nil || visible != 0 {
		t.Fatalf("không có GUC tenant thì RLS phải trả 0 dòng, got %d err=%v", visible, err)
	}
	if err := bs.Remove(ctx, a); err != nil {
		t.Fatal(err)
	}
	got, _ = bs.View(ctx, a)
	if len(got.Slots) != 0 {
		t.Fatal("Remove phải xóa brief")
	}
	if _, err := bs.View(ctx, brief.Key{}); !errors.Is(err, brief.ErrBadKey) {
		t.Fatalf("khóa rỗng phải bị từ chối: %v", err)
	}
}

func TestBriefStoreConcurrentUpdatesDoNotLoseWrites(t *testing.T) {
	s := openForTx(t, 8)
	bs := s.BriefStore()
	ctx := context.Background()
	k := brief.Key{Tenant: uniqueTenant("brc"), Workspace: "", User: "u1"}
	const n = 30
	var wg sync.WaitGroup
	var failed int32
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			err := bs.Update(ctx, k, func(x *brief.Brief) error {
				x.Apply("k"+strconv.Itoa(i), "v", brief.SrcUserExplicit, 0, time.Now(), nil)
				return nil
			})
			if err != nil {
				atomic.AddInt32(&failed, 1)
			}
		}(i)
	}
	wg.Wait()
	got, _ := bs.View(ctx, k)
	if failed != 0 || len(got.Slots) != n {
		t.Fatalf("mất ghi: failed=%d slots=%d want %d", failed, len(got.Slots), n)
	}
	_ = bs.Remove(ctx, k)
}

func TestConfirmTokenStoreConsumeOnceAndTenantScoped(t *testing.T) {
	s := openForTx(t, 8)
	cs := s.ConfirmTokenStore()
	ctx := context.Background()
	tenant := uniqueTenant("cta")
	rec := approvals.TokenRecord{Tenant: tenant, Nonce: "n-" + uuid.NewString()[:8], User: "u1", Action: "book", Expires: time.Now().Add(time.Minute)}
	if err := cs.Put(ctx, rec); err != nil {
		t.Fatal(err)
	}
	if _, err := cs.Consume(ctx, uniqueTenant("ctb"), rec.Nonce); !errors.Is(err, approvals.ErrUnknown) {
		t.Fatalf("tenant khác không được tiêu thụ token: %v", err)
	}
	var ok int32
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := cs.Consume(ctx, tenant, rec.Nonce); err == nil {
				atomic.AddInt32(&ok, 1)
			}
		}()
	}
	wg.Wait()
	if ok != 1 {
		t.Fatalf("đúng 1 lần tiêu thụ thành công, got %d", ok)
	}
}

func TestConfirmTokenServiceOnPostgres(t *testing.T) {
	s := openForTx(t, 4)
	secret := []byte("0123456789abcdef0123456789abcdef")
	var events []string
	svc, err := approvals.NewConfirmServiceWithStore(secret, time.Minute, nil, func(e approvals.ConfirmEvent) { events = append(events, e.Kind) }, s.ConfirmTokenStore())
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	bind := approvals.ConfirmBinding{Tenant: uniqueTenant("cts"), User: "u1", Action: "send", Params: map[string]any{"to": "L1", "slot": "09:00"}}
	tok, _, err := svc.Issue(ctx, bind)
	if err != nil {
		t.Fatal(err)
	}
	edited := bind
	edited.Params = map[string]any{"to": "L1", "slot": "15:00"}
	if err := svc.Redeem(ctx, tok, edited); !errors.Is(err, approvals.ErrParamsChanged) {
		t.Fatalf("sửa tham số phải bị từ chối: %v", err)
	}
	if err := svc.Redeem(ctx, tok, bind); !errors.Is(err, approvals.ErrUnknown) {
		t.Fatalf("token đã bị hủy sau khi sửa: %v", err)
	}
	tok2, _, _ := svc.Issue(ctx, bind)
	if err := svc.Redeem(ctx, tok2, bind); err != nil {
		t.Fatal(err)
	}
	if err := svc.Redeem(ctx, tok2, bind); !errors.Is(err, approvals.ErrUnknown) {
		t.Fatalf("replay phải bị chặn: %v", err)
	}
	if fmt.Sprint(events) != "[issued rejected_params_changed rejected_replay issued redeemed rejected_replay]" {
		t.Fatalf("audit: %v", events)
	}
}
