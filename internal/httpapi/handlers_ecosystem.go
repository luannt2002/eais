package httpapi

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/safenet"
)

type consentStore = storecontracts.ConsentStore

var (
	googleSheetRe = regexp.MustCompile(`^/spreadsheets/d/([A-Za-z0-9_-]+)`)
	googleDocRe   = regexp.MustCompile(`^/document/d/([A-Za-z0-9_-]+)`)
)

func resolveSyncDownloadURL(raw string) (downloadURL, ext string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return "", "", contracts.Errorf(contracts.FaultInput, "URL tài liệu không hợp lệ (chỉ hỗ trợ http/https)")
	}
	host := strings.ToLower(u.Hostname())
	if host == "docs.google.com" {
		if m := googleSheetRe.FindStringSubmatch(u.Path); len(m) == 2 {
			gid := u.Query().Get("gid")
			if gid == "" && strings.HasPrefix(u.Fragment, "gid=") {
				gid = strings.TrimPrefix(u.Fragment, "gid=")
			}
			exp := fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=csv", m[1])
			if gid != "" {
				exp += "&gid=" + url.QueryEscape(gid)
			}
			return exp, ".csv", nil
		}
		if m := googleDocRe.FindStringSubmatch(u.Path); len(m) == 2 {
			return fmt.Sprintf("https://docs.google.com/document/d/%s/export?format=docx", m[1]), ".docx", nil
		}
	}
	lowerPath := strings.ToLower(u.Path)
	switch {
	case strings.HasSuffix(lowerPath, ".csv"):
		return u.String(), ".csv", nil
	case strings.HasSuffix(lowerPath, ".md"):
		return u.String(), ".md", nil
	default:
		return u.String(), ".txt", nil
	}
}

