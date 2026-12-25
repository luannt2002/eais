package httpapi

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/plugins/sheetops"
)

func readLimitedBytes(r io.Reader, limit int64) ([]byte, error) {
	return io.ReadAll(io.LimitReader(r, limit))
}

func (s *server) sheetOpsAutoFix(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	primaryBytes, err := s.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	var rules sheetops.AuditRuleSet
	if allRules := s.loadAllSheetOpsRules(r.Context(), pr.TenantID); len(allRules) > 0 {
		if _, matched, ok := sheetops.SelectBestRuleProfile(primaryBytes, allRules); ok {
			rules = matched
		}
	}
	fixedBytes, changes, err := sheetops.AutoFixWorkbook(primaryBytes, rules)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.autofix", pr.ID, map[string]any{
		"change_count": len(changes),
	}, time.Now())
	if strings.EqualFold(r.FormValue("format"), "json") {
		rawChanges, _ := json.Marshal(changes)
		writeJSON(w, http.StatusOK, map[string]any{
			"ok":           true,
			"change_count": len(changes),
			"changes":      json.RawMessage(rawChanges),
		})
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_autofixed.xlsx"`)
	w.Header().Set("X-SheetOps-Fix-Count", strconv.Itoa(len(changes)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(fixedBytes)
}

func (s *server) sheetOpsRouteIntent(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body struct {
		Query    string `json:"query"`
		Filename string `json:"filename"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON định tuyến không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	h, found := s.loadSheetOpsHarness(r.Context(), pr.TenantID)
	if !found {
		writeJSON(w, http.StatusOK, sheetops.RouteDecision{Matched: false})
		return
	}
	decision := sheetops.RouteTenantIntent(h, body.Query, body.Filename)
	writeJSON(w, http.StatusOK, decision)
}

func (s *server) sheetOpsDetectHandler(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	h, found := s.loadSheetOpsHarness(r.Context(), pr.TenantID)
	if !found || len(h.Handlers) == 0 {
		writeJSON(w, http.StatusOK, sheetops.HandlerDetection{Matched: false})
		return
	}
	var filename, sheetURL string
	var sheets, headers []string
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
		if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được dữ liệu tải lên", Fault: contracts.FaultInput})
			return
		}
		sheetURL = strings.TrimSpace(r.FormValue("sheet_url"))
		filename = strings.TrimSpace(r.FormValue("filename"))
		if file, hdr, err := r.FormFile("file"); err == nil {
			defer file.Close()
			if filename == "" && hdr != nil {
				filename = hdr.Filename
			}
			if strings.HasSuffix(strings.ToLower(filename), ".xlsx") {
				if raw, rerr := readLimitedBytes(file, maxSheetOpsUploadBytes); rerr == nil && len(raw) > 0 {
					sheets, headers = sheetops.ExtractWorkbookSignatures(raw)
				}
			}
		} else if sheetURL != "" {
			if raw, ferr := sheetops.FetchWorkbookFromHTTPS(r.Context(), sheetURL, maxSheetOpsUploadBytes); ferr == nil && len(raw) > 0 {
				sheets, headers = sheetops.ExtractWorkbookSignatures(raw)
			}
		}
	} else {
		var body struct {
			Filename string   `json:"filename"`
			SheetURL string   `json:"sheet_url"`
			Sheets   []string `json:"sheets"`
			Headers  []string `json:"headers"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON nhận diện đầu việc không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		filename, sheetURL, sheets, headers = body.Filename, body.SheetURL, body.Sheets, body.Headers
	}
	writeJSON(w, http.StatusOK, sheetops.DetectWorkflowHandler(h, filename, sheets, headers, sheetURL))
}

func (s *server) sheetOpsAssist(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	app, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if app.Model == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "máy chủ chưa cấu hình LLM gateway cho tenant này", Fault: contracts.FaultCode})
		return
	}
	var rawQuery, filename, rawContext string
	ct := strings.ToLower(strings.TrimSpace(r.Header.Get("Content-Type")))
	if strings.HasPrefix(ct, "multipart/form-data") {
		r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
		if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được tệp đính kèm gửi lên trợ lý", Fault: contracts.FaultInput})
			return
		}
		rawQuery = strings.TrimSpace(r.FormValue("query"))
		filename = strings.TrimSpace(r.FormValue("filename"))
		rawContext = strings.TrimSpace(r.FormValue("context_text"))
		if file, hdr, err := r.FormFile("file"); err == nil {
			defer file.Close()
			if filename == "" && hdr != nil {
				filename = hdr.Filename
			}
			if rawBytes, rerr := readLimitedBytes(file, maxSheetOpsUploadBytes); rerr == nil && len(rawBytes) > 0 {
				if extracted := extractAssistDocumentText(r.Context(), filename, rawBytes); extracted != "" {
					if rawContext != "" {
						rawContext += "\n\n"
					}
					rawContext += "[NỘI DUNG TỆP ĐÍNH KÈM: " + filename + "]\n" + extracted
				}
			}
		}
	} else {
		var body struct {
			Query       string `json:"query"`
			Filename    string `json:"filename,omitempty"`
			ContextText string `json:"context_text,omitempty"`
		}
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&body); err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON yêu cầu trợ lý không hợp lệ", Fault: contracts.FaultInput})
			return
		}
		rawQuery = strings.TrimSpace(body.Query)
		filename = strings.TrimSpace(body.Filename)
		rawContext = strings.TrimSpace(body.ContextText)
	}
	if rawQuery == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "vui lòng nhập câu hỏi hoặc chỉ đạo cần AI hỗ trợ", Fault: contracts.FaultInput})
		return
	}

	dlpRedacted := false
	safeQuery := rawQuery
	safeContext := rawContext
	if app.DLP != nil {
		if scrubbed, hit := app.DLP.Scrub(safeQuery); hit {
			safeQuery = scrubbed
			dlpRedacted = true
		}
		if safeContext != "" {
			if scrubbed, hit := app.DLP.Scrub(safeContext); hit {
				safeContext = scrubbed
				dlpRedacted = true
			}
		}
	}

	cfg, _ := s.loadSheetOpsConfig(r.Context(), pr.TenantID)
	h, _ := s.loadSheetOpsHarness(r.Context(), pr.TenantID)
	masterVars := s.loadSheetOpsMasterVars(r.Context(), pr.TenantID)
	decision := sheetops.RouteTenantIntent(h, safeQuery, filename)
	sysPrompt := sheetops.BuildAssistSystemPrompt(cfg, h, decision, masterVars)

	userPrompt := safeQuery
	if safeContext != "" {
		userPrompt = safeQuery + "\n\n[VERIFIED CONTEXT]\n" + safeContext
	}

	ctx, cancel := context.WithTimeout(r.Context(), s.askTimeout)
	defer cancel()
	draft, err := app.Model.Generate(ctx, models.Request{
		Question:  userPrompt,
		Role:      sysPrompt,
		RawPrompt: true,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errBody{Error: "không thể gọi LLM gateway: " + err.Error(), Fault: contracts.FaultCode})
		return
	}
	modelName := strings.TrimSpace(draft.Model)
	if modelName == "" {
		modelName = app.Model.Name
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.assist", pr.ID, map[string]any{
		"matched":      decision.Matched,
		"dlp_redacted": dlpRedacted,
		"model":        modelName,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":           true,
		"answer":       strings.TrimSpace(draft.Text),
		"model":        modelName,
		"dlp_redacted": dlpRedacted,
		"route":        decision,
	})
}

