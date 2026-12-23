package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/evals/baseline"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/safenet"
)

type reportRecordDecider interface {
	DecideReportRecord(ctx context.Context, tenantID contracts.TenantID, unitKey, decision, actor string) (string, bool, error)
}

type decideRecordRequest struct {
	Decision string `json:"decision"`
}

func (s *server) reportsRecordDecide(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xử lý bản ghi báo cáo", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(reportRecordDecider)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ xử lý bản ghi báo cáo", Fault: contracts.FaultCode})
		return
	}
	unitKey := strings.TrimSpace(r.PathValue("unit_key"))
	var body decideRecordRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON quyết định không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	nextDisp, updated, err := st.DecideReportRecord(r.Context(), pr.TenantID, unitKey, body.Decision, pr.ID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !updated {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy bản ghi báo cáo theo unit_key", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "rec-dec-"+unitKey, "reports.record_decide", map[string]any{
		"principal":   pr.ID,
		"unit_key":    unitKey,
		"decision":    strings.ToUpper(strings.TrimSpace(body.Decision)),
		"disposition": nextDisp,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"unit_key": unitKey, "decision": strings.ToUpper(strings.TrimSpace(body.Decision)), "disposition": nextDisp})
}

type channelBridgeConfig struct {
	Enabled         bool     `json:"enabled"`
	WebhookURL      string   `json:"webhook_url"`
	SignatureHeader string   `json:"signature_header"`
	CoalesceMs      int      `json:"coalesce_ms"`
	Channels        []string `json:"channels"`
}

func defaultChannelBridgeConfig() channelBridgeConfig {
	return channelBridgeConfig{
		Enabled:         true,
		WebhookURL:      "",
		SignatureHeader: "X-EAIS-Signature",
		CoalesceMs:      500,
		Channels:        []string{"web", "webhook", "messaging", "callback"},
	}
}

func parseChannelBridgeConfig(extra map[string]any) channelBridgeConfig {
	cfg := defaultChannelBridgeConfig()
	raw, ok := extra["channels"].(map[string]any)
	if !ok {
		return cfg
	}
	if v, ok := raw["enabled"].(bool); ok {
		cfg.Enabled = v
	}
	if v, ok := raw["webhook_url"].(string); ok {
		cfg.WebhookURL = strings.TrimSpace(v)
	}
	if v, ok := raw["signature_header"].(string); ok && strings.TrimSpace(v) != "" {
		cfg.SignatureHeader = strings.TrimSpace(v)
	}
	if v, ok := raw["coalesce_ms"].(float64); ok && v >= 0 {
		cfg.CoalesceMs = int(v)
	}
	if arr, ok := raw["channels"].([]any); ok && len(arr) > 0 {
		out := make([]string, 0, len(arr))
		for _, item := range arr {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		if len(out) > 0 {
			cfg.Channels = out
		}
	}
	return cfg
}

func (s *server) channelsConfigGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	cfg := defaultChannelBridgeConfig()
	if cs, ok := any(s.st).(packloader.ConfigSyncStore); ok {
		if snap, found, err := cs.LatestConfigVersion(r.Context(), pr.TenantID); err == nil && found {
			cfg = parseChannelBridgeConfig(snap.Bundle.Extra)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "config": cfg})
}

