package approvals

import (
	"context"
	"errors"
	"testing"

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

	decided, err := st.Decide(ctx, "tenant-a", rec.ID, "admin-1", true, "ok")
	if err != nil {
		t.Fatalf("Decide approve: %v", err)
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

func TestMemoryStoreClonesPayloadAndCaseInsensitiveSelfApproval(t *testing.T) {
	st := NewMemoryStore(16)
	payload := map[string]any{"amount": 100}
	rec, err := st.Submit(context.Background(), "acme", "Alice", "refund", "summary", payload)
	if err != nil {
		t.Fatalf("Submit: %v", err)
	}
	payload["amount"] = 9999
	list, err := st.List(context.Background(), "acme", "")
	if err != nil || len(list) != 1 || list[0].Payload["amount"] != 100 {
		t.Fatalf("expected stored payload to remain isolated from caller mutation, got %+v", list)
	}
	if _, err := st.Decide(context.Background(), "acme", rec.ID, "alice", true, "self"); !errors.Is(err, ErrSelfApproval) {
		t.Fatalf("expected ErrSelfApproval for case-variant approver, got %v", err)
	}
}
