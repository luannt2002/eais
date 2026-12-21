package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type configDraftStore interface {
	GetConfigDraft(ctx context.Context, tenantID contracts.TenantID) (pgstore.ConfigDraftRecord, bool, error)
	SaveConfigDraft(ctx context.Context, tenantID contracts.TenantID, baseVersion int, bundle overlay.ConfigBundle) error
	DiscardConfigDraft(ctx context.Context, tenantID contracts.TenantID) error
	PublishConfigDraft(ctx context.Context, tenantID contracts.TenantID, expectedBase int) (overlay.VersionSnapshot, error)
}

func (s *server) tenantConfigDraftGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	ds, ok := any(s.st).(configDraftStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ bản nháp cấu hình", Fault: contracts.FaultCode})
		return
	}
	rec, found, err := ds.GetConfigDraft(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	var liveVersion int
	var draftStale bool
	var diffCount int
	if cs, ok := any(s.st).(packloader.ConfigSyncStore); ok {
		if latest, okLive, lerr := cs.LatestConfigVersion(r.Context(), pr.TenantID); lerr == nil && okLive {
			liveVersion = latest.Version
			if found {
				draftStale = rec.BaseVersion != liveVersion
				diffCount = len(overlay.DiffBundles(latest.Bundle, rec.Bundle))
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"has_draft":    found,
		"draft":        rec,
		"live_version": liveVersion,
		"draft_stale":  draftStale,
		"diff_count":   diffCount,
	})
}

func (s *server) tenantConfigDraftSave(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để lưu bản nháp cấu hình", Fault: contracts.FaultPolicy})
		return
	}
	ds, ok := any(s.st).(configDraftStore)
	cs, ok2 := any(s.st).(packloader.ConfigSyncStore)
	if !ok || !ok2 {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ bản nháp cấu hình", Fault: contracts.FaultCode})
		return
	}
	var body tenantConfigPutBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON bản nháp không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if err := body.Bundle.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	lintReport := overlay.LintBundle(body.Bundle)
	if lintReport.HasErrors() {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":    "bản nháp không đạt kiểm định vệ sinh/bảo mật (0% LLM lint)",
			"fault":    contracts.FaultInput,
			"findings": lintReport.Findings,
		})
		return
	}
	if len(body.Bundle.PackFiles) > 0 {
		rt, err := packloader.LoadFromBundle(body.Bundle, "draft:"+string(pr.TenantID))
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
			return
		}
		if rt.Meta.Tenant != string(pr.TenantID) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "tenant trong pack.yaml phải khớp với tổ chức đang đăng nhập", Fault: contracts.FaultPolicy})
			return
		}
	}
	latest, _, err := cs.LatestConfigVersion(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	bundleToSave := mergeDraftPackFiles(body.Bundle, latest.Bundle.PackFiles)
	if err := ds.SaveConfigDraft(r.Context(), pr.TenantID, latest.Version, bundleToSave); err != nil {
		status := contracts.HTTPStatus(err)
		if errors.Is(err, overlay.ErrVersionConflict) {
			status = http.StatusConflict
		}
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	s.draftCache.Invalidate(pr.TenantID)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    pr.TenantID,
		"base_version": latest.Version,
		"lint":         lintReport,
	})
}

func (s *server) tenantConfigDraftDiscard(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để hủy bản nháp cấu hình", Fault: contracts.FaultPolicy})
		return
	}
	ds, ok := any(s.st).(configDraftStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ hủy nháp", Fault: contracts.FaultCode})
		return
	}
	if err := ds.DiscardConfigDraft(r.Context(), pr.TenantID); err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.draftCache.Invalidate(pr.TenantID)
	writeJSON(w, http.StatusOK, map[string]any{"discarded": true})
}

func (s *server) tenantConfigDraftPublish(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xuất bản cấu hình bot", Fault: contracts.FaultPolicy})
		return
	}
	ds, ok := any(s.st).(configDraftStore)
	cs, ok2 := any(s.st).(packloader.ConfigSyncStore)
	if !ok || !ok2 {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ xuất bản bản nháp", Fault: contracts.FaultCode})
		return
	}
	draft, hasDraft, err := ds.GetConfigDraft(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !hasDraft {
		writeJSON(w, http.StatusNotFound, errBody{Error: "chưa có bản nháp nào để xuất bản", Fault: contracts.FaultData})
		return
	}
	forceOverride := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("force")), "true")
	lintReport := overlay.LintBundle(draft.Bundle)
	if lintReport.HasErrors() && !forceOverride {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":    "bản nháp vi phạm cổng kiểm định bảo mật/vệ sinh (Lint Error), không thể xuất bản",
			"fault":    contracts.FaultInput,
			"findings": lintReport.Findings,
		})
		return
	}
	if s.auditChain != nil && !forceOverride {
		rows, aerr := s.auditChain.Rows(r.Context(), pr.TenantID)
		anchor := ""
		if anchored, ok := s.auditChain.(interface {
			AnchorPrevHash(contracts.TenantID) string
		}); ok {
			anchor = anchored.AnchorPrevHash(pr.TenantID)
		}
		if aerr != nil || len(traces.VerifyAuditChainFrom(rows, anchor)) > 0 {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{
				Error: "chuỗi kiểm toán SHA-256 của tenant đang mất toàn vẹn, chặn xuất bản theo Release Gate",
				Fault: contracts.FaultPolicy,
			})
			return
		}
	}
	latest, _, err := cs.LatestConfigVersion(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	var snap overlay.VersionSnapshot
	err = s.withTenantConfigLock(r.Context(), pr.TenantID, func(lctx context.Context) error {
		var perr error
		snap, perr = ds.PublishConfigDraft(lctx, pr.TenantID, latest.Version)
		return perr
	})
	if errors.Is(err, overlay.ErrNoDraft) {
		writeJSON(w, http.StatusNotFound, errBody{Error: "chưa có bản nháp nào để xuất bản", Fault: contracts.FaultData})
		return
	}
	if errors.Is(err, overlay.ErrVersionConflict) {
		writeJSON(w, http.StatusConflict, errBody{Error: "bản nháp đã cũ so với phiên bản đang chạy, vui lòng lưu nháp lại", Fault: contracts.FaultInput})
		return
	}
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.draftCache.Invalidate(pr.TenantID)
	s.hotReloadTenant(pr.TenantID, snap.Bundle)
	s.recordAudit(r.Context(), pr.TenantID, "config-pub-"+strconv.Itoa(snap.Version), "config.publish_draft", map[string]any{
		"principal":            pr.ID,
		"version":              snap.Version,
		"forced_lint_override": forceOverride && lintReport.HasErrors(),
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"version":   snap.Version,
		"source":    snap.Source,
		"bundle":    snap.Bundle,
	})
}

