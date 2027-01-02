package documents

import (
	"context"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestEmptyACLFailClosed(t *testing.T) {
	docs := []Document{
		{
			ID:            "DOC-OPEN",
			Tenant:        "t1",
			Title:         "Public SOP",
			Body:          "1. Check fuel gauge daily.",
			ACL:           []string{"staff"},
			Version:       1,
			Status:        StatusApproved,
			EffectiveFrom: "2025-01-01",
		},
		{
			ID:            "DOC-NO-ACL",
			Tenant:        "t1",
			Title:         "Unassigned Draft SOP",
			Body:          "1. Check fuel gauge daily secret.",
			ACL:           nil,
			Version:       1,
			Status:        StatusApproved,
			EffectiveFrom: "2025-01-01",
		},
	}
	ix := NewCorpusIndex("t1", docs)
	ix.Now = func() time.Time { return time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC) }
	pr := contracts.Principal{ID: "u1", TenantID: "t1", Roles: []string{"staff", "admin"}}

	ev, err := ix.Retrieve(context.Background(), pr, "check fuel gauge daily", 5)
	if err != nil {
		t.Fatalf("Retrieve error: %v", err)
	}
	if len(ev) != 1 || ev[0].Source.DocumentID != "DOC-OPEN" {
		t.Fatalf("empty ACL doc must fail-closed; got %+v", ev)
	}
}
