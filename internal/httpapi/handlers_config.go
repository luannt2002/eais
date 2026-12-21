package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type configVersionStore interface {
	ListConfigVersions(ctx context.Context, tenantID contracts.TenantID, limit int) ([]overlay.VersionSnapshot, error)
	RollbackConfigVersion(ctx context.Context, tenantID contracts.TenantID, targetVersion int, actor string) (overlay.VersionSnapshot, error)
}

type riskAuditReader interface {
	RiskAuditSummary(ctx context.Context, tenantID contracts.TenantID, days int) (pgstore.RiskSummary, error)
}

func (s *server) tenantConfigGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	cs, ok := any(s.st).(packloader.ConfigSyncStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ đọc cấu hình DB", Fault: contracts.FaultCode})
		return
	}
	snap, found, err := cs.LatestConfigVersion(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "chưa có phiên bản cấu hình nào cho tổ chức này", Fault: contracts.FaultData})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"version":   snap.Version,
		"source":    snap.Source,
		"bundle":    snap.Bundle,
	})
}

type tenantConfigPutBody struct {
	Bundle overlay.ConfigBundle `json:"bundle"`
}

func (s *server) tenantConfigUpdate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để cập nhật cấu hình bot", Fault: contracts.FaultPolicy})
		return
	}
	cs, ok := any(s.st).(packloader.ConfigSyncStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ lưu cấu hình DB", Fault: contracts.FaultCode})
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
	lintReport := overlay.LintBundle(body.Bundle)
	if lintReport.HasErrors() {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":    "cấu hình không đạt kiểm định vệ sinh/bảo mật (0% LLM lint)",
			"fault":    contracts.FaultInput,
			"findings": lintReport.Findings,
		})
		return
	}
	if len(body.Bundle.PackFiles) > 0 {
		rt, err := packloader.LoadFromBundle(body.Bundle, "db:"+string(pr.TenantID))
		if err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
			return
		}
		if rt.Meta.Tenant != string(pr.TenantID) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "tenant trong pack phải khớp với tổ chức đang đăng nhập", Fault: contracts.FaultPolicy})
			return
		}
	}
	var snap overlay.VersionSnapshot
	var changed bool
	err := s.withTenantConfigLock(r.Context(), pr.TenantID, func(lctx context.Context) error {
		var serr error
		snap, changed, serr = cs.SyncPackBundle(lctx, pr.TenantID, body.Bundle, "ui_admin")
		return serr
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.hotReloadTenant(pr.TenantID, snap.Bundle)
	s.recordAudit(r.Context(), pr.TenantID, "config-v"+strconv.Itoa(snap.Version), "config.update", map[string]any{
		"principal": pr.ID,
		"version":   snap.Version,
		"changed":   changed,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"version":   snap.Version,
		"source":    snap.Source,
		"changed":   changed,
		"bundle":    snap.Bundle,
		"lint":      lintReport,
	})
}

func (s *server) tenantConfigVersions(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	vs, ok := any(s.st).(configVersionStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ lịch sử phiên bản cấu hình", Fault: contracts.FaultCode})
		return
	}
	snaps, err := vs.ListConfigVersions(r.Context(), pr.TenantID, 20)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	type versionView struct {
		Version    int       `json:"version"`
		Source     string    `json:"source"`
		CreatedAt  time.Time `json:"created_at"`
		HasPack    bool      `json:"has_pack"`
		PromptSize int       `json:"prompt_size"`
	}
	items := make([]versionView, 0, len(snaps))
	for _, sn := range snaps {
		items = append(items, versionView{
			Version:    sn.Version,
			Source:     sn.Source,
			CreatedAt:  sn.CreatedAt,
			HasPack:    len(sn.Bundle.PackFiles) > 0,
			PromptSize: len(sn.Bundle.Instructions),
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "versions": items})
}

func (s *server) tenantConfigRollback(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để rollback cấu hình", Fault: contracts.FaultPolicy})
		return
	}
	vs, ok := any(s.st).(configVersionStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ rollback cấu hình", Fault: contracts.FaultCode})
		return
	}
	targetVer, err := strconv.Atoi(r.PathValue("version"))
	if err != nil || targetVer <= 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "số phiên bản rollback không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var snap overlay.VersionSnapshot
	err = s.withTenantConfigLock(r.Context(), pr.TenantID, func(lctx context.Context) error {
		var rerr error
		snap, rerr = vs.RollbackConfigVersion(lctx, pr.TenantID, targetVer, pr.ID)
		return rerr
	})
	if errors.Is(err, overlay.ErrVersionNotFound) {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy phiên bản cấu hình cần khôi phục", Fault: contracts.FaultData})
		return
	}
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.hotReloadTenant(pr.TenantID, snap.Bundle)
	s.recordAudit(r.Context(), pr.TenantID, "config-rb-"+strconv.Itoa(snap.Version), "config.rollback", map[string]any{
		"principal":      pr.ID,
		"target_version": targetVer,
		"new_version":    snap.Version,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"version":   snap.Version,
		"source":    snap.Source,
		"bundle":    snap.Bundle,
	})
}

func (s *server) auditRiskSummary(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	rr, ok := any(s.st).(riskAuditReader)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thống kê rủi ro", Fault: contracts.FaultCode})
		return
	}
	days := 7
	if raw := r.URL.Query().Get("days"); raw != "" {
		if parsed, err := strconv.Atoi(raw); err == nil && parsed > 0 && parsed <= 90 {
			days = parsed
		}
	}
	sum, err := rr.RiskAuditSummary(r.Context(), pr.TenantID, days)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, sum)
}

