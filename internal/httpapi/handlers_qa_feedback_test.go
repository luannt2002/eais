package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
)

type stubQAFeedbackStore struct {
	stubWorkspaceStore
	rows map[string]storecontracts.QAFeedbackRow
}

func (s *stubQAFeedbackStore) ListQAFeedback(_ context.Context, _ contracts.TenantID, wid, aid, status string) ([]storecontracts.QAFeedbackRow, error) {
	out := []storecontracts.QAFeedbackRow{}
	for _, r := range s.rows {
		if r.WorkspaceID == wid && r.AgentID == aid && (status == "" || r.Status == status) {
			out = append(out, r)
		}
	}
	return out, nil
}

func (s *stubQAFeedbackStore) CreateQAFeedback(_ context.Context, tid contracts.TenantID, row storecontracts.QAFeedbackRow) (storecontracts.QAFeedbackRow, error) {
	if s.rows == nil {
		s.rows = map[string]storecontracts.QAFeedbackRow{}
	}
	row.TenantID = string(tid)
	row.FeedbackID = "019c0000-0000-7000-8000-000000000001"
	row.CreatedAt = time.Now().UTC()
	row.UpdatedAt = row.CreatedAt
	s.rows[row.FeedbackID] = row
	return row, nil
}

func (s *stubQAFeedbackStore) UpdateQAFeedback(_ context.Context, _ contracts.TenantID, wid, aid, fid string, patch storecontracts.QAFeedbackPatch) (storecontracts.QAFeedbackRow, bool, error) {
	r, ok := s.rows[fid]
	if !ok || r.WorkspaceID != wid || r.AgentID != aid {
		return storecontracts.QAFeedbackRow{}, false, nil
	}
	if patch.Comment != nil {
		r.Comment = *patch.Comment
	}
	if patch.Status != nil {
		r.Status = *patch.Status
	}
	if patch.HandlerNote != nil {
		r.HandlerNote = *patch.HandlerNote
	}
	s.rows[fid] = r
	return r, true, nil
}

func (s *stubQAFeedbackStore) DeleteQAFeedback(_ context.Context, _ contracts.TenantID, wid, aid, fid string) (int64, error) {
	r, ok := s.rows[fid]
	if !ok || r.WorkspaceID != wid || r.AgentID != aid {
		return 0, nil
	}
	delete(s.rows, fid)
	return 1, nil
}

func TestQAFeedbackCRUDLifecycle(t *testing.T) {
	base := newMemStore()
	appA := buildMinimalTenantApp(t, "tenant-alpha", base)
	appA.RT.Policy = policy.New(map[string]policy.RoleDef{
		"admin": {Capabilities: []string{policy.CapWorkspacesManage, policy.CapAgentsManage}, Scope: policy.ScopeAll, Level: 100},
	})
	st := &stubQAFeedbackStore{
		stubWorkspaceStore: stubWorkspaceStore{
			memStore: base,
			allowed:  map[string]bool{"ws1|u-adm": true},
		},
	}
	pr := contracts.Principal{
		TenantID: "tenant-alpha",
		ID:       "u-adm",
		Kind:     contracts.PrincipalUser,
		Roles:    []string{"admin"},
	}
	s := newServer(appA, map[string]contracts.Principal{"tok-adm": pr}, slog.New(slog.NewTextHandler(io.Discard, nil)))
	s.st = st

	createBody := `{"question":"Giá lẻ?","answer":"699000","verdict":"issue","category":"wrong_answer","severity":"P1","comment":"Cần nêu thêm khuyến mãi"}`
	req := httptest.NewRequest(http.MethodPost, "/v1/workspaces/ws1/agents/bot1/qa-feedback", bytes.NewBufferString(createBody))
	req.SetPathValue("id", "ws1")
	req.SetPathValue("agent_id", "bot1")
	rec := httptest.NewRecorder()
	s.qaFeedbackCreate(rec, req, pr)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create: expected 201, got %d: %s", rec.Code, rec.Body.String())
	}
	var created storecontracts.QAFeedbackRow
	if err := json.Unmarshal(rec.Body.Bytes(), &created); err != nil {
		t.Fatalf("unmarshal created: %v", err)
	}

	patchBody := `{"status":"fixed","handler_note":"Đã bổ sung khuyến mãi"}`
	reqPatch := httptest.NewRequest(http.MethodPatch, "/v1/workspaces/ws1/agents/bot1/qa-feedback/"+created.FeedbackID, bytes.NewBufferString(patchBody))
	reqPatch.SetPathValue("id", "ws1")
	reqPatch.SetPathValue("agent_id", "bot1")
	reqPatch.SetPathValue("feedback_id", created.FeedbackID)
	recPatch := httptest.NewRecorder()
	s.qaFeedbackUpdate(recPatch, reqPatch, pr)
	if recPatch.Code != http.StatusOK {
		t.Fatalf("patch: expected 200, got %d: %s", recPatch.Code, recPatch.Body.String())
	}

	reqDel := httptest.NewRequest(http.MethodDelete, "/v1/workspaces/ws1/agents/bot1/qa-feedback/"+created.FeedbackID, nil)
	reqDel.SetPathValue("id", "ws1")
	reqDel.SetPathValue("agent_id", "bot1")
	reqDel.SetPathValue("feedback_id", created.FeedbackID)
	recDel := httptest.NewRecorder()
	s.qaFeedbackDelete(recDel, reqDel, pr)
	if recDel.Code != http.StatusOK {
		t.Fatalf("delete: expected 200, got %d: %s", recDel.Code, recDel.Body.String())
	}
}
