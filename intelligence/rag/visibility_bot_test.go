package rag

import (
	"context"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestBotLevelScopeIsolationWithinSameWorkspace(t *testing.T) {
	wsID := "01a2a105-c58e-728b-b215-8a3a8ef4066b"
	botA := "01a2a105-c590-73da-9bdd-cb0c47b7e069"
	botB := "01a2a105-c590-7ece-b9d0-c08cfd61feaf"

	ix := NewMemoryIndex("enterprise-prod", []Document{
		{
			ID:     "doc-bot-a",
			Tenant: "enterprise-prod",
			Title:  "Bảng giá dịch vụ Spa",
			Body:   "Triệt lông nách giá lẻ 199.000đ và combo 10 buổi 1.199.000đ.",
			ACL:    []string{"admin"},
			Scope:  []string{"ws:" + wsID, "bot:" + botA, "url:https://docs.google.com/spreadsheets/d/abc"},
		},
		{
			ID:     "doc-bot-b",
			Tenant: "enterprise-prod",
			Title:  "Chính sách tuyển dụng nội bộ",
			Body:   "Mức lương kỹ thuật viên Spa khởi điểm 12.000.000đ mỗi tháng.",
			ACL:    []string{"admin"},
			Scope:  []string{"ws:" + wsID, "bot:" + botB},
		},
	})

	pr := contracts.Principal{
		ID:          "u-admin",
		TenantID:    "enterprise-prod",
		WorkspaceID: contracts.WorkspaceID(wsID),
		Roles:       []string{"admin"},
	}

	evA, err := ix.Retrieve(WithAgentID(context.Background(), botA), pr, "lương kỹ thuật viên", 5)
	if err != nil {
		t.Fatalf("retrieve botA: %v", err)
	}
	for _, e := range evA {
		if e.Source.DocumentID == "doc-bot-b" {
			t.Fatalf("botA leaked doc-bot-b from another bot in same workspace")
		}
	}

	evB, err := ix.Retrieve(WithAgentID(context.Background(), botB), pr, "lương kỹ thuật viên", 5)
	if err != nil {
		t.Fatalf("retrieve botB: %v", err)
	}
	if len(evB) == 0 || evB[0].Source.DocumentID != "doc-bot-b" {
		t.Fatalf("expected botB to retrieve doc-bot-b, got %+v", evB)
	}
}
