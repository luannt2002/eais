package httpapi

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/httpsec"
	"github.com/luannt2002/eais/platform/safenet"
)

type statusWriter struct {
	http.ResponseWriter
	status int
}

func (w *statusWriter) WriteHeader(code int) {
	if w.status == 0 {
		w.status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *statusWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

func (s *server) recoverPanic(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil {
				s.log.Error("panic trong HTTP handler", "path", r.URL.Path, "panic", p)
				writeJSON(w, http.StatusInternalServerError, errBody{Error: "lỗi hệ thống nội bộ", Fault: contracts.FaultCode})
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *server) logged(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		if s.flowLog != nil && s.flowLog.Enabled() {
			r = r.WithContext(traces.WithFlowLogger(r.Context(), s.flowLog))
		}
		sw := &statusWriter{ResponseWriter: w}
		next.ServeHTTP(sw, r)
		if (r.URL.Path == "/healthz" || r.URL.Path == "/livez" || r.URL.Path == "/readyz") && sw.status == http.StatusOK {
			return
		}
		s.log.Info("yêu cầu", "method", r.Method, "path", r.URL.Path, "status", sw.status, "ms", time.Since(start).Milliseconds(), "trace_id", w.Header().Get("X-Trace-Id"))
	})
}

func (s *server) guardHost(next http.Handler) http.Handler {
	if !s.hostGuard {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !loopbackHost(r.Host) {
			s.cnt.HostRejected.Add(1)
			s.log.Warn("từ chối Host không phải loopback (chế độ dev)", "host", traces.Sanitize(r.Host), "remote", r.RemoteAddr)
			writeJSON(w, http.StatusForbidden, errBody{Error: "Host không phải loopback (chế độ dev)", Fault: contracts.FaultPolicy})
			return
		}
		next.ServeHTTP(w, r)
	})
}

const sessionCookieName = "eais_session"

func extractAuthToken(r *http.Request) (string, bool) {
	if tok, ok := auth.BearerToken(r.Header.Get("Authorization")); ok {
		return tok, true
	}
	if c, err := r.Cookie(sessionCookieName); err == nil {
		if tok := strings.TrimSpace(c.Value); tok != "" {
			return tok, true
		}
	}
	return "", false
}

func (s *server) authed(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		reason := "thiếu hoặc sai dạng tiêu đề Authorization"
		if tok, ok := extractAuthToken(r); ok {
			if s.authenticator != nil {
				authCtx := auth.WithTenantHint(r.Context(), contracts.TenantID(r.Header.Get("X-Tenant-Hint")))
				if pr, err := s.authenticator.Authenticate(authCtx, tok); err == nil {
					if s.isTokenRevoked(r.Context(), pr, tok) {
						reason = "phiên đăng nhập đã bị thu hồi"
					} else {
						if err := s.applyWorkspaceHint(r.Context(), r.Header.Get("X-Workspace-Hint"), &pr); err != nil {
							writeJSON(w, http.StatusForbidden, errBody{Error: err.Error(), Fault: contracts.FaultPolicy})
							return
						}
						if fl := traces.FlowLoggerFrom(r.Context()); fl.Enabled() {
							fl.Decision(traces.TraceIDFrom(r.Context()), "AUTH", "allow", "authenticated", map[string]any{
								"principal_id": pr.ID,
								"tenant":       pr.TenantID,
								"workspace":    pr.WorkspaceID,
								"roles":        pr.Roles,
							})
						}
						h(w, r, pr.Clone())
						return
					}
				} else {
					reason = err.Error()
				}
			}
		}
		if fl := traces.FlowLoggerFrom(r.Context()); fl.Enabled() {
			fl.Decision(traces.TraceIDFrom(r.Context()), "AUTH", "deny", reason, map[string]any{"path": r.URL.Path})
		}
		s.cnt.Unauthenticated.Add(1)
		s.log.Warn("chưa xác thực", "lý do", reason, "method", r.Method, "path", r.URL.Path, "remote", r.RemoteAddr)
		w.Header().Set("WWW-Authenticate", `Bearer realm="eais"`)
		writeJSON(w, http.StatusUnauthorized, errBody{Error: "chưa xác thực: cần tiêu đề Authorization: Bearer <token>", Fault: contracts.FaultPolicy})
	}
}

