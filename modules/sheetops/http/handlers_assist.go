package sheetopshttp

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/plugins/sheetops"
)

const (
	maxAssistContextRunes = 24000
	maxAssistOCRPages     = 20
)

type assistExtractResult struct {
	Text           string
	TruncatedRunes bool
	PagesTotal     int
	PagesProcessed int
	TruncatedPages int
}

func TruncateRunes(s string, maxRunes int) (string, bool) {
	if maxRunes <= 0 {
		return "", s != ""
	}
	runes := []rune(s)
	if len(runes) <= maxRunes {
		return s, false
	}
	return string(runes[:maxRunes]), true
}

func (h *Handler) assist(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if !h.hasTenant(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if h.deps.CallModel == nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "máy chủ chưa cấu hình LLM gateway cho tenant này", Fault: contracts.FaultCode})
		return
	}
	var rawQuery, filename, rawContext string
	var extractMeta assistExtractResult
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
				extractMeta = extractAssistDocument(r.Context(), filename, rawBytes)
				if extractMeta.Text != "" {
					if rawContext != "" {
						rawContext += "\n\n"
					}
					rawContext += "[NỘI DUNG TỆP ĐÍNH KÈM: " + filename + "]\n" + extractMeta.Text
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
	if guardrails.IsPromptInjection(rawQuery) || guardrails.IsPromptInjection(rawContext) {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: "yêu cầu vi phạm chính sách bảo mật (prompt injection)", Fault: contracts.FaultPolicy})
		return
	}

	dlpRedacted := false
	safeQuery := rawQuery
	safeContext := rawContext
	var dlpGuard *guardrails.DLPGuard
	if h.deps.ResolveDLP != nil {
		dlpGuard = h.deps.ResolveDLP(pr)
	}
	if dlpGuard == nil {
		dlpGuard = h.deps.DefaultDLP
	}
	if dlpGuard != nil {
		if scrubbed, hit := dlpGuard.Scrub(safeQuery); hit {
			safeQuery = scrubbed
			dlpRedacted = true
		}
		if safeContext != "" {
			if scrubbed, hit := dlpGuard.Scrub(safeContext); hit {
				safeContext = scrubbed
				dlpRedacted = true
			}
		}
	}

	cfg, _ := h.loadConfig(r.Context(), pr.TenantID)
	th, _ := h.loadHarness(r.Context(), pr.TenantID)
	masterVars := h.loadMasterVars(r.Context(), pr.TenantID)
	decision := sheetops.RouteTenantIntent(th, safeQuery, filename)
	sysPrompt := sheetops.BuildAssistSystemPrompt(cfg, th, decision, masterVars)

	userPrompt := safeQuery
	if safeContext != "" {
		userPrompt = safeQuery + "\n\n[VERIFIED CONTEXT]\n" + safeContext
	}

	timeout := h.deps.AskTimeout
	if timeout <= 0 {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(r.Context(), timeout)
	defer cancel()
	draft, modelName, err := h.deps.CallModel(ctx, pr, module.GenerateRequest{
		Question:  userPrompt,
		Role:      sysPrompt,
		RawPrompt: true,
	})
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errBody{Error: "không thể gọi LLM gateway: " + err.Error(), Fault: contracts.FaultCode})
		return
	}
	answer := strings.TrimSpace(draft.Text)
	if dlpGuard != nil {
		if scrubbed, hit := dlpGuard.Scrub(answer); hit {
			answer = scrubbed
			dlpRedacted = true
		}
	}
	h.recordAudit(r, pr, "sheetops.assist", map[string]any{
		"matched":             decision.Matched,
		"dlp_redacted":        dlpRedacted,
		"model":               modelName,
		"ocr_truncated_pages": extractMeta.TruncatedPages,
	})
	resp := map[string]any{
		"ok":           true,
		"answer":       answer,
		"model":        modelName,
		"dlp_redacted": dlpRedacted,
		"route":        decision,
	}
	if extractMeta.TruncatedPages > 0 || extractMeta.TruncatedRunes {
		resp["extraction_warning"] = map[string]any{
			"pages_total":     extractMeta.PagesTotal,
			"pages_processed": extractMeta.PagesProcessed,
			"truncated_pages": extractMeta.TruncatedPages,
			"truncated_runes": extractMeta.TruncatedRunes,
		}
	}
	writeJSON(w, http.StatusOK, resp)
}

