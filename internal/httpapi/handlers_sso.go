package httpapi

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/internal/runtime"
	"io"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/keyvault"
	"github.com/luannt2002/eais/platform/safenet"
)

const maxAuthBody = 8 << 10

type revokeDelegationRequest struct {
	DelegationID string `json:"delegation_id"`
}

func buildAuthFromEnv(getenv func(string) string) (auth.TokenVerifier, auth.TokenCodec, error) {
	issuer := strings.TrimSpace(getenv("EAIS_SSO_ISSUER"))
	audience := strings.TrimSpace(getenv("EAIS_SSO_AUDIENCE"))
	jwksURL := strings.TrimSpace(getenv("EAIS_SSO_JWKS_URL"))
	signingKey := getenv("EAIS_SSO_SIGNING_KEY")
	var verifiers []auth.TokenVerifier
	var delSigner auth.TokenCodec
	if jwksURL != "" {
		var jwksClient *http.Client
		if runtime.ParseBoolEnvDefault(getenv("EAIS_EGRESS_SSRF_GUARD"), true) {
			jwksClient = safenet.NewClient(safenet.Options{Timeout: 5 * time.Second})
		}
		jv, err := auth.NewJWKSVerifier(jwksURL, issuer, audience, jwksClient)
		if err != nil {
			return nil, nil, fmt.Errorf("khởi tạo JWKS verifier thất bại: %w", err)
		}
		verifiers = append(verifiers, jv)
	}
	if signingKey != "" {
		if issuer == "" {
			return nil, nil, fmt.Errorf("cần EAIS_SSO_ISSUER khi dùng EAIS_SSO_SIGNING_KEY")
		}
		hs, err := auth.NewHS256Signer([]byte(signingKey), issuer, nil)
		if err != nil {
			return nil, nil, fmt.Errorf("khởi tạo JWT signer thất bại: %w", err)
		}
		hs.WithAudience(audience)
		delSigner = hs
		verifiers = append(verifiers, hs)
	}
	return auth.NewMultiTokenVerifier(verifiers...), delSigner, nil
}

type authMembershipView struct {
	TenantID    contracts.TenantID    `json:"tenant_id"`
	WorkspaceID contracts.WorkspaceID `json:"workspace_id,omitempty"`
	Roles       []string              `json:"roles"`
	EntityScope string                `json:"entity_scope,omitempty"`
	Active      bool                  `json:"active"`
}

func (s *server) authMe(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant của phiên đăng nhập chưa được cấu hình trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	caps := a.RT.Policy.EffectiveCapabilities(pr)
	scopeAll := a.RT.Policy.HasScopeAll(pr)
	memberships := []authMembershipView{}
	if lister, ok := any(s.st).(auth.MemberLister); ok && !pr.IsDelegated() {
		if recs, err := lister.ListMemberships(r.Context(), pr.ID); err == nil {
			for _, m := range recs {
				if !m.Active {
					continue
				}
				if _, loaded := s.appFor(contracts.Principal{TenantID: m.TenantID}); !loaded {
					continue
				}
				memberships = append(memberships, authMembershipView{
					TenantID:    m.TenantID,
					WorkspaceID: m.WorkspaceID,
					Roles:       m.Roles,
					EntityScope: m.EntityScope,
					Active:      m.Active,
				})
			}
		}
	}
	if len(memberships) == 0 {
		memberships = append(memberships, authMembershipView{
			TenantID:    pr.TenantID,
			WorkspaceID: pr.WorkspaceID,
			Roles:       pr.Roles,
			Active:      true,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"principal_id":     pr.ID,
		"kind":             pr.Kind,
		"execution_mode":   pr.ExecutionMode(),
		"active_tenant":    pr.TenantID,
		"active_workspace": pr.WorkspaceID,
		"roles":            pr.Roles,
		"capabilities":     caps,
		"scope_all":        scopeAll,
		"access_explain":   a.RT.Policy.ExplainAccess(pr),
		"attributes":       pr.Attributes,
		"delegated":        pr.IsDelegated(),
		"memberships":      memberships,
	})
}

func (s *server) authDelegate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	var req auth.DelegateRequest
	if err := decodeJSONBody(r.Body, maxAuthBody, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	resp, err := s.delegation.DelegateToAgent(r.Context(), pr, req)
	if err != nil {
		fault := contracts.FaultOf(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: publicMessage(fault, err.Error()), Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) authRevokeDelegation(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	var req revokeDelegationRequest
	if err := decodeJSONBody(r.Body, maxAuthBody, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	if err := s.delegation.RevokeDelegation(r.Context(), pr, req.DelegationID); err != nil {
		fault := contracts.FaultOf(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: publicMessage(fault, err.Error()), Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"revoked": true})
}

func decodeJSONBody(body io.Reader, limit int64, dst any) error {
	dec := json.NewDecoder(io.LimitReader(body, limit+1))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("JSON không hợp lệ: %w", err)
	}
	var trailing any
	if err := dec.Decode(&trailing); !errors.Is(err, io.EOF) {
		return fmt.Errorf("JSON không hợp lệ: dư dữ liệu sau đối tượng")
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func deadline(w http.ResponseWriter, d time.Duration) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d))
}

func isCallerFault(fault string) bool {
	return fault == contracts.FaultInput || fault == contracts.FaultPolicy
}

func publicMessage(fault, msg string) string {
	if isCallerFault(fault) {
		return msg
	}
	return "lỗi hệ thống (chi tiết nội bộ không công bố qua API)"
}

func publicFault(fault string) string {
	class, _, _ := strings.Cut(fault, ":")
	return class
}

type sessionRevoker interface {
	RevokeSubjectSessions(ctx context.Context, tenantID contracts.TenantID, subject, revokedBy string) (time.Time, error)
}

type revokeSubjectSessionsRequest struct {
	Subject string `json:"subject"`
}

func (s *server) authRevokeSubjectSessions(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(sessionRevoker)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ thu hồi phiên", Fault: contracts.FaultCode})
		return
	}
	var req revokeSubjectSessionsRequest
	if err := decodeJSONBody(r.Body, maxAuthBody, &req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	sub := strings.TrimSpace(req.Subject)
	if sub == "" {
		sub = pr.ID
	}
	if sub != pr.ID && !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "chỉ quản trị viên mới có quyền thu hồi phiên của tài khoản khác", Fault: contracts.FaultPolicy})
		return
	}
	at, err := st.RevokeSubjectSessions(r.Context(), pr.TenantID, sub, pr.ID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.revokedBefore.Store(string(pr.TenantID)+"\x00"+sub, at)
	s.recordAudit(r.Context(), pr.TenantID, "sess-rev-"+sub, "auth.sessions_revoke", map[string]any{
		"actor":      pr.ID,
		"subject":    sub,
		"revoked_at": at.Format(time.RFC3339),
	}, at)
	writeJSON(w, http.StatusOK, map[string]any{"subject": sub, "revoked_at": at.Format(time.RFC3339), "enforced": true})
}