func (s *server) adminOnly(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
	return s.authed(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		if !s.fullAccess(pr) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để thực hiện thao tác này", Fault: contracts.FaultPolicy})
			return
		}
		h(w, r, pr)
	})
}

func (s *server) humanAdminOnly(h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
	return s.adminOnly(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		if pr.IsDelegated() {
			writeJSON(w, http.StatusForbidden, errBody{Error: "token ủy quyền AI Agent không được phép thực hiện thao tác quản trị khóa", Fault: contracts.FaultPolicy})
			return
		}
		h(w, r, pr)
	})
}

func (s *server) requireCap(capability string, h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
	return s.authed(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		a, ok := s.appFor(pr)
		if !ok {
			writeJSON(w, http.StatusForbidden, errBody{Error: "tenant của phiên đăng nhập chưa được cấu hình trên máy chủ", Fault: contracts.FaultPolicy})
			return
		}
		dec := a.RT.Policy.CheckCapability(pr, capability)
		if !dec.Allowed {
			writeJSON(w, http.StatusForbidden, errBody{Error: "thiếu quyền chức năng bắt buộc: " + capability, Fault: contracts.FaultPolicy})
			return
		}
		h(w, r, pr)
	})
}

func (s *server) requireHumanCap(capability string, h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
	return s.requireCap(capability, func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		if pr.IsDelegated() {
			writeJSON(w, http.StatusForbidden, errBody{Error: "token ủy quyền AI Agent không được phép thực hiện thao tác này", Fault: contracts.FaultPolicy})
			return
		}
		h(w, r, pr)
	})
}

func (s *server) requireLevel(minLevel int, h func(http.ResponseWriter, *http.Request, contracts.Principal)) http.HandlerFunc {
	return s.authed(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		a, ok := s.appFor(pr)
		if !ok {
			writeJSON(w, http.StatusForbidden, errBody{Error: "tenant của phiên đăng nhập chưa được cấu hình trên máy chủ", Fault: contracts.FaultPolicy})
			return
		}
		if !a.RT.Policy.MeetsRoleLevel(pr, minLevel) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "cấp độ vai trò không đủ để thực hiện thao tác này", Fault: contracts.FaultPolicy})
			return
		}
		h(w, r, pr)
	})
}

type workspaceAccessChecker interface {
	LookupMemberOrgPath(ctx context.Context, tenantID contracts.TenantID, subject string) (string, error)
	CanAccessWorkspace(ctx context.Context, tenantID contracts.TenantID, workspaceID, subject string, actorRoleLevel int, actorOrgPath string, fullScope bool) (bool, error)
}

func (s *server) applyWorkspaceHint(ctx context.Context, rawHint string, pr *contracts.Principal) error {
	wsHint := strings.ToLower(strings.TrimSpace(rawHint))
	if wsHint == "" {
		return nil
	}
	if scopedWS := strings.ToLower(strings.TrimSpace(pr.Attributes["scoped_workspace_id"])); scopedWS != "" && wsHint != scopedWS {
		return contracts.Errorf(contracts.FaultPolicy, "API key bị khóa trong workspace "+scopedWS+", không được chuyển sang "+wsHint)
	}
	checker, ok := any(s.st).(workspaceAccessChecker)
	if !ok {
		if s.fullAccess(*pr) {
			pr.WorkspaceID = contracts.WorkspaceID(wsHint)
			return nil
		}
		return contracts.Errorf(contracts.FaultPolicy, "không có quyền truy cập workspace: "+wsHint)
	}
	actorLevel := 0
	if a, found := s.appFor(*pr); found {
		actorLevel = a.RT.Policy.RoleLevel(*pr)
	}
	actorOrgPath, _ := checker.LookupMemberOrgPath(ctx, pr.TenantID, pr.ID)
	allowed, err := checker.CanAccessWorkspace(ctx, pr.TenantID, wsHint, pr.ID, actorLevel, actorOrgPath, s.fullAccess(*pr))
	if err != nil || !allowed {
		return contracts.Errorf(contracts.FaultPolicy, "không có quyền truy cập workspace: "+wsHint)
	}
	pr.WorkspaceID = contracts.WorkspaceID(wsHint)
	return nil
}

type subjectRevocationReader interface {
	SubjectRevokedBefore(ctx context.Context, tenantID contracts.TenantID, subject string) (time.Time, bool, error)
}

