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

type rbacOrgUnitStore interface {
	ListOrgUnits(ctx context.Context, tenantID contracts.TenantID) ([]pgstore.OrgUnitRow, error)
	UpsertOrgUnit(ctx context.Context, tenantID contracts.TenantID, u pgstore.OrgUnitRow) (pgstore.OrgUnitRow, error)
	DeleteOrgUnit(ctx context.Context, tenantID contracts.TenantID, unitID string) (int64, error)
}

type rbacShareStore interface {
	ListResourceShares(ctx context.Context, tenantID contracts.TenantID, resourceType, resourceID string) ([]pgstore.ResourceShareRow, error)
	ListSharesForGrantee(ctx context.Context, tenantID contracts.TenantID, granteeSub, resourceType, resourceID string) ([]pgstore.ResourceShareRow, error)
	UpsertResourceShare(ctx context.Context, tenantID contracts.TenantID, sh pgstore.ResourceShareRow) (pgstore.ResourceShareRow, error)
	DeleteResourceShare(ctx context.Context, tenantID contracts.TenantID, shareID string) (int64, error)
}

type orgUnitUpsertInput struct {
	UnitID            string `json:"unit_id"`
	Name              string `json:"name"`
	ParentID          string `json:"parent_id"`
	MaterializedPath  string `json:"materialized_path"`
	SubordinateAccess string `json:"subordinate_access"`
}

type resourceShareUpsertInput struct {
	ShareID      string     `json:"share_id"`
	ResourceType string     `json:"resource_type"`
	ResourceID   string     `json:"resource_id"`
	GranteeSub   string     `json:"grantee_sub"`
	AccessLevel  string     `json:"access_level"`
	ExpiresAt    *time.Time `json:"expires_at"`
	Reason       string     `json:"reason"`
}

type explainRecordRequest struct {
	ResourceType      string `json:"resource_type"`
	ResourceID        string `json:"resource_id"`
	RequiredCap       string `json:"required_cap,omitempty"`
	RequiredLevel     string `json:"required_level,omitempty"`
	OwnerID           string `json:"owner_id,omitempty"`
	ActorOrgPath      string `json:"actor_org_path,omitempty"`
	OwnerOrgPath      string `json:"owner_org_path,omitempty"`
	SubordinateAccess string `json:"subordinate_access,omitempty"`
}

func (s *server) rbacOrgUnitsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(rbacOrgUnitStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "units": []pgstore.OrgUnitRow{}})
		return
	}
	rows, err := st.ListOrgUnits(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "units": rows})
}

func (s *server) rbacOrgUnitsUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	st, ok := any(s.st).(rbacOrgUnitStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ cây đơn vị tổ chức", Fault: contracts.FaultCode})
		return
	}
	var in orgUnitUpsertInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON đơn vị tổ chức không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	row := pgstore.OrgUnitRow{
		UnitID:            in.UnitID,
		Name:              in.Name,
		ParentID:          in.ParentID,
		MaterializedPath:  in.MaterializedPath,
		SubordinateAccess: in.SubordinateAccess,
		UpdatedBy:         pr.ID,
	}
	saved, err := st.UpsertOrgUnit(r.Context(), pr.TenantID, row)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "org-unit-"+saved.UnitID, "rbac.org_unit_upsert", map[string]any{
		"actor": pr.ID, "unit_id": saved.UnitID, "path": saved.MaterializedPath, "subordinate_access": saved.SubordinateAccess,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) rbacOrgUnitsDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	st, ok := any(s.st).(rbacOrgUnitStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ cây đơn vị tổ chức", Fault: contracts.FaultCode})
		return
	}
	uid := strings.TrimSpace(r.PathValue("id"))
	n, err := st.DeleteOrgUnit(r.Context(), pr.TenantID, uid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy đơn vị tổ chức", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "org-unit-del-"+uid, "rbac.org_unit_delete", map[string]any{
		"actor": pr.ID, "unit_id": uid,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "unit_id": uid})
}

