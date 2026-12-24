package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

var validTenantSlug = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,48}[a-z0-9]$`)

type provisionTenantBody struct {
	Slug         string                     `json:"slug"`
	WorkspaceID  string                     `json:"workspace_id,omitempty"`
	Instructions string                     `json:"instructions,omitempty"`
	BotMode      string                     `json:"bot_mode,omitempty"`
	Capabilities *contracts.BotCapabilities `json:"capabilities,omitempty"`
}

func isPlatformAdminAllowed(pr contracts.Principal) bool {
	if pr.IsDelegated() {
		return false
	}
	if pr.HasRole("platform_super_admin") {
		return true
	}
	raw := strings.TrimSpace(os.Getenv("EAIS_PLATFORM_ADMINS"))
	if raw == "" {
		env := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_ENV")))
		return env == "dev" || env == "test"
	}
	for _, item := range strings.Split(raw, ",") {
		if strings.TrimSpace(item) == pr.ID {
			return true
		}
	}
	return false
}

func (s *server) tenantProvision(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !isPlatformAdminAllowed(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "chỉ quản trị nền tảng mới được khởi tạo tenant mới", Fault: contracts.FaultPolicy})
		return
	}
	cs, ok := any(s.st).(packloader.ConfigSyncStore)
	ms, ok2 := any(s.st).(tenantMemberStore)
	if !ok || !ok2 {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khởi tạo tenant DB-First", Fault: contracts.FaultCode})
		return
	}
	var req provisionTenantBody
	if status, err := decodeStrict(w, r, &req, "slug, workspace_id, instructions, bot_mode, capabilities"); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	tidStr := strings.ToLower(strings.TrimSpace(req.Slug))
	if !validTenantSlug.MatchString(tidStr) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "slug phải gồm chữ thường, số hoặc dấu gạch ngang (3-50 ký tự)", Fault: contracts.FaultInput})
		return
	}
	tid := contracts.TenantID(tidStr)
	wsID := strings.TrimSpace(req.WorkspaceID)
	if wsID == "" {
		wsID = "ws-" + tidStr
	}
	mode := strings.TrimSpace(req.BotMode)
	if mode == "" {
		mode = "docs_only"
	}
	instructions := strings.TrimSpace(req.Instructions)
	if instructions == "" {
		instructions = "Bạn là trợ lý doanh nghiệp chính thức. Chỉ trả lời dựa trên tài liệu và nguồn sự thật được cung cấp."
	}
	bundle, err := buildJSONTenantBundle(tidStr, mode, instructions, req.Capabilities)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không tạo được gói cấu hình JSON", Fault: contracts.FaultCode})
		return
	}
	if _, err := packloader.LoadFromBundle(bundle, "db:"+tidStr); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	var snap overlay.VersionSnapshot
	existsConflict := false
	if err := s.withTenantConfigLock(r.Context(), tid, func(lctx context.Context) error {
		if existing, found, gerr := cs.LatestConfigVersion(lctx, tid); gerr == nil && found && existing.Version > 0 {
			existsConflict = true
			return nil
		}
		var serr error
		snap, _, serr = cs.SyncPackBundle(lctx, tid, bundle, "api_provision")
		return serr
	}); err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if existsConflict {
		writeJSON(w, http.StatusConflict, errBody{Error: "tenant đã tồn tại, không cho phép ghi đè qua endpoint khởi tạo", Fault: contracts.FaultPolicy})
		return
	}
	if _, err := ms.UpsertTenantMember(r.Context(), tid, storecontracts.TenantMemberRow{
		TenantID:    tid,
		Subject:     pr.ID,
		WorkspaceID: wsID,
		Roles:       []string{"admin", "approver", "auditor", "director"},
		EntityScope: "*",
		Status:      "active",
		UpdatedBy:   pr.ID,
	}); err != nil {
		s.log.Warn("không thêm được thành viên khởi tạo tenant", "tenant", tid, "principal", pr.ID, "err", err)
	}
	s.hotReloadTenant(tid, snap.Bundle)
	s.recordAudit(r.Context(), tid, "tenant-init-"+tidStr, "packloader.provision", map[string]any{
		"actor": pr.ID, "workspace_id": wsID, "bot_mode": mode, "version": snap.Version,
	}, time.Now().UTC())
	writeJSON(w, http.StatusCreated, map[string]any{
		"tenant_id":    tid,
		"workspace_id": wsID,
		"version":      snap.Version,
		"source":       snap.Source,
		"status":       "active",
	})
}

func buildJSONTenantBundle(tid, mode, instructions string, caps *contracts.BotCapabilities) (overlay.ConfigBundle, error) {
	mustJSON := func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	}
	packJSON, err := mustJSON(map[string]any{
		"id": tid + "-pack", "tenant": tid, "version": "1.0.0", "language": "vi",
		"timezone": "Asia/Ho_Chi_Minh", "lexical_scoring": "bm25",
		"whole_tables": true, "knowledge_k": 5,
		"max_context_tokens": 4000, "retrieval_cache_ttl_seconds": 300,
		"dlp_profile": "vn_standard", "answer_model": true,
	})
	if err != nil {
		return overlay.ConfigBundle{}, err
	}
	policyJSON, _ := mustJSON(map[string]any{
		"roles": map[string]any{
			"admin":             map[string]any{"capabilities": []string{"metrics.read", "knowledge.read", "sheetops.use", "sheetops.manage"}, "scope": "all"},
			"approver":          map[string]any{"capabilities": []string{"metrics.read", "knowledge.read"}, "scope": "all"},
			"auditor":           map[string]any{"capabilities": []string{"metrics.read", "knowledge.read"}, "scope": "all"},
			"director":          map[string]any{"capabilities": []string{"metrics.read", "knowledge.read"}, "scope": "all"},
			"staff":             map[string]any{"capabilities": []string{"knowledge.read"}, "scope": "attribute"},
			"sheetops_operator": map[string]any{"capabilities": []string{"sheetops.use", "sheetops.manage"}, "scope": "attribute", "level": 30},
			"sheetops_viewer":   map[string]any{"capabilities": []string{"sheetops.use"}, "scope": "attribute", "level": 10},
		},
	})
	intentsJSON, _ := mustJSON(map[string]any{
		"unmatched_route": "REJECT", "unmatched_template": "out_of_scope",
		"knowledge_fallback": "hoi_tai_lieu", "knowledge_fallback_min_cover": 0.25,
		"intents": []map[string]any{{
			"name": "hoi_tai_lieu", "label": "tra cứu tài liệu và chính sách", "route": "RAG",
			"keywords": []string{"quy trình", "chính sách", "giá", "bảo hành", "hướng dẫn", "sản phẩm"},
			"priority": 10, "template": "knowledge_answer", "capability": "knowledge.read",
		}},
	})
	lexiconJSON, _ := mustJSON(map[string]any{"units": []any{}, "terms": []any{}})
	metricsJSON, _ := mustJSON(map[string]any{"metrics": []any{}})
	templatesJSON, _ := mustJSON(map[string]any{
		"templates": map[string]string{
			"out_of_scope":                      "Câu hỏi này nằm ngoài phạm vi trợ lý doanh nghiệp.",
			"forbidden":                         "Bạn không có quyền xem dữ liệu này.",
			"fallback_unverified":               "Hệ thống chưa kiểm được số liệu cho câu trả lời này nên chưa gửi.",
			"knowledge_answer":                  "Theo tài liệu ({title}): {procedure}",
			"knowledge_answer_model":            "Theo {title}: {procedure}",
			"no_knowledge":                      "Chưa có tài liệu bạn được xem trả lời được câu hỏi này.",
			"knowledge_version_conflict":        "Tài liệu {title} đang có nhiều bản cùng hiệu lực ({reason}).",
			"knowledge_no_effective":            "Tài liệu {title} chưa có bản nào đã duyệt và đang hiệu lực ({reason}).",
			"clarify_intent":                    "Bạn muốn hỏi về nội dung nào trong tài liệu? Vui lòng nói rõ hơn.",
			"clarify_missing":                   "Bạn vui lòng bổ sung thông tin còn thiếu để mình tra cứu chính xác.",
			"hybrid_no_knowledge":               "Chưa có tài liệu bạn được xem trả lời được câu hỏi này.",
			"hybrid_knowledge_version_conflict": "Tài liệu {title} đang có nhiều bản cùng hiệu lực ({reason}).",
			"hybrid_knowledge_no_effective":     "Tài liệu {title} chưa có bản nào đã duyệt và đang hiệu lực ({reason}).",
			"hybrid_knowledge_error":            "Hiện chưa tra cứu được tài liệu, vui lòng thử lại sau.",
		},
	})
	return overlay.ConfigBundle{
		Instructions: instructions,
		Capabilities: caps,
		Extra:        map[string]any{"bot_mode": mode, "tenant": tid},
		PackFiles: map[string]string{
			"pack.json":      packJSON,
			"policy.json":    policyJSON,
			"intents.json":   intentsJSON,
			"lexicon.json":   lexiconJSON,
			"metrics.json":   metricsJSON,
			"templates.json": templatesJSON,
		},
	}, nil
}
