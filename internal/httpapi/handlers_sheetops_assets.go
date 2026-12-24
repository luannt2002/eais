package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/plugins/sheetops"
)

type sheetOpsAssetStore = storecontracts.SheetOpsAssetStore

func (s *server) sheetOpsStore() (sheetOpsAssetStore, bool) {
	st, ok := any(s.st).(sheetOpsAssetStore)
	return st, ok
}

func (s *server) loadSheetOpsConfig(ctx context.Context, tenantID contracts.TenantID) (sheetops.TenantWorkbenchConfig, bool) {
	if st, ok := s.sheetOpsStore(); ok {
		if row, found, err := st.GetSheetOpsAsset(ctx, tenantID, "config", "default"); err == nil && found && len(row.ContentJSON) > 0 {
			var cfg sheetops.TenantWorkbenchConfig
			if json.Unmarshal(row.ContentJSON, &cfg) == nil {
				return cfg, true
			}
		}
	}
	cfg := sheetops.LoadTenantConfig(s.tenantsDir, string(tenantID))
	return cfg, false
}

func (s *server) listSheetOpsAssets(ctx context.Context, tenantID contracts.TenantID) ([]string, []string, map[string]string, bool) {
	ruleSet := make(map[string]struct{})
	tplSet := make(map[string]struct{})
	ruleLabels := make(map[string]string)
	fromDB := false
	if st, ok := s.sheetOpsStore(); ok {
		if dbRules, err := st.ListSheetOpsAssetNames(ctx, tenantID, "rule"); err == nil && len(dbRules) > 0 {
			fromDB = true
			for _, n := range dbRules {
				ruleSet[n] = struct{}{}
				if row, found, gerr := st.GetSheetOpsAsset(ctx, tenantID, "rule", n); gerr == nil && found && len(row.ContentJSON) > 0 {
					var meta struct {
						Label string `json:"label"`
					}
					if json.Unmarshal(row.ContentJSON, &meta) == nil && strings.TrimSpace(meta.Label) != "" {
						ruleLabels[n] = strings.TrimSpace(meta.Label)
					}
				}
			}
		}
		if dbTpls, err := st.ListSheetOpsAssetNames(ctx, tenantID, "template"); err == nil && len(dbTpls) > 0 {
			fromDB = true
			for _, n := range dbTpls {
				tplSet[n] = struct{}{}
			}
		}
	}
	fsRules, fsTpls := sheetops.ListTenantAssets(s.tenantsDir, string(tenantID))
	for _, n := range fsRules {
		ruleSet[n] = struct{}{}
	}
	for _, n := range fsTpls {
		tplSet[n] = struct{}{}
	}
	return sortedKeys(ruleSet), sortedKeys(tplSet), ruleLabels, fromDB
}

func (s *server) loadAllSheetOpsRules(ctx context.Context, tenantID contracts.TenantID) map[string]sheetops.AuditRuleSet {
	out := make(map[string]sheetops.AuditRuleSet)
	if st, ok := s.sheetOpsStore(); ok {
		if names, err := st.ListSheetOpsAssetNames(ctx, tenantID, "rule"); err == nil {
			for _, name := range names {
				if row, found, gerr := st.GetSheetOpsAsset(ctx, tenantID, "rule", name); gerr == nil && found && len(row.ContentJSON) > 0 {
					var rule sheetops.AuditRuleSet
					if json.Unmarshal(row.ContentJSON, &rule) == nil {
						out[name] = rule
					}
				}
			}
		}
	}
	if len(out) == 0 && strings.TrimSpace(s.tenantsDir) != "" {
		fsRules, _ := sheetops.ListTenantAssets(s.tenantsDir, string(tenantID))
		for _, name := range fsRules {
			if rule, err := sheetops.LoadRuleProfile(s.tenantsDir, string(tenantID), name); err == nil {
				out[name] = rule
			}
		}
	}
	return out
}

func (s *server) loadSheetOpsRule(ctx context.Context, tenantID contracts.TenantID, profile string) (sheetops.AuditRuleSet, error) {
	name := strings.TrimSpace(profile)
	if !strings.HasSuffix(strings.ToLower(name), ".json") {
		name += ".json"
	}
	if st, ok := s.sheetOpsStore(); ok {
		if row, found, err := st.GetSheetOpsAsset(ctx, tenantID, "rule", name); err == nil && found && len(row.ContentJSON) > 0 {
			var rules sheetops.AuditRuleSet
			if err := json.Unmarshal(row.ContentJSON, &rules); err != nil {
				return sheetops.AuditRuleSet{}, err
			}
			return rules, nil
		}
	}
	if strings.TrimSpace(s.tenantsDir) == "" {
		return sheetops.AuditRuleSet{}, fmt.Errorf("không tìm thấy rule_profile %q trong DB hoặc EAIS_TENANTS_DIR", name)
	}
	return sheetops.LoadRuleProfile(s.tenantsDir, string(tenantID), name)
}

func (s *server) loadSheetOpsTemplate(ctx context.Context, tenantID contracts.TenantID, name string) ([]byte, error) {
	clean := strings.TrimSpace(name)
	if st, ok := s.sheetOpsStore(); ok {
		if row, found, err := st.GetSheetOpsAsset(ctx, tenantID, "template", clean); err == nil && found && len(row.ContentBytes) > 0 {
			return row.ContentBytes, nil
		}
	}
	if strings.TrimSpace(s.tenantsDir) == "" {
		return nil, fmt.Errorf("không tìm thấy mẫu %q trong DB hoặc EAIS_TENANTS_DIR", clean)
	}
	return sheetops.LoadTemplateBytes(s.tenantsDir, string(tenantID), clean)
}