type revocationCacheEntry struct {
	at        time.Time
	expiresAt time.Time
}

const revocationCacheTTL = 5 * time.Second

func (s *server) isTokenRevoked(ctx context.Context, pr contracts.Principal, rawToken string) bool {
	if strings.HasPrefix(rawToken, "eais_ak_") {
		return false
	}
	key := string(pr.TenantID) + "\x00" + pr.ID
	now := time.Now()
	var revAt time.Time
	cachedValid := false
	if val, ok := s.revokedBefore.Load(key); ok {
		switch v := val.(type) {
		case revocationCacheEntry:
			if now.Before(v.expiresAt) {
				revAt = v.at
				cachedValid = true
			}
		case time.Time:
			revAt = v
			cachedValid = true
		}
	}
	if !cachedValid {
		if rdr, ok := any(s.st).(subjectRevocationReader); ok && pr.TenantID != "" && pr.ID != "" {
			at, found, err := rdr.SubjectRevokedBefore(ctx, pr.TenantID, pr.ID)
			if err != nil {
				return true
			}
			if found {
				revAt = at
			}
			s.revokedBefore.Store(key, revocationCacheEntry{at: revAt, expiresAt: now.Add(revocationCacheTTL)})
		}
	}
	if revAt.IsZero() {
		return false
	}
	iat, hasIAT := jwtIssuedAt(rawToken)
	if !hasIAT {
		return true
	}
	return iat.Before(revAt)
}

func jwtIssuedAt(raw string) (time.Time, bool) {
	parts := strings.Split(raw, ".")
	if len(parts) != 3 {
		return time.Time{}, false
	}
	payload, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}, false
	}
	var claims struct {
		IAT int64 `json:"iat"`
	}
	if err := json.Unmarshal(payload, &claims); err != nil || claims.IAT <= 0 {
		return time.Time{}, false
	}
	return time.Unix(claims.IAT, 0).UTC(), true
}

func (s *server) limitIP(lim *httpsec.SlidingRateLimiter, next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if ok, wait := lim.Allow(httpsec.ClientIPKey(r, s.trustedProxies)); !ok {
			w.Header().Set("Retry-After", httpsec.RetryAfterSeconds(wait))
			writeJSON(w, http.StatusTooManyRequests, errBody{Error: "vượt quá giới hạn tần suất yêu cầu, vui lòng thử lại sau", Fault: contracts.FaultPolicy})
			return
		}
		next(w, r)
	}
}

func (s *server) limitPrincipal(lim *httpsec.SlidingRateLimiter, next func(http.ResponseWriter, *http.Request, contracts.Principal)) func(http.ResponseWriter, *http.Request, contracts.Principal) {
	return func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		key := string(pr.TenantID) + "|" + pr.ID
		if ok, wait := lim.Allow(key); !ok {
			w.Header().Set("Retry-After", httpsec.RetryAfterSeconds(wait))
			writeJSON(w, http.StatusTooManyRequests, errBody{Error: "vượt quá giới hạn tần suất yêu cầu, vui lòng thử lại sau", Fault: contracts.FaultPolicy})
			return
		}
		if s.distributedRateLimit || strings.EqualFold(strings.TrimSpace(os.Getenv("EAIS_DISTRIBUTED_RATELIMIT")), "true") {
			if ws, ok := any(s.st).(safenet.WindowCounterStore); ok && ws != nil {
				rpm := s.askRPM
				if rpm <= 0 {
					rpm = 120
				}
				allowed, wait, err := ws.IncrementWindow(r.Context(), "ask|"+key, time.Minute, rpm)
				if err != nil {
					if s.log != nil {
						s.log.Error("distributed rate limit counter failed", "key", key, "err", traces.Sanitize(err.Error()))
					}
					writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "bộ đếm giới hạn tần suất tạm thời không khả dụng", Fault: contracts.Infra("ratelimit")})
					return
				}
				if !allowed {
					w.Header().Set("Retry-After", httpsec.RetryAfterSeconds(wait))
					writeJSON(w, http.StatusTooManyRequests, errBody{Error: "vượt quá giới hạn tần suất toàn cụm, vui lòng thử lại sau", Fault: contracts.FaultPolicy})
					return
				}
			}
		}
		next(w, r, pr)
	}
}
