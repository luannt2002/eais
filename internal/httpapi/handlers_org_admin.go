package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/keyvault"
	"github.com/luannt2002/eais/platform/pgstore"
)

type tenantMemberStore interface {
	ListTenantMembers(ctx context.Context, tenantID contracts.TenantID) ([]pgstore.TenantMemberRow, error)
	UpsertTenantMember(ctx context.Context, tenantID contracts.TenantID, m pgstore.TenantMemberRow) (pgstore.TenantMemberRow, error)
	DeleteTenantMember(ctx context.Context, tenantID contracts.TenantID, subject string) (int64, error)
}

type tenantMemberUpsertInput struct {
	Subject     string   `json:"sso_sub"`
	WorkspaceID string   `json:"workspace_id"`
	Roles       []string `json:"roles"`
	EntityScope string   `json:"entity_scope"`
	OrgUnitPath string   `json:"org_unit_path"`
	Status      string   `json:"status"`
}

type byokKeyStore interface {
	ListBYOKKeys(ctx context.Context, tenantID contracts.TenantID) ([]pgstore.BYOKKeyMeta, error)
	UpsertBYOKKey(ctx context.Context, tenantID contracts.TenantID, provider, label, ciphertext, last4, fingerprint, actor string) (pgstore.BYOKKeyMeta, error)
	DeleteBYOKKey(ctx context.Context, tenantID contracts.TenantID, provider string) (int64, error)
}

func (s *server) tenantMembersList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !a.RT.Policy.CheckCapability(pr, policy.CapMembersManage).Allowed {
		writeJSON(w, http.StatusForbidden, errBody{Error: "thiếu quyền members.manage để quản lý thành viên", Fault: contracts.FaultPolicy})
		return
	}
	ms, ok := any(s.st).(tenantMemberStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý thành viên", Fault: contracts.FaultCode})
		return
	}
	rows, err := ms.ListTenantMembers(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":       pr.TenantID,
		"members":         rows,
		"available_roles": a.RT.Policy.RoleNames(),
	})
}

func (s *server) tenantMembersUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() {
		writeJSON(w, http.StatusForbidden, errBody{Error: "token ủy quyền AI Agent không được quản lý thành viên tổ chức", Fault: contracts.FaultPolicy})
		return
	}
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để quản lý thành viên", Fault: contracts.FaultPolicy})
		return
	}
	ms, ok := any(s.st).(tenantMemberStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý thành viên", Fault: contracts.FaultCode})
		return
	}
	var in tenantMemberUpsertInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON thành viên không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	req := pgstore.TenantMemberRow{
		TenantID:    pr.TenantID,
		Subject:     in.Subject,
		WorkspaceID: in.WorkspaceID,
		Roles:       in.Roles,
		EntityScope: in.EntityScope,
		OrgUnitPath: in.OrgUnitPath,
		Status:      in.Status,
		UpdatedBy:   pr.ID,
	}
	if err := validateMemberUpsert(a.RT.Policy, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	targetLevel := a.RT.Policy.RoleLevel(contracts.Principal{Kind: contracts.PrincipalUser, Roles: req.Roles})
	if targetLevel > a.RT.Policy.RoleLevel(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không thể cấp vai trò có cấp độ cao hơn cấp độ hiện tại của bạn", Fault: contracts.FaultPolicy})
		return
	}
	saved, err := ms.UpsertTenantMember(r.Context(), pr.TenantID, req)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "member-"+saved.Subject, "member.upsert", map[string]any{
		"actor": pr.ID, "target": saved.Subject, "roles": saved.Roles, "status": saved.Status,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func validateMemberUpsert(pol policy.Policy, req *pgstore.TenantMemberRow) error {
	req.Subject = strings.TrimSpace(req.Subject)
	if req.Subject == "" {
		return errors.New("sso_sub không được rỗng")
	}
	status := strings.TrimSpace(req.Status)
	switch status {
	case "", "active":
		req.Status = "active"
	case "suspended":
		req.Status = "suspended"
	default:
		return errors.New("trạng thái thành viên không hợp lệ (chỉ chấp nhận active hoặc suspended)")
	}
	if len(req.Roles) == 0 {
		return errors.New("cần ít nhất 1 vai trò (roles)")
	}
	knownRoles := pol.RoleNames()
	seen := make(map[string]struct{}, len(req.Roles))
	cleaned := make([]string, 0, len(req.Roles))
	for _, raw := range req.Roles {
		role := strings.TrimSpace(raw)
		if role == "" {
			return errors.New("tên vai trò không được rỗng")
		}
		if len(knownRoles) > 0 {
			if _, ok := pol.Role(role); !ok {
				return fmt.Errorf("vai trò %q không tồn tại trong chính sách của tổ chức (hợp lệ: %s)", role, strings.Join(knownRoles, ", "))
			}
		}
		if _, dup := seen[role]; !dup {
			seen[role] = struct{}{}
			cleaned = append(cleaned, role)
		}
	}
	req.Roles = cleaned
	return nil
}

func (s *server) tenantMembersDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() {
		writeJSON(w, http.StatusForbidden, errBody{Error: "token ủy quyền AI Agent không được xóa thành viên tổ chức", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xóa thành viên", Fault: contracts.FaultPolicy})
		return
	}
	sub := strings.TrimSpace(r.PathValue("sub"))
	if sub == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu mã thành viên (sso_sub)", Fault: contracts.FaultInput})
		return
	}
	if sub == pr.ID {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không thể tự xóa chính tài khoản đang đăng nhập", Fault: contracts.FaultInput})
		return
	}
	ms, ok := any(s.st).(tenantMemberStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ xóa thành viên", Fault: contracts.FaultCode})
		return
	}
	n, err := ms.DeleteTenantMember(r.Context(), pr.TenantID, sub)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy thành viên trong tổ chức", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "member-del-"+sub, "member.delete", map[string]any{
		"actor": pr.ID, "target": sub,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "sso_sub": sub})
}

