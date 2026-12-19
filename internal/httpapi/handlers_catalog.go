package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/toolcalling/catalog"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/safenet"
)

type toolCatalogStore interface {
	ListToolTemplates(ctx context.Context) ([]catalog.Template, error)
	GetToolTemplate(ctx context.Context, name string) (catalog.Template, bool, error)
	UpsertToolTemplate(ctx context.Context, tpl catalog.Template) (catalog.Template, error)
	DeleteToolTemplate(ctx context.Context, name string) error
	ListTenantToolBindings(ctx context.Context, tenantID contracts.TenantID) ([]catalog.Binding, error)
	UpsertTenantToolBinding(ctx context.Context, tenantID contracts.TenantID, b catalog.Binding) (catalog.Binding, error)
	DeleteTenantToolBinding(ctx context.Context, tenantID contracts.TenantID, toolName string) error
}

func (s *server) toolTemplatesList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	items, err := st.ListToolTemplates(r.Context())
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	for i := range items {
		items[i].Config = redactToolConfig(items[i].Config)
	}
	writeJSON(w, http.StatusOK, map[string]any{"templates": items})
}

func redactToolConfig(cfg map[string]any) map[string]any {
	if len(cfg) == 0 {
		return cfg
	}
	out := make(map[string]any, len(cfg))
	for k, v := range cfg {
		kl := strings.ToLower(strings.TrimSpace(k))
		if kl == "headers" || strings.Contains(kl, "secret") || strings.Contains(kl, "token") || strings.Contains(kl, "password") || strings.Contains(kl, "api_key") || strings.Contains(kl, "authorization") {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = v
	}
	return out
}

type toolTemplateUpsertBody struct {
	Name        string           `json:"name"`
	Kind        catalog.ToolKind `json:"kind"`
	Description string           `json:"description"`
	Config      map[string]any   `json:"config"`
}

func (s *server) toolTemplatesUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) || !isPlatformAdminAllowed(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị nền tảng để chỉnh sửa mẫu công cụ dùng chung", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	var body toolTemplateUpsertBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON template không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	body.Name = strings.TrimSpace(body.Name)
	if !catalog.ValidName(body.Name) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "tên template phải dạng snake_case (a-z, 0-9, _)", Fault: contracts.FaultInput})
		return
	}
	if err := catalog.ValidateConfig(body.Kind, body.Config); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	saved, err := st.UpsertToolTemplate(r.Context(), catalog.Template{
		Name:        body.Name,
		Kind:        body.Kind,
		Description: strings.TrimSpace(body.Description),
		Config:      body.Config,
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "tpl-"+saved.Name, "tool_template.upsert", map[string]any{
		"principal": pr.ID,
		"kind":      saved.Kind,
		"version":   saved.Version,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) toolTemplatesDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !s.fullAccess(pr) || !isPlatformAdminAllowed(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị nền tảng để xóa mẫu công cụ dùng chung", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	err := st.DeleteToolTemplate(r.Context(), name)
	if errors.Is(err, catalog.ErrInUse) {
		writeJSON(w, http.StatusConflict, errBody{Error: "template đang được tenant sử dụng, hãy gỡ liên kết trước khi xóa", Fault: contracts.FaultInput})
		return
	}
	if errors.Is(err, catalog.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy template", Fault: contracts.FaultData})
		return
	}
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "tpl-del-"+name, "tool_template.delete", map[string]any{"principal": pr.ID}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": name})
}

func (s *server) toolBindingsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	items, err := st.ListTenantToolBindings(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "bindings": items})
}

type toolBindingUpsertBody struct {
	ToolName       string         `json:"tool_name"`
	TemplateName   string         `json:"template_name"`
	OverrideConfig map[string]any `json:"override_config"`
	Enabled        *bool          `json:"enabled"`
}

func (s *server) toolBindingsUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để gắn công cụ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	var body toolBindingUpsertBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON binding không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	body.TemplateName = strings.TrimSpace(body.TemplateName)
	body.ToolName = strings.TrimSpace(body.ToolName)
	if body.ToolName == "" {
		body.ToolName = body.TemplateName
	}
	if !catalog.ValidName(body.ToolName) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "tool_name phải dạng snake_case", Fault: contracts.FaultInput})
		return
	}
	tpl, found, err := st.GetToolTemplate(r.Context(), body.TemplateName)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy template nguồn", Fault: contracts.FaultData})
		return
	}
	merged := catalog.MergeConfig(tpl.Config, body.OverrideConfig)
	if err := catalog.ValidateConfig(tpl.Kind, merged); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	enabled := true
	if body.Enabled != nil {
		enabled = *body.Enabled
	}
	if body.OverrideConfig == nil {
		body.OverrideConfig = map[string]any{}
	}
	saved, err := st.UpsertTenantToolBinding(r.Context(), pr.TenantID, catalog.Binding{
		ToolName:       body.ToolName,
		TemplateName:   body.TemplateName,
		Kind:           tpl.Kind,
		Enabled:        enabled,
		OverrideConfig: body.OverrideConfig,
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "bind-"+saved.ToolName, "tool_binding.upsert", map[string]any{
		"principal": pr.ID,
		"template":  saved.TemplateName,
		"enabled":   saved.Enabled,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) toolBindingsDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để gỡ công cụ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	name := strings.TrimSpace(r.PathValue("tool_name"))
	err := st.DeleteTenantToolBinding(r.Context(), pr.TenantID, name)
	if errors.Is(err, catalog.ErrNotFound) {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy liên kết công cụ", Fault: contracts.FaultData})
		return
	}
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "bind-del-"+name, "tool_binding.delete", map[string]any{"principal": pr.ID}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": name})
}

func (s *server) toolTemplatesTest(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(toolCatalogStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ Tool Catalog", Fault: contracts.FaultCode})
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	tpl, found, err := st.GetToolTemplate(r.Context(), name)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy template", Fault: contracts.FaultData})
		return
	}
	merged := catalog.MergeConfig(tpl.Config, nil)
	bound := false
	if bindings, bErr := st.ListTenantToolBindings(r.Context(), pr.TenantID); bErr == nil {
		for _, b := range bindings {
			if b.TemplateName == tpl.Name {
				merged = catalog.MergeConfig(tpl.Config, b.OverrideConfig)
				bound = true
				break
			}
		}
	}
	targetURL := extractConnectorURL(merged)
	ssrfSafe := true
	ssrfErr := ""
	if targetURL != "" {
		if _, uErr := safenet.ValidatePublicURL(targetURL, false); uErr != nil {
			ssrfSafe = false
			ssrfErr = uErr.Error()
		}
	}
	headerKeys := make([]string, 0)
	if hdrs, ok := merged["headers"].(map[string]any); ok {
		for k := range hdrs {
			headerKeys = append(headerKeys, k)
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":                 ssrfSafe,
		"template":           tpl.Name,
		"kind":               tpl.Kind,
		"bound":              bound,
		"resolved_url":       targetURL,
		"ssrf_safe":          ssrfSafe,
		"ssrf_error":         ssrfErr,
		"merged_header_keys": headerKeys,
	})
}

func extractConnectorURL(cfg map[string]any) string {
	for _, key := range []string{"url", "endpoint", "server_url"} {
		if raw, ok := cfg[key].(string); ok && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw)
		}
	}
	return ""
}