func extractAssistDocumentText(ctx context.Context, filename string, raw []byte) string {
	const maxChars = 24000
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	var text string
	switch ext {
	case ".pdf":
		text = extractPDFTextWithOCRFallback(ctx, raw)
	case ".png", ".jpg", ".jpeg":
		text = ocrImageBytesWithTesseract(ctx, ext, raw)
	case ".txt", ".md", ".csv":
		text = strings.TrimSpace(string(raw))
	default:
		return ""
	}
	if len(text) > maxChars {
		return text[:maxChars]
	}
	return text
}

func extractPDFTextWithOCRFallback(ctx context.Context, raw []byte) string {
	tmpDir, err := os.MkdirTemp("", "eais-assist-pdf-*")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(tmpDir)
	inPath := filepath.Join(tmpDir, "doc.pdf")
	if err := os.WriteFile(inPath, raw, 0o600); err != nil {
		return ""
	}
	if bin, err := exec.LookPath("pdftotext"); err == nil {
		runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		out, oerr := exec.CommandContext(runCtx, bin, inPath, "-").Output()
		cancel()
		if oerr == nil && len(strings.TrimSpace(string(out))) >= 40 {
			return strings.TrimSpace(string(out))
		}
	}
	return ocrPDFPages(ctx, inPath, tmpDir)
}

