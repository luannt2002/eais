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

type workspaceStore interface {
	LookupMemberOrgPath(ctx context.Context, tenantID contracts.TenantID, subject string) (string, error)
	CanAccessWorkspace(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) (bool, error)
	GetWorkspaceStatus(ctx context.Context, tenantID contracts.TenantID, workspaceID string) (string, bool, error)
	GetWorkspaceMember(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string) (pgstore.WorkspaceMemberRow, bool, error)
	ListVisibleWorkspaces(ctx context.Context, tenantID contracts.TenantID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) ([]pgstore.WorkspaceRow, error)
	UpsertWorkspace(ctx context.Context, tenantID contracts.TenantID, w pgstore.WorkspaceRow) (pgstore.WorkspaceRow, error)
	DeleteWorkspace(ctx context.Context, tenantID contracts.TenantID, workspaceID string) (int64, error)
	ListWorkspaceMembers(ctx context.Context, tenantID contracts.TenantID, workspaceID string) ([]pgstore.WorkspaceMemberRow, error)
	UpsertWorkspaceMember(ctx context.Context, tenantID contracts.TenantID, workspaceID string, m pgstore.WorkspaceMemberRow) (pgstore.WorkspaceMemberRow, error)
	DeleteWorkspaceMember(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string) (int64, error)
}

type workspaceUpsertInput struct {
	WorkspaceID  string `json:"workspace_id"`
	Name         string `json:"name"`
	Description  string `json:"description"`
	OwnerOrgPath string `json:"owner_org_path"`
	Status       string `json:"status"`
}

type workspaceMemberUpsertInput struct {
	Subject     string   `json:"sso_sub"`
	Roles       []string `json:"roles"`
	CRUDRights  []string `json:"crud_rights"`
	EntityScope string   `json:"entity_scope"`
	OrgUnitPath string   `json:"org_unit_path"`
	Status      string   `json:"status"`
}

func (s *server) ensureWorkspaceAccess(ctx context.Context, ws workspaceStore, pr contracts.Principal, actorLevel int, wid string) bool {
	if s.fullAccess(pr) {
		return true
	}
	allowed, err := ws.CanAccessWorkspace(ctx, pr.TenantID, wid, pr.ID, actorLevel, "", false)
	return err == nil && allowed
}

func (s *server) workspacesList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{
			"tenant_id":        pr.TenantID,
			"actor_role_level": a.RT.Policy.RoleLevel(pr),
			"workspaces":       []pgstore.WorkspaceRow{},
		})
		return
	}
	orgPath, _ := ws.LookupMemberOrgPath(r.Context(), pr.TenantID, pr.ID)
	actorLevel := a.RT.Policy.RoleLevel(pr)
	rows, err := ws.ListVisibleWorkspaces(r.Context(), pr.TenantID, pr.ID, actorLevel, orgPath, s.fullAccess(pr))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":        pr.TenantID,
		"actor_role_level": actorLevel,
		"workspaces":       rows,
	})
}

func (s *server) workspacesUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý workspace", Fault: contracts.FaultCode})
		return
	}
	var in workspaceUpsertInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON workspace không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	wid := strings.TrimSpace(r.PathValue("id"))
	if wid == "" {
		wid = strings.TrimSpace(in.WorkspaceID)
	}
	actorLevel := a.RT.Policy.RoleLevel(pr)
	orgPath, _ := ws.LookupMemberOrgPath(r.Context(), pr.TenantID, pr.ID)
	ownerOrgPath := orgPath
	if s.fullAccess(pr) && strings.TrimSpace(in.OwnerOrgPath) != "" {
		ownerOrgPath = strings.TrimSpace(in.OwnerOrgPath)
	}
	row := pgstore.WorkspaceRow{
		WorkspaceID:    wid,
		Name:           in.Name,
		Description:    in.Description,
		OwnerOrgPath:   ownerOrgPath,
		OwnerRoleLevel: actorLevel,
		CreatorRoles:   pr.Roles,
		Status:         in.Status,
		CreatedBy:      pr.ID,
	}
	saved, err := ws.UpsertWorkspace(r.Context(), pr.TenantID, row)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "ws-"+saved.WorkspaceID, "workspace.upsert", map[string]any{
		"actor": pr.ID, "workspace_id": saved.WorkspaceID, "status": saved.Status, "owner_org_path": saved.OwnerOrgPath,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) workspacesDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý workspace", Fault: contracts.FaultCode})
		return
	}
	wid := strings.TrimSpace(r.PathValue("id"))
	if !s.ensureWorkspaceAccess(r.Context(), ws, pr, a.RT.Policy.RoleLevel(pr), wid) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền thao tác trên workspace này", Fault: contracts.FaultPolicy})
		return
	}
	n, err := ws.DeleteWorkspace(r.Context(), pr.TenantID, wid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy workspace", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "ws-del-"+wid, "workspace.delete", map[string]any{
		"actor": pr.ID, "workspace_id": wid,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "workspace_id": wid})
}