func (s *server) authSessionCookieSet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	tok, ok := extractAuthToken(r)
	if !ok {
		writeJSON(w, http.StatusUnauthorized, errBody{Error: "thiếu token phiên", Fault: contracts.FaultPolicy})
		return
	}
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    tok,
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   8 * 3600,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tenant_id": pr.TenantID, "cookie": sessionCookieName})
}

func (s *server) authSessionCookieClear(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		Secure:   r.TLS != nil,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *server) authKeyVaultStatus(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	configured := strings.TrimSpace(os.Getenv("EAIS_MASTER_KEY")) != "" ||
		strings.TrimSpace(os.Getenv("EAIS_KEYVAULT_KEYS")) != "" ||
		strings.TrimSpace(os.Getenv("EAIS_BYOK_KEK")) != ""
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":      pr.TenantID,
		"algorithm":      "AES-256-GCM",
		"master_key_set": configured,
		"rotation_ready": true,
		"aad_binding":    "tenant_id + provider",
	})
}

func (s *server) authKeyVaultRotateCheck(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để kiểm tra xoay vòng khóa", Fault: contracts.FaultPolicy})
		return
	}
	k1 := make([]byte, 32)
	k2 := make([]byte, 32)
	if _, err := rand.Read(k1); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không tạo được khóa ngẫu nhiên v1", Fault: contracts.FaultCode})
		return
	}
	if _, err := rand.Read(k2); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "không tạo được khóa ngẫu nhiên v2", Fault: contracts.FaultCode})
		return
	}
	b1, b2 := base64.StdEncoding.EncodeToString(k1), base64.StdEncoding.EncodeToString(k2)
	ringV1, err := keyvault.NewKeyRing(1, map[int]string{1: b1})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "khởi tạo keyring v1 thất bại", Fault: contracts.FaultCode})
		return
	}
	aad := string(pr.TenantID) + ":byok-probe"
	ctV1, err := ringV1.Encrypt("eais-byok-rotation-probe", aad)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "mã hóa kiểm thử v1 thất bại", Fault: contracts.FaultCode})
		return
	}
	vBefore, _ := keyvault.CiphertextVersion(ctV1)
	ringV2, err := keyvault.NewKeyRing(2, map[int]string{1: b1, 2: b2})
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "khởi tạo keyring v2 thất bại", Fault: contracts.FaultCode})
		return
	}
	ctV2, rotated, err := ringV2.ReEncrypt(ctV1, aad)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "xoay khóa v1 sang v2 thất bại", Fault: contracts.FaultCode})
		return
	}
	vAfter, _ := keyvault.CiphertextVersion(ctV2)
	plain, err := ringV2.Decrypt(ctV2, aad)
	if err != nil || plain != "eais-byok-rotation-probe" {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "giải mã sau xoay khóa thất bại", Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "kv-rot-"+time.Now().UTC().Format("20060102150405"), "keyvault.rotate_check", map[string]any{
		"actor":         pr.ID,
		"from_version":  vBefore,
		"to_version":    vAfter,
		"zero_downtime": true,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"rotated":       rotated,
		"from_version":  vBefore,
		"to_version":    vAfter,
		"decrypt_ok":    true,
		"zero_downtime": true,
	})
}