func (s *server) channelsConfigPut(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để cập nhật cấu hình kênh", Fault: contracts.FaultPolicy})
		return
	}
	cs, ok := any(s.st).(packloader.ConfigSyncStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ lưu cấu hình kênh", Fault: contracts.FaultCode})
		return
	}
	var body channelBridgeConfig
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON cấu hình kênh không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if u := strings.TrimSpace(body.WebhookURL); u != "" {
		if _, err := safenet.ValidatePublicURL(u, false); err != nil {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: "webhook_url không hợp lệ hoặc bị chặn SSRF: " + err.Error(), Fault: contracts.FaultPolicy})
			return
		}
	}
	if body.SignatureHeader == "" {
		body.SignatureHeader = "X-EAIS-Signature"
	}
	if len(body.Channels) == 0 {
		body.Channels = []string{"web", "webhook"}
	}
	var nextVersion int
	var nextBundle overlay.ConfigBundle
	if err := s.withTenantConfigLock(r.Context(), pr.TenantID, func(lctx context.Context) error {
		snap, found, lerr := cs.LatestConfigVersion(lctx, pr.TenantID)
		if lerr != nil {
			return lerr
		}
		bundle := snap.Bundle
		if !found {
			bundle = overlay.ConfigBundle{}
		}
		if bundle.Extra == nil {
			bundle.Extra = map[string]any{}
		}
		bundle.Extra["channels"] = map[string]any{
			"enabled":          body.Enabled,
			"webhook_url":      strings.TrimSpace(body.WebhookURL),
			"signature_header": strings.TrimSpace(body.SignatureHeader),
			"coalesce_ms":      body.CoalesceMs,
			"channels":         body.Channels,
		}
		saved, _, serr := cs.SyncPackBundle(lctx, pr.TenantID, bundle, "channels_ui")
		if serr != nil {
			return serr
		}
		nextVersion = saved.Version
		nextBundle = saved.Bundle
		return nil
	}); err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.hotReloadTenant(pr.TenantID, nextBundle)
	s.recordAudit(r.Context(), pr.TenantID, "chan-cfg-"+time.Now().UTC().Format("20060102150405"), "channels.config_update", map[string]any{
		"principal":   pr.ID,
		"version":     nextVersion,
		"enabled":     body.Enabled,
		"webhook_url": strings.TrimSpace(body.WebhookURL),
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "version": nextVersion, "config": body})
}

type evalCompareRequest struct {
	Question string `json:"question"`
}

func (s *server) evalComparePost(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	targetApp, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body evalCompareRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON so sánh không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	q := strings.TrimSpace(body.Question)
	if q == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "question không được để trống", Fault: contracts.FaultInput})
		return
	}
	dv, _ := targetApp.LoadedVersion(r.Context(), pr.TenantID)
	stamp := time.Now().UTC().Format("20060102150405.000")
	eaisStart := time.Now()
	out, eaisErr := s.handleWithApp(r.Context(), targetApp, pr, contracts.AskRequest{
		ConversationID: "cmp-" + stamp,
		MessageID:      "msg-" + stamp,
		Text:           q,
	}, dv)
	eaisMs := time.Since(eaisStart).Milliseconds()

	ev, _ := targetApp.Store.Retrieve(r.Context(), pr, q, 6)
	docs := make([]documents.Document, 0, len(ev))
	for _, item := range ev {
		docs = append(docs, documents.Document{ID: item.ID, Tenant: string(pr.TenantID), Body: item.Text, ACL: []string{"*"}})
	}
	baseStart := time.Now()
	baseRAG := baseline.New(string(pr.TenantID), nil, docs, &models.Extractive{})
	baseResp, baseErr := baseRAG.Ask(r.Context(), pr, q)
	baseMs := time.Since(baseStart).Milliseconds()

	eaisAns := out.Response.Answer
	if eaisErr != nil {
		eaisAns = eaisErr.Error()
	}
	baseAns := baseResp.Answer
	if baseErr != nil {
		baseAns = baseErr.Error()
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"question":  q,
		"eais": map[string]any{
			"answer":     eaisAns,
			"outcome":    out.Decision.Outcome,
			"route":      out.Decision.Route,
			"verdict":    out.Decision.Verdict,
			"citations":  len(out.Response.Citations),
			"latency_ms": eaisMs,
		},
		"baseline_rag": map[string]any{
			"answer":     baseAns,
			"chunks":     len(docs),
			"latency_ms": baseMs,
			"no_rbac":    true,
			"no_s9_gate": true,
		},
	})
}