type tenantInvalidationNotifier interface {
	NotifyTenantInvalidate(ctx context.Context, tenantID contracts.TenantID, reason string) error
}

type tenantInvalidationWatcher interface {
	WatchTenantInvalidations(ctx context.Context, onEvent func(contracts.TenantID, string)) error
}

type tenantAdvisoryLocker interface {
	WithTenantAdvisoryLock(ctx context.Context, tenantID contracts.TenantID, fn func(context.Context) error) error
}

func (s *server) withTenantConfigLock(ctx context.Context, tid contracts.TenantID, fn func(context.Context) error) error {
	if s.configLocks != nil {
		lockCtx, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		unlock, err := s.configLocks.Lock(lockCtx, "cfg:"+string(tid))
		if err != nil {
			return err
		}
		defer unlock()
	}
	if lk, ok := any(s.st).(tenantAdvisoryLocker); ok && lk != nil {
		return lk.WithTenantAdvisoryLock(ctx, tid, fn)
	}
	return fn(ctx)
}

func (s *server) hotReloadTenant(tid contracts.TenantID, bundle overlay.ConfigBundle) {
	s.applyLocalReload(tid, bundle)
	if n, ok := any(s.st).(tenantInvalidationNotifier); ok {
		nctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := n.NotifyTenantInvalidate(nctx, tid, "config_reload"); err != nil {
			s.log.Warn("không gửi được tín hiệu cross-pod reload", "tenant", tid, "err", err)
		}
		cancel()
	}
}

func (s *server) applyLocalReload(tid contracts.TenantID, bundle overlay.ConfigBundle) {
	if s.answerCache != nil {
		s.answerCache.InvalidateTenant(tid)
	}
	if s.draftCache != nil {
		s.draftCache.Invalidate(tid)
	}
	if s.sqlPlanCache != nil {
		s.sqlPlanCache.InvalidateTenant(string(tid))
	}
	if len(bundle.PackFiles) == 0 || s.tenants == nil {
		return
	}
	reloaded, err := runtime.NewAppFromBundle(runtime.Config{Answer: true}, bundle, "db:"+string(tid), s.st, s.log)
	if err != nil {
		s.log.Warn("hot-reload cấu hình tenant thất bại", "tenant", tid, "lỗi", traces.Sanitize(err.Error()))
		return
	}
	_ = s.tenants.Register(reloaded)
}

func (s *server) startCrossPodSync(ctx context.Context) {
	w, ok := any(s.st).(tenantInvalidationWatcher)
	if !ok {
		return
	}
	go func() {
		for ctx.Err() == nil {
			err := w.WatchTenantInvalidations(ctx, func(tid contracts.TenantID, _ string) {
				if s.answerCache != nil {
					s.answerCache.InvalidateTenant(tid)
				}
				if s.draftCache != nil {
					s.draftCache.Invalidate(tid)
				}
				if s.sqlPlanCache != nil {
					s.sqlPlanCache.InvalidateTenant(string(tid))
				}
				cs, ok := any(s.st).(packloader.ConfigSyncStore)
				if !ok {
					return
				}
				rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
				snap, found, lerr := cs.LatestConfigVersion(rctx, tid)
				cancel()
				if lerr == nil && found {
					s.applyLocalReload(tid, snap.Bundle)
				}
			})
			if ctx.Err() != nil {
				return
			}
			if err != nil && s.log != nil {
				s.log.Warn("mất kết nối LISTEN đồng bộ đa pod, thử lại sau 3s", "lỗi", traces.Sanitize(err.Error()))
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}()
}