func (s *server) sheetOpsAssetUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsStore()
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "máy chủ chưa bật lưu trữ PostgreSQL cho sheetops assets", Fault: contracts.FaultCode})
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.PathValue("kind")))
	name := strings.TrimSpace(r.PathValue("name"))
	if kind != "config" && kind != "master_data" && kind != "rule" && kind != "template" && kind != "harness" && kind != "workbook" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "kind phải là config, master_data, rule, template, workbook hoặc harness", Fault: contracts.FaultInput})
		return
	}
	if name == "" || strings.Contains(name, "..") || strings.ContainsAny(name, `/\`) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "tên asset không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, maxSheetOpsUploadBytes))
	if err != nil || len(raw) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "nội dung asset rỗng hoặc lỗi đọc", Fault: contracts.FaultInput})
		return
	}
	row := storecontracts.SheetOpsAssetRow{
		TenantID:  string(pr.TenantID),
		AssetKind: kind,
		AssetName: name,
		UpdatedBy: pr.ID,
	}
	if kind == "template" || kind == "workbook" {
		row.ContentBytes = raw
	} else {
		if !json.Valid(raw) {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "nội dung JSON không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		row.ContentJSON = raw
	}
	if err := st.UpsertSheetOpsAsset(r.Context(), pr.TenantID, row); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.asset_upsert", pr.ID, map[string]any{
		"kind": kind,
		"name": name,
		"size": len(raw),
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":         true,
		"tenant_id":  pr.TenantID,
		"asset_kind": kind,
		"asset_name": name,
		"size":       len(raw),
	})
}

func (s *server) sheetOpsAssetGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsStore()
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "máy chủ chưa bật lưu trữ PostgreSQL", Fault: contracts.FaultCode})
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.PathValue("kind")))
	name := strings.TrimSpace(r.PathValue("name"))
	row, found, err := st.GetSheetOpsAsset(r.Context(), pr.TenantID, kind, name)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy cấu hình yêu cầu", Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    row.TenantID,
		"asset_kind":   row.AssetKind,
		"asset_name":   row.AssetName,
		"content_json": row.ContentJSON,
		"size_bytes":   len(row.ContentBytes),
		"updated_by":   row.UpdatedBy,
		"updated_at":   row.UpdatedAt,
	})
}

func (s *server) sheetOpsAssetDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := s.sheetOpsStore()
	if !ok {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "máy chủ chưa bật lưu trữ PostgreSQL", Fault: contracts.FaultCode})
		return
	}
	kind := strings.ToLower(strings.TrimSpace(r.PathValue("kind")))
	name := strings.TrimSpace(r.PathValue("name"))
	if err := st.DeleteSheetOpsAsset(r.Context(), pr.TenantID, kind, name); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.asset_delete", pr.ID, map[string]any{
		"kind": kind,
		"name": name,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "asset_kind": kind, "asset_name": name})
}

func (s *server) loadSheetOpsHarness(ctx context.Context, tenantID contracts.TenantID) (sheetops.TenantHarness, bool) {
	st, ok := s.sheetOpsStore()
	if !ok {
		return sheetops.TenantHarness{}, false
	}
	row, found, err := st.GetSheetOpsAsset(ctx, tenantID, "harness", "default")
	if err != nil || !found || len(row.ContentJSON) == 0 {
		return sheetops.TenantHarness{}, false
	}
	var h sheetops.TenantHarness
	if json.Unmarshal(row.ContentJSON, &h) != nil {
		return sheetops.TenantHarness{}, false
	}
	return h, true
}

func (s *server) loadSheetOpsMasterVars(ctx context.Context, tenantID contracts.TenantID) map[string]string {
	st, ok := s.sheetOpsStore()
	if !ok {
		return nil
	}
	row, found, err := st.GetSheetOpsAsset(ctx, tenantID, "master_data", "default")
	if err != nil || !found || len(row.ContentJSON) == 0 {
		return nil
	}
	var payload map[string]any
	if json.Unmarshal(row.ContentJSON, &payload) != nil {
		return nil
	}
	out := make(map[string]string)
	for k, v := range payload {
		if str, ok := v.(string); ok && strings.TrimSpace(str) != "" {
			out[k] = str
		}
	}
	if vars, ok := payload["variables"].(map[string]any); ok {
		for k, v := range vars {
			if str, ok := v.(string); ok {
				out[k] = str
			}
		}
	}
	return out
}

func (s *server) listSheetOpsWorkbooks(ctx context.Context, tenantID contracts.TenantID) []string {
	st, ok := s.sheetOpsStore()
	if !ok {
		return nil
	}
	names, err := st.ListSheetOpsAssetNames(ctx, tenantID, "workbook")
	if err != nil || len(names) == 0 {
		return nil
	}
	sort.Strings(names)
	return names
}

func (s *server) loadSheetOpsWorkbook(ctx context.Context, tenantID contracts.TenantID, name string) ([]byte, error) {
	st, ok := s.sheetOpsStore()
	if !ok {
		return nil, fmt.Errorf("máy chủ chưa bật lưu trữ PostgreSQL cho tệp Excel")
	}
	row, found, err := st.GetSheetOpsAsset(ctx, tenantID, "workbook", strings.TrimSpace(name))
	if err != nil || !found || len(row.ContentBytes) == 0 {
		return nil, fmt.Errorf("không tìm thấy tệp %q trong kho tài liệu đơn vị", name)
	}
	return row.ContentBytes, nil
}

func sortedKeys(m map[string]struct{}) []string {
	if len(m) == 0 {
		return nil
	}
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}
