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

type agentStore interface {
	ListVisibleAgents(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string, actorRoleLevel int, fullScope bool) ([]pgstore.AgentRow, error)
	GetAgent(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) (pgstore.AgentRow, bool, error)
	UpsertAgent(ctx context.Context, tenantID contracts.TenantID, a pgstore.AgentRow) (pgstore.AgentRow, error)
	DeleteAgent(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) (int64, error)
}

type agentCreateInput struct {
	AgentID       string                      `json:"agent_id"`
	Name          string                      `json:"name"`
	Description   string                      `json:"description"`
	AgentType     string                      `json:"agent_type"`
	SystemPrompt  string                      `json:"system_prompt"`
	CRUDRights    []string                    `json:"crud_rights"`
	HarnessConfig *pgstore.AgentHarnessConfig `json:"harness_config"`
}

type agentUpdateInput struct {
	Name          *string                     `json:"name"`
	Description   *string                     `json:"description"`
	SystemPrompt  *string                     `json:"system_prompt"`
	CRUDRights    []string                    `json:"crud_rights"`
	HarnessConfig *pgstore.AgentHarnessConfig `json:"harness_config"`
	Status        *string                     `json:"status"`
}

var allCRUDRights = []string{"create", "read", "update", "delete", "export"}

func (s *server) callerWorkspaceCRUD(ctx context.Context, pr contracts.Principal, wid string) ([]string, bool) {
	if s.fullAccess(pr) {
		return allCRUDRights, true
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		return nil, false
	}
	mem, found, err := ws.GetWorkspaceMember(ctx, pr.TenantID, wid, pr.ID)
	if err != nil || !found || mem.Status == "suspended" {
		return nil, false
	}
	return mem.CRUDRights, true
}

func (s *server) agentsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem danh sách Bot của workspace này", Fault: contracts.FaultPolicy})
			return
		}
	}
	callerCRUD, _ := s.callerWorkspaceCRUD(r.Context(), pr, wid)
	as, okAS := any(s.st).(agentStore)
	if !okAS {
		writeJSON(w, http.StatusOK, map[string]any{
			"tenant_id":          pr.TenantID,
			"workspace_id":       wid,
			"caller_crud_rights": callerCRUD,
			"agents":             []pgstore.AgentRow{},
		})
		return
	}
	rows, err := as.ListVisibleAgents(r.Context(), pr.TenantID, wid, pr.ID, actorLevel, s.fullAccess(pr))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":          pr.TenantID,
		"workspace_id":       wid,
		"caller_crud_rights": callerCRUD,
		"agents":             rows,
	})
}

