package httpapi

import (
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

type documentInspectorStore = storecontracts.DocumentInspectorStore

type documentListItem struct {
	storecontracts.DocumentSummary
	WorkspaceID    string `json:"workspace_id,omitempty"`
	AgentID        string `json:"agent_id,omitempty"`
	SourceKind     string `json:"source_kind"`
	SourceURL      string `json:"source_url,omitempty"`
	SourceFilename string `json:"source_filename,omitempty"`
	ChunkCount     int    `json:"chunk_count"`
}

func enrichDocumentItem(d storecontracts.DocumentSummary) documentListItem {
	item := documentListItem{DocumentSummary: d, SourceKind: "file"}
	for _, sc := range d.Scope {
		switch {
		case strings.HasPrefix(sc, rag.WorkspaceScopePrefix):
			item.WorkspaceID = strings.TrimPrefix(sc, rag.WorkspaceScopePrefix)
		case strings.HasPrefix(sc, "bot:"):
			item.AgentID = strings.TrimPrefix(sc, "bot:")
		case strings.HasPrefix(sc, "url:"):
			item.SourceURL = strings.TrimPrefix(sc, "url:")
			item.SourceKind = "url"
		case strings.HasPrefix(sc, "file:"):
			item.SourceFilename = strings.TrimPrefix(sc, "file:")
		}
	}
	return item
}

func uploadExtraScopes(r *http.Request, explicitAgentID, sourceURL, sourceFilename string) []string {
	agentID := sanitizeAgentHint(explicitAgentID)
	if agentID == "" && r != nil {
		agentID = sanitizeAgentHint(r.Header.Get("X-Agent-Hint"))
	}
	if agentID == "" && r != nil {
		agentID = sanitizeAgentHint(r.URL.Query().Get("agent_id"))
	}
	var out []string
	if agentID != "" {
		out = append(out, "bot:"+agentID)
	}
	if u := sanitizeScopeMeta(sourceURL, 512); strings.HasPrefix(u, "https://") || strings.HasPrefix(u, "http://") {
		out = append(out, "url:"+u)
	}
	if f := sanitizeScopeMeta(sourceFilename, 160); f != "" {
		out = append(out, "file:"+f)
	}
	return out
}

func docMatchesScope(item documentListItem, workspaceID, agentID string) bool {
	if workspaceID != "" && item.WorkspaceID != workspaceID {
		return false
	}
	if agentID != "" && item.AgentID != "" && item.AgentID != agentID {
		return false
	}
	return true
}

func (s *server) documentsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "documents.read", "knowledge.read") {
		return
	}
	dl, ok := any(s.st).(documentLister)
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"documents": []documentListItem{}})
		return
	}
	docs, err := dl.ListDocuments(contracts.WithTenant(r.Context(), pr.TenantID))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	wsFilter := strings.TrimSpace(r.URL.Query().Get("workspace_id"))
	agentFilter := sanitizeAgentHint(r.URL.Query().Get("agent_id"))
	full := s.fullAccess(pr)
	if !full && wsFilter != "" && !s.canAccessDocumentWorkspace(r.Context(), pr, wsFilter) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền xem tài liệu của workspace này", Fault: contracts.FaultPolicy})
		return
	}
	tctx := contracts.WithTenant(r.Context(), pr.TenantID)
	inspector, hasInspector := any(s.st).(documentInspectorStore)
	filtered := make([]documentListItem, 0, len(docs))
	for _, d := range docs {
		if !canReadDocumentACL(pr, d.ACL, full) {
			continue
		}
		item := enrichDocumentItem(d)
		if !full && !s.canAccessDocumentWorkspace(r.Context(), pr, item.WorkspaceID) {
			continue
		}
		if !docMatchesScope(item, wsFilter, agentFilter) {
			continue
		}
		if hasInspector && len(filtered) < 40 {
			if fullDoc, found, gerr := inspector.GetDocument(tctx, d.ID); gerr == nil && found {
				item.ChunkCount = rag.IngestDryRun(fullDoc).TotalChunks
			}
		}
		filtered = append(filtered, item)
	}
	writeJSON(w, http.StatusOK, map[string]any{"documents": filtered})
}

func (s *server) documentInspect(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "documents.read", "knowledge.read") {
		return
	}
	st, ok := any(s.st).(documentInspectorStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ soi kiểm định tài liệu", Fault: contracts.FaultCode})
		return
	}
	docID := strings.TrimSpace(r.PathValue("id"))
	if docID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu document id", Fault: contracts.FaultInput})
		return
	}
	start := time.Now()
	tctx := contracts.WithTenant(r.Context(), pr.TenantID)
	doc, found, err := st.GetDocument(tctx, docID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy tài liệu trong tổ chức hiện tại", Fault: contracts.FaultData})
		return
	}
	if !canReadDocumentACL(pr, doc.ACL, s.fullAccess(pr)) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "vai của bạn không được phép soi kiểm định tài liệu này", Fault: contracts.FaultPolicy})
		return
	}
	docWS := ""
	for _, sc := range doc.Scope {
		if ws, ok := strings.CutPrefix(sc, rag.WorkspaceScopePrefix); ok && strings.TrimSpace(ws) != "" {
			docWS = strings.TrimSpace(ws)
			break
		}
	}
	if !s.canAccessDocumentWorkspace(r.Context(), pr, docWS) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền soi kiểm định tài liệu thuộc workspace này", Fault: contracts.FaultPolicy})
		return
	}
	inspect := rag.InspectDocument(doc, 200)
	vecStats, _ := st.ListVectorStats(tctx)

	var rerankCfg map[string]any
	if rt := a.RT.Meta.RerankThresholds; rt != nil {
		rerankCfg = map[string]any{
			"model":       rt.Model,
			"min_score":   rt.MinScore,
			"chunk_floor": rt.ChunkFloor,
			"min_ratio":   rt.MinRatio,
		}
	}
	embedSpace := runtime.ActiveEmbedSpace(s.st, pr.TenantID)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":   pr.TenantID,
		"document_id": doc.ID,
		"title":       doc.Title,
		"version":     doc.Version,
		"status":      doc.Status,
		"acl":         doc.ACL,
		"body_runes":  utf8.RuneCountInString(doc.Body),
		"elapsed_ms":  time.Since(start).Milliseconds(),
		"inspect":     inspect,
		"vector_db": map[string]any{
			"hybrid_retrieval": a.RT.Meta.HybridRetrieval,
			"active_space":     embedSpace,
			"spaces":           vecStats,
		},
		"rerank_config": rerankCfg,
		"answer_model":  a.RT.Meta.AnswerModel,
		"dlp_profile":   a.RT.Meta.DLPProfile,
	})
}
