package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type scopedAgentKeyStore interface {
	CreateScopedAgentKey(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, ownerSub, name string, scopes []string) (pgstore.CreatedAgentKey, error)
	ListScopedAgentKeys(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) ([]pgstore.AgentKeyMeta, error)
	RevokeScopedAgentKey(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, keyID string) (int64, error)
}

type scopedKeyCreateInput struct {
	Name   string   `json:"name"`
	Scopes []string `json:"scopes"`
}

func (s *server) scopedAgentKeysList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, false)
	if !ok {
		return
	}
	ks, okKS := any(s.st).(scopedAgentKeyStore)
	if !okKS {
		writeJSON(w, http.StatusOK, map[string]any{
			"tenant_id":    pr.TenantID,
			"workspace_id": ag.WorkspaceID,
			"agent_id":     ag.AgentID,
			"keys":         []pgstore.AgentKeyMeta{},
		})
		return
	}
	rows, err := ks.ListScopedAgentKeys(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    pr.TenantID,
		"workspace_id": ag.WorkspaceID,
		"agent_id":     ag.AgentID,
		"keys":         rows,
	})
}

func (s *server) scopedAgentKeysCreate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, true)
	if !ok {
		return
	}
	ks, okKS := any(s.st).(scopedAgentKeyStore)
	if !okKS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ xuất API Key cho Bot", Fault: contracts.FaultCode})
		return
	}
	var in scopedKeyCreateInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON tạo API Key không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	scopes, err := policy.ValidateCRUDRights(in.Scopes)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if !policy.IsCRUDSubset(scopes, ag.CRUDRights) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "quyền của API Key không được vượt quá quyền CRUD của chính con Bot này", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) {
		callerCRUD, okMem := s.callerWorkspaceCRUD(r.Context(), pr, ag.WorkspaceID)
		if !okMem || !policy.IsCRUDSubset(scopes, callerCRUD) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "quyền của API Key vượt quá quyền hiện tại của bạn trong workspace", Fault: contracts.FaultPolicy})
			return
		}
	}
	created, err := ks.CreateScopedAgentKey(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID, pr.ID, in.Name, scopes)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-key-"+ag.AgentID+"-"+created.ID, "agent.key.create", map[string]any{
		"actor": pr.ID, "workspace_id": ag.WorkspaceID, "agent_id": ag.AgentID, "key_id": created.ID, "scopes": created.Scopes,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, created)
}

func (s *server) scopedAgentKeysRevoke(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, true)
	if !ok {
		return
	}
	ks, okKS := any(s.st).(scopedAgentKeyStore)
	if !okKS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thu hồi API Key của Bot", Fault: contracts.FaultCode})
		return
	}
	kid := strings.TrimSpace(r.PathValue("key_id"))
	if kid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu mã API Key (key_id)", Fault: contracts.FaultInput})
		return
	}
	n, err := ks.RevokeScopedAgentKey(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID, kid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy API Key đang hoạt động trên Bot này", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-key-rev-"+ag.AgentID+"-"+kid, "agent.key.revoke", map[string]any{
		"actor": pr.ID, "workspace_id": ag.WorkspaceID, "agent_id": ag.AgentID, "key_id": kid,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "workspace_id": ag.WorkspaceID, "agent_id": ag.AgentID, "key_id": kid})
}