func byokKeyRingFromEnv() (*keyvault.KeyRing, []byte, error) {
	raw := strings.TrimSpace(os.Getenv("EAIS_BYOK_KEK"))
	if len(raw) < 32 {
		return nil, nil, errors.New("chưa cấu hình EAIS_BYOK_KEK (>= 32 ký tự) trên máy chủ")
	}
	keys := map[int]string{1: raw}
	active := 1
	if v2 := strings.TrimSpace(os.Getenv("EAIS_BYOK_KEK_V2")); len(v2) >= 32 {
		keys[2] = v2
		active = 2
	}
	ring, err := keyvault.NewKeyRing(active, keys)
	if err != nil {
		return nil, nil, err
	}
	pepper := strings.TrimSpace(os.Getenv("EAIS_BYOK_FINGERPRINT_KEY"))
	if pepper != "" {
		return ring, []byte(pepper), nil
	}
	derived := sha256.Sum256([]byte("eais:byok:fingerprint:v1:" + raw))
	return ring, derived[:], nil
}

func (s *server) byokKeysList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi (không ủy quyền) để xem khóa BYOK", Fault: contracts.FaultPolicy})
		return
	}
	bs, ok := any(s.st).(byokKeyStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khóa BYOK", Fault: contracts.FaultCode})
		return
	}
	_, _, kekErr := byokKeyRingFromEnv()
	rows, err := bs.ListBYOKKeys(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":   pr.TenantID,
		"kek_enabled": kekErr == nil,
		"keys":        rows,
	})
}

func (s *server) byokKeysUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi (không ủy quyền) để thêm/đổi khóa BYOK", Fault: contracts.FaultPolicy})
		return
	}
	bs, ok := any(s.st).(byokKeyStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khóa BYOK", Fault: contracts.FaultCode})
		return
	}
	ring, pepper, err := byokKeyRingFromEnv()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "dịch vụ mã hóa khóa BYOK chưa sẵn sàng (kiểm tra cấu hình KEK)", Fault: contracts.FaultCode})
		return
	}
	var req struct {
		Provider string `json:"provider"`
		Label    string `json:"label"`
		APIKey   string `json:"api_key"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON khóa BYOK không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	prov := strings.ToLower(strings.TrimSpace(req.Provider))
	apiKey := strings.TrimSpace(req.APIKey)
	if prov == "" || len(apiKey) < 8 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần provider và api_key hợp lệ (>= 8 ký tự)", Fault: contracts.FaultInput})
		return
	}
	aad := keyvault.BuildAAD(string(pr.TenantID), prov, "byok")
	ct, err := ring.Encrypt(apiKey, aad)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "mã hóa khóa BYOK thất bại", Fault: contracts.FaultCode})
		return
	}
	meta, err := bs.UpsertBYOKKey(r.Context(), pr.TenantID, prov, strings.TrimSpace(req.Label), ct, keyvault.Last4(apiKey), keyvault.Fingerprint([]byte(apiKey), pepper), pr.ID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "byok-"+prov, "byok.upsert", map[string]any{
		"actor": pr.ID, "provider": prov, "last4": meta.Last4,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, meta)
}

func (s *server) byokKeysDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi (không ủy quyền) để thu hồi khóa BYOK", Fault: contracts.FaultPolicy})
		return
	}
	prov := strings.ToLower(strings.TrimSpace(r.PathValue("provider")))
	if prov == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu tên provider", Fault: contracts.FaultInput})
		return
	}
	bs, ok := any(s.st).(byokKeyStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khóa BYOK", Fault: contracts.FaultCode})
		return
	}
	n, err := bs.DeleteBYOKKey(r.Context(), pr.TenantID, prov)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy khóa BYOK cho provider này", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "byok-del-"+prov, "byok.delete", map[string]any{
		"actor": pr.ID, "provider": prov,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "provider": prov})
}
