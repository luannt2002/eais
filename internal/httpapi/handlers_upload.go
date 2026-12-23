package httpapi

import (
	"context"
	"errors"
	"github.com/luannt2002/eais/internal/runtime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/intelligence/rag"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

const maxUploadBytes = 20 << 20

func (s *server) tenantIngestMutex(tenant contracts.TenantID) *sync.Mutex {
	s.tenantLockMu.Lock()
	defer s.tenantLockMu.Unlock()
	if s.tenantIngestMu == nil {
		s.tenantIngestMu = make(map[contracts.TenantID]*sync.Mutex)
	}
	mu := s.tenantIngestMu[tenant]
	if mu == nil {
		mu = &sync.Mutex{}
		s.tenantIngestMu[tenant] = mu
	}
	return mu
}

var safeDocStemRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)

func sanitizeDocStem(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	folded := normalization.Fold(stem)
	clean := strings.Trim(safeDocStemRe.ReplaceAllString(folded, "_"), "_")
	if clean == "" {
		return "document"
	}
	return strings.ToLower(clean)
}

func writeFileAtomic(dir, filename string, data []byte) error {
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(dir, ".upload-*.tmp")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Chmod(0o600); err != nil {
		_ = tmp.Close()
		_ = os.Remove(tmpPath)
		return err
	}
	if err := tmp.Close(); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	if err := os.Rename(tmpPath, filepath.Join(dir, filename)); err != nil {
		_ = os.Remove(tmpPath)
		return err
	}
	return nil
}

func (s *server) canUploadDocument(pr contracts.Principal) bool {
	if s.fullAccess(pr) {
		return true
	}
	a, ok := s.appFor(pr)
	if !ok {
		return false
	}
	return a.RT.Policy.Allows(pr, policy.CapDocumentsManage) ||
		a.RT.Policy.Allows(pr, policy.CapAgentsManage)
}

func (s *server) uploadDocument(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	deadline(w, ingestTimeout+time.Minute)
	if !s.canUploadDocument(pr) {
		s.cnt.IngestDenied.Add(1)
		writeJSON(w, http.StatusForbidden, errBody{Error: "vai của bạn không được phép tải lên tài liệu", Fault: contracts.FaultPolicy})
		return
	}
	releaseGlobal, okSlot := tryAcquireUploadSlot()
	if !okSlot {
		writeJSON(w, http.StatusTooManyRequests, errBody{Error: "máy chủ đang bận xử lý tải lên; thử lại sau", Fault: contracts.FaultData})
		return
	}
	tmu := s.tenantIngestMutex(pr.TenantID)
	if !tmu.TryLock() {
		releaseGlobal()
		writeJSON(w, http.StatusConflict, errBody{Error: "đang có một lần nạp hoặc tải lên khác; thử lại sau", Fault: contracts.FaultData})
		return
	}
	unlockSync := true
	defer func() {
		if unlockSync {
			tmu.Unlock()
			releaseGlobal()
		}
	}()

	streamed, streamErr := streamMultipartUpload(w, r, maxUploadBytes)
	if streamErr != nil {
		switch {
		case errors.Is(streamErr, errUploadTooLarge):
			writeJSON(w, http.StatusRequestEntityTooLarge, errBody{Error: streamErr.Error(), Fault: contracts.FaultInput})
		case errors.Is(streamErr, errUploadMissingFile), errors.Is(streamErr, errUploadNotMultipart):
			writeJSON(w, http.StatusBadRequest, errBody{Error: streamErr.Error(), Fault: contracts.FaultInput})
		default:
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "lỗi lưu tạm tệp tải lên", Fault: contracts.FaultCode})
		}
		return
	}
	defer streamed.Cleanup()

	data, err := os.ReadFile(streamed.TempPath)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không đọc được tệp tạm tải lên", Fault: contracts.FaultCode})
		return
	}
	filename := streamed.Filename

	job, err := s.jobs.Create(pr.TenantID, filename)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.jobs.MarkRunning(pr.TenantID, job.ID)

	pdfReader := ingestion.PdfToText{}
	parser := runtime.BuildTieredParser(s.enterpriseCfg, func(p string) (string, error) {
		return pdfReader.PDFTextContext(r.Context(), p)
	})
	md, dryRunRep, err := parser.Parse(r.Context(), filename, data)
	if err != nil {
		s.jobs.MarkFailed(pr.TenantID, job.ID, err.Error())
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if dryRunRep.Status == rag.IngestRed {
		reason := strings.Join(dryRunRep.BlockReasons, "; ")
		if reason == "" {
			reason = "tệp không đạt cổng kiểm tra chất lượng đầu vào"
		}
		s.jobs.MarkFailed(pr.TenantID, job.ID, reason)
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{
			"error":         reason,
			"fault":         contracts.FaultInput,
			"ingest_report": ingestReportView(dryRunRep),
		})
		return
	}

	targetApp, ok := s.appFor(pr)
	if !ok {
		s.jobs.MarkFailed(pr.TenantID, job.ID, "tenant chưa được nạp trên máy chủ")
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}

	if title := strings.TrimSpace(streamed.Title); title != "" {
		md = applyUploadedTitle(md, filename, title)
	} else if baseTitle := strings.TrimSuffix(filepath.Base(strings.TrimSpace(filename)), filepath.Ext(filename)); baseTitle != "" {
		md = applyUploadedTitle(md, filename, baseTitle)
	}
	validFrom := streamed.ValidFrom
	validTo := streamed.ValidTo
	if validFrom != "" || validTo != "" {
		withFM, fmErr := rag.WithBiTemporalFrontmatter(md, validFrom, validTo)
		if fmErr != nil {
			s.jobs.MarkFailed(pr.TenantID, job.ID, fmErr.Error())
			writeJSON(w, http.StatusBadRequest, errBody{Error: fmErr.Error(), Fault: contracts.FaultInput})
			return
		}
		md = withFM
	}
	docStem := newRecordUUIDv7()
	extraScopes := uploadExtraScopes(r, "", "", filepath.Base(strings.TrimSpace(filename)))
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("async")), "true") {
		unlockSync = false
		s.bgWG.Add(1)
		go func() {
			defer s.bgWG.Done()
			defer func() {
				if rec := recover(); rec != nil {
					s.jobs.MarkFailed(pr.TenantID, job.ID, "async ingest panicked")
				}
				tmu.Unlock()
				releaseGlobal()
			}()
			bgCtx, bgCancel := context.WithTimeout(s.shutdownCtx(), ingestTimeout)
			defer bgCancel()
			if err := s.withTenantIngestLock(bgCtx, pr.TenantID, func(lctx context.Context) error {
				if pr.WorkspaceID != "" {
					lctx = contracts.WithWorkspace(lctx, pr.WorkspaceID)
				}
				lctx = runtime.WithUploadScopes(lctx, extraScopes...)
				return persistUploadedMarkdown(lctx, targetApp, docStem, md)
			}); err != nil {
				_, msg := traces.SanitizeError(err)
				s.jobs.MarkFailed(pr.TenantID, job.ID, msg)
				return
			}
			if s.answerCache != nil {
				s.answerCache.InvalidateTenant(pr.TenantID)
			}
			s.notifyTenantIngest(pr.TenantID)
			_, _ = s.jobs.MarkCompleted(pr.TenantID, job.ID, docStem, dryRunRep.TotalChunks)
		}()
		writeJSON(w, http.StatusAccepted, map[string]any{"job": job, "async": true, "ingest_report": ingestReportView(dryRunRep)})
		return
	}
	ctx, cancel := context.WithTimeout(context.WithoutCancel(r.Context()), ingestTimeout)
	defer cancel()
	if err := s.withTenantIngestLock(ctx, pr.TenantID, func(lctx context.Context) error {
		if pr.WorkspaceID != "" {
			lctx = contracts.WithWorkspace(lctx, pr.WorkspaceID)
		}
		lctx = runtime.WithUploadScopes(lctx, extraScopes...)
		return persistUploadedMarkdown(lctx, targetApp, docStem, md)
	}); err != nil {
		_, msg := traces.SanitizeError(err)
		s.jobs.MarkFailed(pr.TenantID, job.ID, msg)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(contracts.FaultOf(err))})
		return
	}
	if s.answerCache != nil {
		s.answerCache.InvalidateTenant(pr.TenantID)
	}
	s.notifyTenantIngest(pr.TenantID)

	doneJob, _ := s.jobs.MarkCompleted(pr.TenantID, job.ID, docStem, dryRunRep.TotalChunks)
	writeJSON(w, http.StatusOK, map[string]any{
		"job":           doneJob,
		"markdown":      md,
		"reloaded":      true,
		"ingest_report": ingestReportView(dryRunRep),
	})
}

