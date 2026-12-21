package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type documentInspectorStore interface {
	GetDocument(ctx context.Context, docID string) (rag.Document, bool, error)
	ListVectorStats(ctx context.Context) ([]pgstore.VectorSpaceStats, error)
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
		writeJSON(w, http.StatusOK, map[string]any{"documents": []pgstore.DocumentSummary{}})
		return
	}
	docs, err := dl.ListDocuments(contracts.WithTenant(r.Context(), pr.TenantID))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	full := s.fullAccess(pr)
	filtered := make([]pgstore.DocumentSummary, 0, len(docs))
	for _, d := range docs {
		if canReadDocumentACL(pr, d.ACL, full) {
			filtered = append(filtered, d)
		}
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
	embedSpace := ""
	if ps, ok := any(s.st).(*pgstore.Store); ok {
		if sem := ps.TenantRAG(pr.TenantID).Semantic; sem != nil && sem.Embedder != nil {
			embedSpace = sem.Embedder.Name()
		}
	}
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