func ocrPDFPages(ctx context.Context, pdfPath, tmpDir string) string {
	ppmBin, err := exec.LookPath("pdftoppm")
	if err != nil {
		return ""
	}
	tessBin, err := exec.LookPath("tesseract")
	if err != nil {
		return ""
	}
	runCtx, cancel := context.WithTimeout(ctx, 25*time.Second)
	defer cancel()
	prefix := filepath.Join(tmpDir, "page")
	if exec.CommandContext(runCtx, ppmBin, "-png", "-r", "180", "-f", "1", "-l", "4", pdfPath, prefix).Run() != nil {
		return ""
	}
	matches, _ := filepath.Glob(prefix + "-*.png")
	var sb strings.Builder
	for _, img := range matches {
		out, oerr := exec.CommandContext(runCtx, tessBin, img, "stdout", "-l", "vie+eng").Output()
		if oerr == nil && len(out) > 0 {
			sb.WriteString(strings.TrimSpace(string(out)))
			sb.WriteString("\n\n")
		}
	}
	return strings.TrimSpace(sb.String())
}

func ocrImageBytesWithTesseract(ctx context.Context, ext string, raw []byte) string {
	tessBin, err := exec.LookPath("tesseract")
	if err != nil {
		return ""
	}
	tmpDir, err := os.MkdirTemp("", "eais-assist-img-*")
	if err != nil {
		return ""
	}
	defer os.RemoveAll(tmpDir)
	imgPath := filepath.Join(tmpDir, "doc"+ext)
	if os.WriteFile(imgPath, raw, 0o600) != nil {
		return ""
	}
	runCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	out, err := exec.CommandContext(runCtx, tessBin, imgPath, "stdout", "-l", "vie+eng").Output()
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(out))
}

func (s *server) sheetOpsDiff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes*2)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes * 2); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được 2 tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	baseBytes, err := s.readWorkbookFromRequest(r, pr.TenantID, "base_file", "base_url", "base_asset")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "bản gốc: " + err.Error(), Fault: contracts.FaultInput})
		return
	}
	targetBytes, err := s.readWorkbookFromRequest(r, pr.TenantID, "target_file", "target_url", "target_asset")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "bản mới: " + err.Error(), Fault: contracts.FaultInput})
		return
	}
	rep, err := sheetops.CompareWorkbooks(
		baseBytes,
		targetBytes,
		r.FormValue("sheet"),
		r.FormValue("key_col"),
		r.FormValue("value_col"),
	)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.diff", pr.ID, map[string]any{
		"added":   rep.AddedCount,
		"removed": rep.RemovedCount,
		"changed": rep.ChangedCount,
	}, time.Now())
	writeJSON(w, http.StatusOK, rep)
}