func persistUploadedMarkdown(ctx context.Context, targetApp *runtime.App, docStem, md string) error {
	if strings.TrimSpace(targetApp.DataRoot) == "" {
		_, err := targetApp.IngestUploadedDocument(ctx, docStem, md)
		return err
	}
	docsDir := filepath.Join(targetApp.TenantDir(), "docs")
	targetPath := filepath.Join(docsDir, docStem+".md")
	prevData, prevErr := os.ReadFile(targetPath)
	if err := writeFileAtomic(docsDir, docStem+".md", []byte(md)); err != nil {
		return contracts.Errorf(contracts.FaultCode, "không ghi được tệp Markdown đã chuyển đổi")
	}
	if _, err := targetApp.Ingest(ctx); err != nil {
		if prevErr == nil {
			_ = writeFileAtomic(docsDir, docStem+".md", prevData)
		} else {
			_ = os.Remove(targetPath)
		}
		return err
	}
	return nil
}

func (s *server) jobGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	id := r.PathValue("id")
	job, ok := s.jobs.Get(pr.TenantID, id)
	if !ok {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy tác vụ nạp với mã này", Fault: contracts.FaultInput})
		return
	}
	writeJSON(w, http.StatusOK, job)
}

type documentLister = storecontracts.DocumentLister

type documentDeleter = storecontracts.DocumentDeleter

func (s *server) documentDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xóa tài liệu", Fault: contracts.FaultPolicy})
		return
	}
	docID := strings.TrimSpace(r.PathValue("id"))
	if docID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu mã tài liệu cần xóa", Fault: contracts.FaultInput})
		return
	}
	dd, ok := any(s.st).(documentDeleter)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ hiện tại chưa hỗ trợ xóa tài liệu", Fault: contracts.FaultCode})
		return
	}
	deleted, err := dd.DeleteDocument(contracts.WithTenant(r.Context(), pr.TenantID), docID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if deleted == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy tài liệu với mã này", Fault: contracts.FaultInput})
		return
	}
	if s.answerCache != nil {
		s.answerCache.InvalidateTenant(pr.TenantID)
	}
	s.notifyTenantIngest(pr.TenantID)
	s.recordAudit(r.Context(), pr.TenantID, "doc-delete:"+docID, "document.delete", map[string]any{
		"principal":   pr.ID,
		"document_id": docID,
		"rows":        deleted,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"deleted": true, "document_id": docID, "rows": deleted})
}

func canReadDocumentACL(pr contracts.Principal, acl []string, full bool) bool {
	if full || len(acl) == 0 {
		return true
	}
	for _, allowed := range acl {
		if allowed == "*" {
			return true
		}
		for _, role := range pr.Roles {
			if role == allowed {
				return true
			}
		}
	}
	return false
}
