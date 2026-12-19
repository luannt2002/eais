package approvals

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestMemoryStoreLifecycleAndFourEyes(t *testing.T) {
	ctx := context.Background()
	st := NewMemoryStore(16)

	if _, err := st.Submit(ctx, "", "u1", "act", "sum", nil); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("empty tenant err = %v, want ErrInvalidInput", err)
	}

	rec, err := st.Submit(ctx, "tenant-a", "staff-1", "publish_config", "Publish v2", map[string]any{"v": 2})
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	if rec.Status != StatusPending {
		t.Fatalf("status = %s, want pending", rec.Status)
	}

	if _, err := st.Decide(ctx, "tenant-b", rec.ID, "admin-b", true, "cross"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("cross-tenant decide err = %v, want ErrNotFound", err)
	}

	if _, err := st.Decide(ctx, "tenant-a", rec.ID, "staff-1", true, "self"); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("self-approval err = %v, want ErrSelfApproval", err)
	}

	decided, err := st.Decide(ctx, "tenant-a", "  "+rec.ID+"  ", "admin-1", true, "ok")
	if err != nil {
		t.Fatalf("Decide approve with trimmed id: %v", err)
	}
	if decided.Status != StatusApproved || decided.DecidedBy != "admin-1" {
		t.Fatalf("unexpected decided record: %+v", decided)
	}

	if _, err := st.Decide(ctx, "tenant-a", rec.ID, "admin-2", false, "late"); !errors.Is(err, ErrAlreadyDecided) {
		t.Fatalf("double decide err = %v, want ErrAlreadyDecided", err)
	}

	list, err := st.List(ctx, contracts.TenantID("tenant-a"), "approved")
	if err != nil || len(list) != 1 || list[0].ID != rec.ID {
		t.Fatalf("List approved: len=%d err=%v", len(list), err)
	}
}

func TestMemoryStoreDeepClonesPayloadAndErrorReturns(t *testing.T) {
	st := NewMemoryStore(16)
	nested := map[string]any{"amount": 100}
	payload := map[string]any{
		"amount": 100,
		"items":  []any{nested},
	}
	rec, err := st.Submit(context.Background(), "acme", "Alice", "refund", "summary", payload)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	payload["amount"] = 9999
	nested["amount"] = 8888

	errRec, err := st.Decide(context.Background(), "acme", rec.ID, "alice", true, "self")
	if !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("expected ErrSelfApproval, got %v", err)
	}
	errRec.Payload["amount"] = 7777
	errRec.Payload["items"].([]any)[0].(map[string]any)["amount"] = 6666

	decided, err := st.Decide(context.Background(), "acme", rec.ID, "bob", true, "ok")
	if err != nil {
		t.Fatalf("Decide: %v", err)
	}
	*decided.DecidedAt = time.Unix(0, 0)

	list, err := st.List(context.Background(), "acme", "")
	if err != nil || len(list) != 1 {
		t.Fatalf("List: len=%d err=%v", len(list), err)
	}
	gotItem := list[0].Payload["items"].([]any)[0].(map[string]any)["amount"]
	if list[0].Payload["amount"] != 100 || gotItem != 100 || list[0].DecidedAt.Unix() == 0 {
		t.Fatalf("stored record mutated through returned clone: %+v", list[0])
	}
}

func TestMemoryStoreEvictionAndCanceledContext(t *testing.T) {
	st := NewMemoryStore(2)
	r1, _ := st.Submit(context.Background(), "acme", "u1", "a", "s1", nil)
	r2, _ := st.Submit(context.Background(), "acme", "u1", "a", "s2", nil)
	r3, _ := st.Submit(context.Background(), "acme", "u1", "a", "s3", nil)

	list, err := st.List(context.Background(), "acme", "")
	if err != nil || len(list) != 2 || list[0].ID != r3.ID || list[1].ID != r2.ID {
		t.Fatalf("expected newest two records [r3, r2], got %+v (r1=%s)", list, r1.ID)
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := st.Submit(ctx, "acme", "u1", "a", "s", nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on Submit, got %v", err)
	}
	if _, err := st.List(ctx, "acme", ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on List, got %v", err)
	}
	if _, err := st.Decide(ctx, "acme", r2.ID, "u2", true, ""); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected context.Canceled on Decide, got %v", err)
	}
}

func TestActionRegistryPrefixDispatch(t *testing.T) {
	reg := NewActionRegistry()
	reg.RegisterPrefix("tool.execute:", func(_ context.Context, _ contracts.Principal, _ Record, suffix string) (ActionResult, error) {
		return ActionResult{Output: "ran:" + suffix}, nil
	})
	res, matched, err := reg.Execute(context.Background(), contracts.Principal{ID: "admin"}, Record{Action: "tool.execute:crm_sync"})
	if err != nil || !matched || res.Output != "ran:crm_sync" {
		t.Fatalf("unexpected registry result: res=%+v matched=%v err=%v", res, matched, err)
	}
	if _, matched, err := reg.Execute(context.Background(), contracts.Principal{ID: "admin"}, Record{Action: "other:x"}); matched || err != nil {
		t.Fatalf("expected unmatched for other prefix, got matched=%v err=%v", matched, err)
	}
}