func extractAssistDocument(ctx context.Context, filename string, raw []byte) assistExtractResult {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(filename)))
	var res assistExtractResult
	switch ext {
	case ".pdf":
		res = extractPDFWithOCRFallback(ctx, raw)
	case ".png", ".jpg", ".jpeg":
		res.Text = ocrImageBytesWithTesseract(ctx, ext, raw)
		res.PagesTotal = 1
		if res.Text != "" {
			res.PagesProcessed = 1
		}
	case ".txt", ".md", ".csv":
		res.Text = strings.TrimSpace(string(raw))
	default:
		return assistExtractResult{}
	}
	res.Text, res.TruncatedRunes = TruncateRunes(res.Text, maxAssistContextRunes)
	return res
}

func extractPDFWithOCRFallback(ctx context.Context, raw []byte) assistExtractResult {
	tmpDir, err := os.MkdirTemp("", "eais-assist-pdf-*")
	if err != nil {
		return assistExtractResult{}
	}
	defer os.RemoveAll(tmpDir)
	inPath := filepath.Join(tmpDir, "doc.pdf")
	if err := os.WriteFile(inPath, raw, 0o600); err != nil {
		return assistExtractResult{}
	}
	totalPages := countPDFPages(ctx, inPath)
	if bin, err := exec.LookPath("pdftotext"); err == nil {
		runCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
		out, oerr := exec.CommandContext(runCtx, bin, inPath, "-").Output()
		cancel()
		if oerr == nil && len(strings.TrimSpace(string(out))) >= 40 {
			return assistExtractResult{Text: strings.TrimSpace(string(out)), PagesTotal: totalPages, PagesProcessed: totalPages}
		}
	}
	return ocrPDFPages(ctx, inPath, tmpDir, totalPages)
}

func countPDFPages(ctx context.Context, pdfPath string) int {
	bin, err := exec.LookPath("pdfinfo")
	if err != nil {
		return 0
	}
	runCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(runCtx, bin, pdfPath).Output()
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(out), "\n") {
		if strings.HasPrefix(line, "Pages:") {
			n, _ := strconv.Atoi(strings.TrimSpace(strings.TrimPrefix(line, "Pages:")))
			return n
		}
	}
	return 0
}

func ocrPDFPages(ctx context.Context, pdfPath, tmpDir string, totalPages int) assistExtractResult {
	ppmBin, err := exec.LookPath("pdftoppm")
	if err != nil {
		return assistExtractResult{PagesTotal: totalPages}
	}
	tessBin, err := exec.LookPath("tesseract")
	if err != nil {
		return assistExtractResult{PagesTotal: totalPages}
	}
	runCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	prefix := filepath.Join(tmpDir, "page")
	if exec.CommandContext(runCtx, ppmBin, "-png", "-r", "180", "-f", "1", "-l", strconv.Itoa(maxAssistOCRPages), pdfPath, prefix).Run() != nil {
		return assistExtractResult{PagesTotal: totalPages}
	}
	matches, _ := filepath.Glob(prefix + "-*.png")
	sort.Slice(matches, func(i, j int) bool {
		return ParseOCRPageNum(matches[i]) < ParseOCRPageNum(matches[j])
	})
	var sb strings.Builder
	for _, img := range matches {
		out, oerr := exec.CommandContext(runCtx, tessBin, img, "stdout", "-l", "vie+eng").Output()
		if oerr == nil && len(out) > 0 {
			sb.WriteString(strings.TrimSpace(string(out)))
			sb.WriteString("\n\n")
		}
	}
	processed := len(matches)
	truncated := 0
	if totalPages > processed {
		truncated = totalPages - processed
	}
	return assistExtractResult{
		Text:           strings.TrimSpace(sb.String()),
		PagesTotal:     totalPages,
		PagesProcessed: processed,
		TruncatedPages: truncated,
	}
}

func ParseOCRPageNum(path string) int {
	base := strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	idx := strings.LastIndex(base, "-")
	if idx < 0 {
		return 0
	}
	n, _ := strconv.Atoi(base[idx+1:])
	return n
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