func (s *server) resolveBundleRef(ctx context.Context, tid contracts.TenantID, ref string) (overlay.ConfigBundle, string, int, error) {
	ref = strings.TrimSpace(strings.ToLower(ref))
	switch ref {
	case "", "live":
		cs, ok := any(s.st).(packloader.ConfigSyncStore)
		if !ok {
			return overlay.ConfigBundle{}, "", http.StatusNotImplemented, errors.New("kho lưu trữ chưa hỗ trợ đọc cấu hình")
		}
		snap, found, err := cs.LatestConfigVersion(ctx, tid)
		if err != nil {
			return overlay.ConfigBundle{}, "", contracts.HTTPStatus(err), err
		}
		if !found {
			return overlay.ConfigBundle{}, "", http.StatusNotFound, errors.New("chưa có phiên bản đang chạy")
		}
		return snap.Bundle, "v" + strconv.Itoa(snap.Version), http.StatusOK, nil
	case "draft":
		ds, ok := any(s.st).(configDraftStore)
		if !ok {
			return overlay.ConfigBundle{}, "", http.StatusNotImplemented, errors.New("kho lưu trữ chưa hỗ trợ bản nháp")
		}
		rec, found, err := ds.GetConfigDraft(ctx, tid)
		if err != nil {
			return overlay.ConfigBundle{}, "", contracts.HTTPStatus(err), err
		}
		if !found {
			return overlay.ConfigBundle{}, "", http.StatusNotFound, errors.New("chưa có bản nháp để so sánh")
		}
		return rec.Bundle, "draft", http.StatusOK, nil
	default:
		ver, err := strconv.Atoi(strings.TrimPrefix(ref, "v"))
		if err != nil || ver <= 0 {
			return overlay.ConfigBundle{}, "", http.StatusBadRequest, errors.New("tham chiếu phiên bản không hợp lệ (dùng live, draft hoặc số phiên bản)")
		}
		vs, ok := any(s.st).(configVersionStore)
		if !ok {
			return overlay.ConfigBundle{}, "", http.StatusNotImplemented, errors.New("kho lưu trữ chưa hỗ trợ lịch sử phiên bản")
		}
		snaps, err := vs.ListConfigVersions(ctx, tid, 50)
		if err != nil {
			return overlay.ConfigBundle{}, "", contracts.HTTPStatus(err), err
		}
		for _, snap := range snaps {
			if snap.Version == ver {
				return snap.Bundle, "v" + strconv.Itoa(snap.Version), http.StatusOK, nil
			}
		}
		return overlay.ConfigBundle{}, "", http.StatusNotFound, errors.New("không tìm thấy phiên bản cấu hình")
	}
}

func (s *server) tenantConfigDiff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	fromRef := r.URL.Query().Get("from")
	if fromRef == "" {
		fromRef = r.URL.Query().Get("left")
	}
	if fromRef == "" {
		fromRef = "live"
	}
	toRef := r.URL.Query().Get("to")
	if toRef == "" {
		toRef = r.URL.Query().Get("right")
	}
	if toRef == "" {
		toRef = "draft"
	}
	fromBundle, fromLabel, status, err := s.resolveBundleRef(r.Context(), pr.TenantID, fromRef)
	if err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	toBundle, toLabel, status, err := s.resolveBundleRef(r.Context(), pr.TenantID, toRef)
	if err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	diffs := overlay.DiffBundles(fromBundle, toBundle)
	if diffs == nil {
		diffs = []overlay.FieldDiff{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":  pr.TenantID,
		"from":       fromLabel,
		"to":         toLabel,
		"diff_count": len(diffs),
		"diffs":      diffs,
	})
}

func (s *server) tenantConfigLint(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body tenantConfigPutBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 2<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON cấu hình không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if err := body.Bundle.Validate(); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	report := overlay.LintBundle(body.Bundle)
	findings := report.Findings
	if findings == nil {
		findings = []overlay.LintFinding{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"valid":      !report.HasErrors(),
		"has_errors": report.HasErrors(),
		"findings":   findings,
	})
}