func (s *server) workspaceMembersList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"workspace_id": r.PathValue("id"), "members": []pgstore.WorkspaceMemberRow{}, "available_roles": a.RT.Policy.RoleNames()})
		return
	}
	wid := strings.TrimSpace(r.PathValue("id"))
	if !s.ensureWorkspaceAccess(r.Context(), ws, pr, a.RT.Policy.RoleLevel(pr), wid) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem thành viên của workspace này", Fault: contracts.FaultPolicy})
		return
	}
	rows, err := ws.ListWorkspaceMembers(r.Context(), pr.TenantID, wid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":       pr.TenantID,
		"workspace_id":    wid,
		"members":         rows,
		"available_roles": a.RT.Policy.RoleNames(),
	})
}

func (s *server) workspaceMembersUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thành viên workspace", Fault: contracts.FaultCode})
		return
	}
	wid := strings.TrimSpace(r.PathValue("id"))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền quản lý thành viên trên workspace này", Fault: contracts.FaultPolicy})
		return
	}
	if status, found, err := ws.GetWorkspaceStatus(r.Context(), pr.TenantID, wid); err == nil && found && status == "archived" {
		writeJSON(w, http.StatusConflict, errBody{Error: "workspace đang ở trạng thái lưu trữ (archived), hãy mở lại trước khi chỉnh sửa thành viên", Fault: contracts.FaultPolicy})
		return
	}
	var in workspaceMemberUpsertInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON thành viên workspace không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	validatedCRUD, err := policy.ValidateCRUDRights(in.CRUDRights)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if !s.fullAccess(pr) {
		callerRow, okMem, merr := ws.GetWorkspaceMember(r.Context(), pr.TenantID, wid, pr.ID)
		if merr != nil || !okMem || !policy.IsCRUDSubset(validatedCRUD, callerRow.CRUDRights) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không thể cấp quyền CRUD vượt quá quyền hiện tại của bạn trong workspace này", Fault: contracts.FaultPolicy})
			return
		}
	}
	known := a.RT.Policy.RoleNames()
	if len(known) > 0 {
		for _, role := range in.Roles {
			if _, exists := a.RT.Policy.Role(strings.TrimSpace(role)); !exists {
				writeJSON(w, http.StatusBadRequest, errBody{Error: "vai trò không tồn tại trong chính sách của tổ chức: " + role, Fault: contracts.FaultInput})
				return
			}
		}
	}
	targetPr := contracts.Principal{Kind: contracts.PrincipalUser, Roles: in.Roles}
	targetLevel := a.RT.Policy.RoleLevel(targetPr)
	if targetLevel > actorLevel {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không thể cấp vai trò có cấp độ cao hơn cấp độ hiện tại của bạn", Fault: contracts.FaultPolicy})
		return
	}
	row := pgstore.WorkspaceMemberRow{
		Subject:     in.Subject,
		Roles:       in.Roles,
		RoleLevel:   targetLevel,
		CRUDRights:  in.CRUDRights,
		EntityScope: in.EntityScope,
		OrgUnitPath: in.OrgUnitPath,
		Status:      in.Status,
		UpdatedBy:   pr.ID,
	}
	saved, err := ws.UpsertWorkspaceMember(r.Context(), pr.TenantID, wid, row)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "ws-mem-"+wid+"-"+saved.Subject, "workspace.member_upsert", map[string]any{
		"actor": pr.ID, "workspace_id": wid, "target": saved.Subject, "roles": saved.Roles, "crud_rights": saved.CRUDRights, "status": saved.Status,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) workspaceMembersDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ws, ok := any(s.st).(workspaceStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thành viên workspace", Fault: contracts.FaultCode})
		return
	}
	wid := strings.TrimSpace(r.PathValue("id"))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền quản lý thành viên trên workspace này", Fault: contracts.FaultPolicy})
		return
	}
	if status, found, err := ws.GetWorkspaceStatus(r.Context(), pr.TenantID, wid); err == nil && found && status == "archived" {
		writeJSON(w, http.StatusConflict, errBody{Error: "workspace đang ở trạng thái lưu trữ (archived), hãy mở lại trước khi gỡ thành viên", Fault: contracts.FaultPolicy})
		return
	}
	sub := strings.TrimSpace(r.PathValue("sub"))
	if sub == pr.ID {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không thể tự gỡ chính mình khỏi workspace", Fault: contracts.FaultInput})
		return
	}
	if targetRow, found, err := ws.GetWorkspaceMember(r.Context(), pr.TenantID, wid, sub); err == nil && found && targetRow.RoleLevel > actorLevel {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không thể gỡ thành viên có cấp độ vai trò cao hơn bạn", Fault: contracts.FaultPolicy})
		return
	}
	n, err := ws.DeleteWorkspaceMember(r.Context(), pr.TenantID, wid, sub)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy thành viên trong workspace", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "ws-mem-del-"+wid+"-"+sub, "workspace.member_delete", map[string]any{
		"actor": pr.ID, "workspace_id": wid, "target": sub,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "workspace_id": wid, "sso_sub": sub})
}