func (s *server) ingestSyncURL(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để đồng bộ URL", Fault: contracts.FaultPolicy})
		return
	}
	var req struct {
		Name    string `json:"name"`
		Title   string `json:"title"`
		URL     string `json:"url"`
		AgentID string `json:"agent_id"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON đồng bộ URL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	rawName := strings.TrimSpace(req.Name)
	if rawName == "" {
		rawName = strings.TrimSpace(req.Title)
	}
	if rawName == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần nhập tên tài liệu hợp lệ", Fault: contracts.FaultInput})
		return
	}
	docID := newRecordUUIDv7()
	stem := sanitizeDocStem(rawName)
	dlURL, ext, err := resolveSyncDownloadURL(req.URL)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if _, err := safenet.ValidatePublicURL(dlURL, false); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: "bị chặn bởi chính sách SSRF: " + err.Error(), Fault: contracts.FaultPolicy})
		return
	}
	client := safenet.NewClient(safenet.Options{
		Timeout:         15 * time.Second,
		MaxRedirects:    5,
		StripAuthOnHost: true,
	})
	httpReq, err := http.NewRequestWithContext(r.Context(), http.MethodGet, dlURL, nil)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "không tạo được yêu cầu tải tài liệu", Fault: contracts.FaultInput})
		return
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		if strings.Contains(err.Error(), "safenet:") {
			writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: "bị chặn bởi chính sách SSRF: " + msg, Fault: contracts.FaultPolicy})
			return
		}
		writeJSON(w, http.StatusBadGateway, errBody{Error: "không tải được tài liệu từ URL (network guard): " + msg, Fault: publicFault(fault)})
		return
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		writeJSON(w, http.StatusBadGateway, errBody{Error: fmt.Sprintf("nguồn tài liệu trả về HTTP %d (hãy kiểm tra quyền chia sẻ công khai)", resp.StatusCode), Fault: contracts.FaultInput})
		return
	}
	const maxSyncBytes = 10 << 20
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxSyncBytes+1))
	if err != nil {
		writeJSON(w, http.StatusBadGateway, errBody{Error: "không đọc được nội dung tài liệu từ URL", Fault: contracts.FaultInput})
		return
	}
	if len(raw) == 0 {
		writeJSON(w, http.StatusBadGateway, errBody{Error: "nội dung tải về rỗng", Fault: contracts.FaultInput})
		return
	}
	if len(raw) > maxSyncBytes {
		writeJSON(w, http.StatusRequestEntityTooLarge, errBody{Error: "nội dung tài liệu vượt quá giới hạn 10MB", Fault: contracts.FaultInput})
		return
	}
	pdfReader := ingestion.PdfToText{}
	parser := runtime.BuildTieredParser(s.parserCfg, func(p string) (string, error) {
		return pdfReader.PDFTextContext(r.Context(), p)
	})
	md, rep, err := parser.Parse(r.Context(), stem+ext, raw)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if rep.Status == documents.IngestRed {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: strings.Join(rep.BlockReasons, "; "), Fault: contracts.FaultInput})
		return
	}
	title := strings.TrimSpace(req.Title)
	if title == "" {
		title = rawName
	}
	md = applyUploadedTitle(md, stem+ext, title)
	mu := s.tenantIngestMutex(pr.TenantID)
	mu.Lock()
	defer mu.Unlock()
	extraScopes := uploadExtraScopes(r, req.AgentID, req.URL, "")
	err = s.withTenantIngestLock(r.Context(), pr.TenantID, func(lctx context.Context) error {
		if pr.WorkspaceID != "" {
			lctx = contracts.WithWorkspace(lctx, pr.WorkspaceID)
		}
		lctx = runtime.WithUploadScopes(lctx, extraScopes...)
		_, ierr := a.IngestUploadedDocument(lctx, docID, md)
		return ierr
	})
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if s.answerCache != nil {
		s.answerCache.InvalidateTenant(pr.TenantID)
	}
	invalidateCatalogCacheForTenant(pr.TenantID)
	invalidateDocAdvisoryCacheForTenant(pr.TenantID)
	s.notifyTenantIngest(pr.TenantID)
	s.recordAudit(r.Context(), pr.TenantID, newRecordUUIDv7(), "document.sync_url", map[string]any{
		"actor": pr.ID, "document_id": docID, "body_bytes": rep.BodyBytes, "est_tokens": rep.EstTokens,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"document_id": docID,
		"status":      rep.Status,
		"body_bytes":  rep.BodyBytes,
		"est_tokens":  rep.EstTokens,
	})
}

func (s *server) consentsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	cs, ok := any(s.st).(consentStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ nhật ký đồng ý dữ liệu", Fault: contracts.FaultCode})
		return
	}
	rows, err := cs.ListConsents(r.Context(), pr.TenantID, 50)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "consents": rows})
}

func (s *server) consentsRecord(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để ghi nhận đồng ý dữ liệu", Fault: contracts.FaultPolicy})
		return
	}
	cs, ok := any(s.st).(consentStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ nhật ký đồng ý dữ liệu", Fault: contracts.FaultCode})
		return
	}
	var req storecontracts.ConsentRecord
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON ghi nhận đồng ý không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	req.RecordedBy = pr.ID
	saved, err := cs.RecordConsent(r.Context(), pr.TenantID, req)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, saved.ID, "compliance.consent", map[string]any{
		"actor": pr.ID, "subject": saved.Subject, "purpose": saved.Purpose, "granted": saved.Granted,
	}, time.Now().UTC())
	writeJSON(w, http.StatusCreated, saved)
}

func (s *server) oauthWellKnown(w http.ResponseWriter, r *http.Request) {
	issuer := strings.TrimSpace(os.Getenv("EAIS_SSO_ISSUER"))
	jwksURI := strings.TrimSpace(os.Getenv("EAIS_SSO_JWKS_URL"))
	scheme := "http"
	if r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https") {
		scheme = "https"
	}
	origin := scheme + "://" + r.Host
	payload := map[string]any{
		"resource":                 origin,
		"mcp_endpoint":             origin + "/v1/mcp",
		"bearer_methods_supported": []string{"header"},
		"pkce_methods_supported":   []string{"S256"},
		"response_types_supported": []string{"code"},
		"grant_types_supported":    []string{"authorization_code"},
		"authorization_servers":    []string{},
		"scopes_supported":         []string{"knowledge.read", "metrics.read", "documents.read"},
	}
	if issuer != "" {
		payload["issuer"] = issuer
		payload["authorization_servers"] = []string{issuer}
	}
	if jwksURI != "" {
		payload["jwks_uri"] = jwksURI
	}
	writeJSON(w, http.StatusOK, payload)
}

func (s *server) channelsStatusGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":            pr.TenantID,
		"ssrf_media_guard":     true,
		"room_context_window":  20,
		"message_coalescer_ok": true,
		"supported_channels":   []string{"web", "webhook", "messaging", "callback"},
		"webhook_endpoint":     "/v1/ask",
		"stream_endpoint":      "/v1/ask/stream",
		"mcp_endpoint":         "/v1/mcp",
	})
}