func (s *server) rbacSharesList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(rbacShareStore)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "shares": []pgstore.ResourceShareRow{}})
		return
	}
	q := r.URL.Query()
	rows, err := st.ListResourceShares(r.Context(), pr.TenantID, q.Get("resource_type"), q.Get("resource_id"))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !s.fullAccess(pr) {
		filtered := make([]pgstore.ResourceShareRow, 0, len(rows))
		for _, row := range rows {
			if row.GranteeSub == pr.ID || row.GrantedBy == pr.ID {
				filtered = append(filtered, row)
			}
		}
		rows = filtered
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "shares": rows})
}

func (s *server) rbacSharesUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	st, ok := any(s.st).(rbacShareStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ chia sẻ tài nguyên", Fault: contracts.FaultCode})
		return
	}
	var in resourceShareUpsertInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON chia sẻ tài nguyên không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	row := pgstore.ResourceShareRow{
		ShareID:      in.ShareID,
		ResourceType: in.ResourceType,
		ResourceID:   in.ResourceID,
		GranteeSub:   in.GranteeSub,
		AccessLevel:  in.AccessLevel,
		ExpiresAt:    in.ExpiresAt,
		GrantedBy:    pr.ID,
		Reason:       in.Reason,
	}
	saved, err := st.UpsertResourceShare(r.Context(), pr.TenantID, row)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "share-"+saved.ShareID, "rbac.share_upsert", map[string]any{
		"actor": pr.ID, "share_id": saved.ShareID, "resource": saved.ResourceType + ":" + saved.ResourceID, "grantee": saved.GranteeSub, "level": saved.AccessLevel,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) rbacSharesDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	st, ok := any(s.st).(rbacShareStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ chia sẻ tài nguyên", Fault: contracts.FaultCode})
		return
	}
	sid := strings.TrimSpace(r.PathValue("id"))
	n, err := st.DeleteResourceShare(r.Context(), pr.TenantID, sid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy bản ghi chia sẻ", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "share-del-"+sid, "rbac.share_delete", map[string]any{
		"actor": pr.ID, "share_id": sid,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "share_id": sid})
}

func (s *server) rbacExplainRecord(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var req explainRecordRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON giải thích quyền không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	reqLvl, ok := policy.ParseAccessLevel(req.RequiredLevel)
	if !ok || reqLvl == policy.AccessNone {
		reqLvl = policy.AccessRead
	}
	subLvl, _ := policy.ParseAccessLevel(req.SubordinateAccess)
	var grants []policy.ManualShareGrant
	if st, ok := any(s.st).(rbacShareStore); ok && strings.TrimSpace(req.ResourceType) != "" && strings.TrimSpace(req.ResourceID) != "" {
		if rows, err := st.ListSharesForGrantee(r.Context(), pr.TenantID, pr.ID, req.ResourceType, req.ResourceID); err == nil {
			for _, row := range rows {
				if lvl, valid := policy.ParseAccessLevel(row.AccessLevel); valid {
					grants = append(grants, policy.ManualShareGrant{
						GranteeSub: row.GranteeSub,
						Level:      lvl,
						ExpiresAt:  row.ExpiresAt,
					})
				}
			}
		}
	}
	actorOrgPath := strings.TrimSpace(req.ActorOrgPath)
	if !s.fullAccess(pr) {
		actorOrgPath = ""
		if checker, ok := any(s.st).(workspaceAccessChecker); ok {
			if p, err := checker.LookupMemberOrgPath(r.Context(), pr.TenantID, pr.ID); err == nil {
				actorOrgPath = p
			}
		}
	}
	dec := a.RT.Policy.EvaluateRecordAccess(policy.RecordAccessInput{
		Principal:         pr,
		RequiredCap:       strings.TrimSpace(req.RequiredCap),
		RequiredLevel:     reqLvl,
		OwnerID:           strings.TrimSpace(req.OwnerID),
		ActorOrgPath:      actorOrgPath,
		OwnerOrgPath:      strings.TrimSpace(req.OwnerOrgPath),
		SubordinateAccess: subLvl,
		ManualShares:      grants,
		Now:               time.Now().UTC(),
	})
	writeJSON(w, http.StatusOK, dec)
}
