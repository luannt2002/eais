package httpapi

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type modelPricingStore interface {
	ListModelPricing(ctx context.Context) ([]pgstore.ModelPricing, error)
	UpsertModelPricing(ctx context.Context, p pgstore.ModelPricing) error
}

func (s *server) governanceComplianceExport(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok || !a.RT.Policy.CheckCapability(pr, policy.CapComplianceExport).Allowed {
		writeJSON(w, http.StatusForbidden, errBody{Error: "thiếu quyền compliance.export để xuất gói bằng chứng kiểm toán", Fault: contracts.FaultPolicy})
		return
	}
	if s.auditChain == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chuỗi kiểm toán chưa được khởi tạo nên không thể xuất gói bằng chứng tuân thủ", Fault: contracts.FaultCode})
		return
	}
	rows, err := s.auditChain.Rows(r.Context(), pr.TenantID)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được chuỗi kiểm toán để xuất báo cáo tuân thủ", Fault: contracts.FaultData})
		return
	}
	auditCount := len(rows)
	headHash := ""
	if auditCount > 0 {
		headHash = rows[auditCount-1].RowHash
	}
	anchor := ""
	if anchored, ok := s.auditChain.(interface {
		AnchorPrevHash(contracts.TenantID) string
	}); ok {
		anchor = anchored.AnchorPrevHash(pr.TenantID)
	}
	auditValid := len(traces.VerifyAuditChainFrom(rows, anchor)) == 0
	now := time.Now().UTC()
	bundle := map[string]any{
		"tenant_id":     pr.TenantID,
		"generated_at":  now.Format(time.RFC3339),
		"generated_by":  pr.ID,
		"pack_version":  a.RT.PackVersion,
		"config_hash":   a.ConfigHash,
		"capabilities":  a.RT.Meta.EffectiveCapabilities(),
		"rls_enforced":  true,
		"standards":     []string{"ISO-27001", "SOC2", "ND-13-2023-VN"},
		"audit_chain":   map[string]any{"valid": auditValid, "entries": auditCount, "head_hash": headHash},
		"roles_defined": a.RT.Policy.RoleNames(),
	}
	raw, err := json.Marshal(bundle)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không thể đóng gói bằng chứng kiểm toán", Fault: contracts.FaultCode})
		return
	}
	sum := sha256.Sum256(raw)
	checksum := hex.EncodeToString(sum[:])
	bundle["bundle_sha256"] = checksum

	s.recordAudit(r.Context(), pr.TenantID, "comp-"+checksum[:12], "governance.compliance_export", map[string]any{
		"principal":     pr.ID,
		"bundle_sha256": checksum,
		"audit_valid":   auditValid,
		"audit_entries": auditCount,
	}, now)
	writeJSON(w, http.StatusOK, bundle)
}

func (s *server) governancePricingList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xem bảng giá model", Fault: contracts.FaultPolicy})
		return
	}
	ps, ok := any(s.st).(modelPricingStore)
	if !ok || ps == nil {
		writeJSON(w, http.StatusOK, map[string]any{"items": []pgstore.ModelPricing{}})
		return
	}
	items, err := ps.ListModelPricing(r.Context())
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được bảng giá model", Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"count": len(items), "items": items})
}

func (s *server) governancePricingUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !s.fullAccess(pr) || !isPlatformAdminAllowed(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị nền tảng để cập nhật bảng giá model", Fault: contracts.FaultPolicy})
		return
	}
	ps, ok := any(s.st).(modelPricingStore)
	if !ok || ps == nil {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ bảng giá động", Fault: contracts.FaultCode})
		return
	}
	var req pgstore.ModelPricing
	if status, err := decodeStrict(w, r, &req, "model_id, input_per_1m_usd, output_per_1m_usd, cache_read_per_1m_usd, fx_vnd_usd"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	req.ModelID = strings.TrimSpace(req.ModelID)
	if req.ModelID == "" || req.InputPer1MUSD < 0 || req.OutputPer1MUSD < 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "model_id và đơn giá USD không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if err := ps.UpsertModelPricing(r.Context(), req); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không lưu được bảng giá model", Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "price-"+req.ModelID, "governance.pricing_upsert", map[string]any{
		"model_id":          req.ModelID,
		"input_per_1m_usd":  req.InputPer1MUSD,
		"output_per_1m_usd": req.OutputPer1MUSD,
		"actor":             pr.ID,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, req)
}