func (s *server) agentsCreate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	as, okAS := any(s.st).(agentStore)
	if !okAS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý Bot", Fault: contracts.FaultCode})
		return
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền tạo Bot trong workspace này", Fault: contracts.FaultPolicy})
			return
		}
		if status, found, err := ws.GetWorkspaceStatus(r.Context(), pr.TenantID, wid); err == nil && found && status == "archived" {
			writeJSON(w, http.StatusConflict, errBody{Error: "workspace đang ở trạng thái lưu trữ (archived), không thể tạo Bot mới", Fault: contracts.FaultPolicy})
			return
		}
	}
	var in agentCreateInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON khởi tạo Bot không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if _, validType := contracts.ParseAgentType(in.AgentType); !validType {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "agent_type bắt buộc thuộc: rag_chatbot, db_analyst", Fault: contracts.FaultInput})
		return
	}
	validatedCRUD, err := policy.ValidateCRUDRights(in.CRUDRights)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if !s.fullAccess(pr) {
		callerCRUD, okMem := s.callerWorkspaceCRUD(r.Context(), pr, wid)
		if !okMem || !policy.IsCRUDSubset(validatedCRUD, callerCRUD) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không thể cấp quyền CRUD cho Bot vượt quá quyền hiện tại của bạn trong workspace", Fault: contracts.FaultPolicy})
			return
		}
	}
	var harness pgstore.AgentHarnessConfig
	if in.HarnessConfig != nil {
		harness = *in.HarnessConfig
	}
	row := pgstore.AgentRow{
		WorkspaceID:    wid,
		AgentID:        in.AgentID,
		Name:           in.Name,
		Description:    in.Description,
		AgentType:      in.AgentType,
		SystemPrompt:   in.SystemPrompt,
		HarnessConfig:  harness,
		CRUDRights:     validatedCRUD,
		Status:         "draft",
		OwnerSub:       pr.ID,
		OwnerRoleLevel: actorLevel,
	}
	saved, err := as.UpsertAgent(r.Context(), pr.TenantID, row)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-new-"+wid+"-"+saved.AgentID, "agent.create", map[string]any{
		"actor": pr.ID, "workspace_id": wid, "agent_id": saved.AgentID, "agent_type": saved.AgentType, "crud_rights": saved.CRUDRights,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) agentsUpdate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	as, okAS := any(s.st).(agentStore)
	if !okAS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý Bot", Fault: contracts.FaultCode})
		return
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	aid := strings.ToLower(strings.TrimSpace(r.PathValue("agent_id")))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền sửa Bot trong workspace này", Fault: contracts.FaultPolicy})
			return
		}
		if status, found, err := ws.GetWorkspaceStatus(r.Context(), pr.TenantID, wid); err == nil && found && status == "archived" {
			writeJSON(w, http.StatusConflict, errBody{Error: "workspace đang ở trạng thái lưu trữ (archived), không thể cập nhật Bot", Fault: contracts.FaultPolicy})
			return
		}
	}
	existing, found, err := as.GetAgent(r.Context(), pr.TenantID, wid, aid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy Bot trong workspace", Fault: contracts.FaultData})
		return
	}
	if !s.fullAccess(pr) && existing.OwnerSub != pr.ID && existing.OwnerRoleLevel >= actorLevel {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không thể sửa Bot của thành viên có cấp độ ngang hoặc cao hơn bạn", Fault: contracts.FaultPolicy})
		return
	}
	var in agentUpdateInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON cập nhật Bot không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if in.Name != nil {
		existing.Name = *in.Name
	}
	if in.Description != nil {
		existing.Description = *in.Description
	}
	if in.SystemPrompt != nil {
		existing.SystemPrompt = *in.SystemPrompt
	}
	if in.Status != nil {
		nextStatus, okStatus := contracts.ParseAgentStatus(*in.Status)
		if !okStatus {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "trạng thái Bot phải thuộc: draft, active, paused, archived", Fault: contracts.FaultInput})
			return
		}
		if nextStatus == contracts.AgentStatusActive && existing.Status != string(contracts.AgentStatusActive) {
			if rerr := s.verifyAgentReadiness(r.Context(), pr.TenantID, wid, aid, existing.AgentType); rerr != nil {
				writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: rerr.Error(), Fault: contracts.FaultInput})
				return
			}
		}
		existing.Status = string(nextStatus)
	}
	if in.HarnessConfig != nil {
		existing.HarnessConfig = *in.HarnessConfig
	}
	if in.CRUDRights != nil {
		validatedCRUD, verr := policy.ValidateCRUDRights(in.CRUDRights)
		if verr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: verr.Error(), Fault: contracts.FaultInput})
			return
		}
		if !s.fullAccess(pr) {
			callerCRUD, okMem := s.callerWorkspaceCRUD(r.Context(), pr, wid)
			if !okMem || !policy.IsCRUDSubset(validatedCRUD, callerCRUD) {
				writeJSON(w, http.StatusForbidden, errBody{Error: "không thể cấp quyền CRUD cho Bot vượt quá quyền hiện tại của bạn trong workspace", Fault: contracts.FaultPolicy})
				return
			}
		}
		existing.CRUDRights = validatedCRUD
	}
	saved, err := as.UpsertAgent(r.Context(), pr.TenantID, existing)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-upd-"+wid+"-"+saved.AgentID, "agent.update", map[string]any{
		"actor": pr.ID, "workspace_id": wid, "agent_id": saved.AgentID, "status": saved.Status, "crud_rights": saved.CRUDRights,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) agentsDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	as, okAS := any(s.st).(agentStore)
	if !okAS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý Bot", Fault: contracts.FaultCode})
		return
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	aid := strings.ToLower(strings.TrimSpace(r.PathValue("agent_id")))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xóa Bot trong workspace này", Fault: contracts.FaultPolicy})
			return
		}
		if status, found, err := ws.GetWorkspaceStatus(r.Context(), pr.TenantID, wid); err == nil && found && status == "archived" {
			writeJSON(w, http.StatusConflict, errBody{Error: "workspace đang ở trạng thái lưu trữ (archived), không thể xóa Bot", Fault: contracts.FaultPolicy})
			return
		}
	}
	existing, found, err := as.GetAgent(r.Context(), pr.TenantID, wid, aid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy Bot trong workspace", Fault: contracts.FaultData})
		return
	}
	if !s.fullAccess(pr) && existing.OwnerSub != pr.ID && existing.OwnerRoleLevel >= actorLevel {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không thể xóa Bot của thành viên có cấp độ ngang hoặc cao hơn bạn", Fault: contracts.FaultPolicy})
		return
	}
	if _, err := as.DeleteAgent(r.Context(), pr.TenantID, wid, aid); err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-del-"+wid+"-"+aid, "agent.delete", map[string]any{
		"actor": pr.ID, "workspace_id": wid, "agent_id": aid,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "workspace_id": wid, "agent_id": aid})
}