func (s *server) sheetOpsMerge(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes*4)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes * 4); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được danh sách tệp Excel tải lên", Fault: contracts.FaultInput})
		return
	}
	headers := r.MultipartForm.File["files"]
	if len(headers) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "vui lòng chọn ít nhất 1 tệp Excel (.xlsx) để gộp", Fault: contracts.FaultInput})
		return
	}
	named := make([]sheetops.NamedWorkbook, 0, len(headers))
	for _, hdr := range headers {
		if hdr == nil {
			continue
		}
		f, err := hdr.Open()
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không mở được tệp " + hdr.Filename, Fault: contracts.FaultInput})
			return
		}
		raw, rerr := readLimitedBytes(f, maxSheetOpsUploadBytes)
		_ = f.Close()
		if rerr != nil || len(raw) == 0 {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được nội dung tệp " + hdr.Filename, Fault: contracts.FaultInput})
			return
		}
		if normalized, _, nerr := sheetops.NormalizeTabularToXLSX(raw, hdr.Filename); nerr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: hdr.Filename + ": " + nerr.Error(), Fault: contracts.FaultInput})
			return
		} else {
			raw = normalized
		}
		named = append(named, sheetops.NamedWorkbook{Name: hdr.Filename, Data: raw})
	}
	mergedBytes, summary, err := sheetops.MergeWorkbooks(named, r.FormValue("sheet"))
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.merge", pr.ID, map[string]any{
		"file_count": summary.FileCount,
		"total_rows": summary.TotalRows,
	}, time.Now())
	if strings.EqualFold(r.FormValue("format"), "json") {
		writeJSON(w, http.StatusOK, summary)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="sheetops_tong_hop.xlsx"`)
	w.Header().Set("X-SheetOps-Merge-Rows", strconv.Itoa(summary.TotalRows))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(mergedBytes)
}

func (s *server) sheetOpsTemplatePlaceholders(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	name := strings.TrimSpace(r.PathValue("name"))
	if name == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu tên mẫu văn bản", Fault: contracts.FaultInput})
		return
	}
	raw, err := s.loadSheetOpsTemplate(r.Context(), pr.TenantID, name)
	if err != nil {
		writeJSON(w, http.StatusNotFound, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	vars, rowFields, err := sheetops.ExtractDocxPlaceholders(raw)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"name":         name,
		"placeholders": vars,
		"row_fields":   rowFields,
	})
}

func (s *server) sheetOpsCompareScenarios(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body struct {
		Title     string                    `json:"title"`
		Scenarios []sheetops.ScenarioColumn `json:"scenarios"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON so sánh phương án không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if len(body.Scenarios) == 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần ít nhất 1 phương án để xuất bảng so sánh", Fault: contracts.FaultInput})
		return
	}
	xlsxBytes, err := sheetops.BuildScenarioComparisonXLSX(body.Title, body.Scenarios)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.compare_scenarios", pr.ID, map[string]any{
		"scenario_count": len(body.Scenarios),
	}, time.Now())
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="so_sanh_phuong_an.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xlsxBytes)
}

func (s *server) sheetOpsAggregate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxSheetOpsUploadBytes)
	if err := r.ParseMultipartForm(maxSheetOpsUploadBytes); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không đọc được tệp bảng tính tải lên", Fault: contracts.FaultInput})
		return
	}
	raw, err := s.readWorkbookFromRequest(r, pr.TenantID, "file", "sheet_url", "asset_name")
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	rep, xlsxBytes, err := sheetops.AggregateWorkbook(
		raw,
		r.FormValue("sheet"),
		r.FormValue("group_col"),
		r.FormValue("value_col"),
	)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sheetops.aggregate", pr.ID, map[string]any{
		"group_count": rep.GroupCount,
		"total_rows":  rep.TotalRows,
	}, time.Now())
	if strings.EqualFold(r.FormValue("format"), "json") {
		writeJSON(w, http.StatusOK, rep)
		return
	}
	w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	w.Header().Set("Content-Disposition", `attachment; filename="tong_hop_nhom.xlsx"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xlsxBytes)
}
