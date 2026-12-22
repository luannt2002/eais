package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

type portalServer struct {
	cfg   portalConfig
	codes *codeStore
	now   func() time.Time
}

func newPortalServer(cfg portalConfig, now func() time.Time) *portalServer {
	if now == nil {
		now = time.Now
	}
	return &portalServer{cfg: cfg, codes: newCodeStore(now), now: now}
}

func (p *portalServer) handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, _ *http.Request) {
		writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
	})
	mux.HandleFunc("GET /.well-known/openid-configuration", p.handleOIDCDiscovery)
	mux.HandleFunc("GET /authorize", p.handleAuthorize)
	mux.HandleFunc("POST /authorize", p.handleAuthorize)
	mux.HandleFunc("POST /token", p.handleToken)
	mux.HandleFunc("OPTIONS /token", p.handleToken)
	return withSecurityHeaders(p.cfg.AllowedOrigins, mux)
}

func buildFormActionCSP(allowedOrigins map[string]bool) string {
	origins := make([]string, 0, len(allowedOrigins))
	for orig, ok := range allowedOrigins {
		if ok && strings.TrimSpace(orig) != "" {
			origins = append(origins, strings.TrimSpace(orig))
		}
	}
	sort.Strings(origins)
	formAction := "'self'"
	if len(origins) > 0 {
		formAction += " " + strings.Join(origins, " ")
	}
	return "default-src 'self'; style-src 'self' 'unsafe-inline'; base-uri 'self'; form-action " + formAction + "; frame-ancestors 'none'"
}

func withSecurityHeaders(allowedOrigins map[string]bool, next http.Handler) http.Handler {
	csp := buildFormActionCSP(allowedOrigins)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Content-Security-Policy", csp)
		w.Header().Set("Referrer-Policy", "no-referrer")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		next.ServeHTTP(w, r)
	})
}

func (p *portalServer) handleOIDCDiscovery(w http.ResponseWriter, _ *http.Request) {
	base := strings.TrimRight(p.cfg.Issuer, "/")
	writeJSON(w, http.StatusOK, map[string]any{
		"issuer":                                base,
		"authorization_endpoint":                base + "/authorize",
		"token_endpoint":                        base + "/token",
		"response_types_supported":              []string{"code"},
		"grant_types_supported":                 []string{"authorization_code"},
		"code_challenge_methods_supported":      []string{"S256"},
		"token_endpoint_auth_methods_supported": []string{"none"},
	})
}

func (p *portalServer) validateAuthorizeParams(redirectURI, state, challenge, method string) error {
	if redirectURI == "" || state == "" || challenge == "" {
		return errors.New("redirect_uri, state, and code_challenge are required")
	}
	if method != "S256" {
		return errors.New("only code_challenge_method=S256 is supported")
	}
	u, err := url.Parse(redirectURI)
	if err != nil || u.User != nil || u.Fragment != "" {
		return errors.New("redirect_uri must not contain userinfo or fragment")
	}
	orig, err := originOf(redirectURI)
	if err != nil || !p.cfg.AllowedOrigins[orig] {
		return errors.New("redirect_uri origin is not allowed")
	}
	return nil
}

func (p *portalServer) handleAuthorize(w http.ResponseWriter, r *http.Request) {
	switch r.Method {
	case http.MethodGet:
		q := r.URL.Query()
		if q.Get("response_type") != "code" {
			http.Error(w, "response_type=code is required", http.StatusBadRequest)
			return
		}
		ql := p.quickLoginEnabled()
		var accounts []loginAccountView
		if ql {
			accounts = p.accountViews()
		}
		v := loginView{
			RedirectURI:         q.Get("redirect_uri"),
			State:               q.Get("state"),
			CodeChallenge:       q.Get("code_challenge"),
			CodeChallengeMethod: q.Get("code_challenge_method"),
			QuickLogin:          ql,
			Accounts:            accounts,
		}
		if err := p.validateAuthorizeParams(v.RedirectURI, v.State, v.CodeChallenge, v.CodeChallengeMethod); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		_ = loginTmpl.Execute(w, v)
	case http.MethodPost:
		if err := r.ParseForm(); err != nil {
			http.Error(w, "invalid form body", http.StatusBadRequest)
			return
		}
		ql := p.quickLoginEnabled()
		var accounts []loginAccountView
		if ql {
			accounts = p.accountViews()
		}
		v := loginView{
			RedirectURI:         r.FormValue("redirect_uri"),
			State:               r.FormValue("state"),
			CodeChallenge:       r.FormValue("code_challenge"),
			CodeChallengeMethod: r.FormValue("code_challenge_method"),
			Username:            strings.TrimSpace(r.FormValue("username")),
			QuickLogin:          ql,
			Accounts:            accounts,
		}
		if err := p.validateAuthorizeParams(v.RedirectURI, v.State, v.CodeChallenge, v.CodeChallengeMethod); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		var acct UserAccount
		var ok bool
		if quick := strings.ToLower(strings.TrimSpace(r.FormValue("quick_user"))); quick != "" && p.quickLoginEnabled() {
			acct, ok = p.cfg.Users[quick]
		} else {
			uname := strings.ToLower(strings.TrimSpace(r.FormValue("username")))
			acct, ok = p.cfg.Users[uname]
			ok = ok && verifyPassword(acct.Password, r.FormValue("password"))
		}
		if !ok {
			v.Error = "Tên đăng nhập hoặc mật khẩu không đúng."
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.WriteHeader(http.StatusUnauthorized)
			_ = loginTmpl.Execute(w, v)
			return
		}
		code, err := p.codes.issue(authCodeRecord{
			Subject:       acct.Subject,
			TenantID:      acct.TenantID,
			RedirectURI:   v.RedirectURI,
			CodeChallenge: v.CodeChallenge,
			RememberMe:    r.FormValue("remember_me") == "1",
		})
		if err != nil {
			http.Error(w, "failed to issue authorization code", http.StatusInternalServerError)
			return
		}
		target, _ := url.Parse(v.RedirectURI)
		tq := target.Query()
		tq.Set("code", code)
		tq.Set("state", v.State)
		target.RawQuery = tq.Encode()
		http.Redirect(w, r, target.String(), http.StatusFound)
	default:
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
	}
}

func (p *portalServer) handleToken(w http.ResponseWriter, r *http.Request) {
	if origin := r.Header.Get("Origin"); origin != "" && p.cfg.AllowedOrigins[origin] {
		w.Header().Set("Access-Control-Allow-Origin", origin)
		w.Header().Set("Vary", "Origin")
		w.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
	}
	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if r.Method != http.MethodPost {
		writeJSON(w, http.StatusMethodNotAllowed, map[string]string{"error": "invalid_request"})
		return
	}
	if err := r.ParseForm(); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_request"})
		return
	}
	if r.FormValue("grant_type") != "authorization_code" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "unsupported_grant_type"})
		return
	}
	rec, err := p.codes.consume(
		strings.TrimSpace(r.FormValue("code")),
		strings.TrimSpace(r.FormValue("redirect_uri")),
		strings.TrimSpace(r.FormValue("code_verifier")),
	)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "invalid_grant", "error_description": err.Error()})
		return
	}
	now := p.now()
	claims := map[string]any{
		"sub": rec.Subject,
		"iss": p.cfg.Issuer,
		"iat": now.Unix(),
		"exp": now.Add(p.cfg.TokenTTL).Unix(),
	}
	if p.cfg.Audience != "" {
		claims["aud"] = p.cfg.Audience
	}
	if rec.TenantID != "" {
		claims["tenant_id"] = rec.TenantID
	}
	tok, err := signHS256JWT(p.cfg.SigningKey, claims)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]string{"error": "server_error"})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"access_token": tok,
		"token_type":   "Bearer",
		"expires_in":   int(p.cfg.TokenTTL.Seconds()),
		"remember_me":  rec.RememberMe,
	})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

func loadConfigFromEnv(getenv func(string) string) (portalConfig, error) {
	key := getenv("SSO_SIGNING_KEY")
	if len(key) < 32 {
		return portalConfig{}, errors.New("SSO_SIGNING_KEY must be at least 32 bytes")
	}
	issuer := strings.TrimSpace(getenv("SSO_ISSUER"))
	if issuer == "" {
		return portalConfig{}, errors.New("SSO_ISSUER is required")
	}
	users, err := loadUsersFromEnv(getenv)
	if err != nil {
		return portalConfig{}, err
	}
	allowedRaw := strings.TrimSpace(getenv("SSO_ALLOWED_ORIGINS"))
	if allowedRaw == "" {
		return portalConfig{}, errors.New("SSO_ALLOWED_ORIGINS is required")
	}
	allowed := map[string]bool{}
	for _, part := range strings.Split(allowedRaw, ",") {
		orig, err := originOf(part)
		if err != nil {
			return portalConfig{}, fmt.Errorf("invalid origin in SSO_ALLOWED_ORIGINS: %q", part)
		}
		allowed[orig] = true
	}
	ttl := 8 * time.Hour
	if rawTTL := strings.TrimSpace(getenv("SSO_TOKEN_TTL_SECONDS")); rawTTL != "" {
		sec, err := strconv.Atoi(rawTTL)
		if err != nil || sec < 60 {
			return portalConfig{}, errors.New("SSO_TOKEN_TTL_SECONDS must be >= 60")
		}
		ttl = time.Duration(sec) * time.Second
	}
	addr := strings.TrimSpace(getenv("SSO_LISTEN"))
	if addr == "" {
		addr = "127.0.0.1:4174"
	}
	return portalConfig{
		ListenAddr:     addr,
		SigningKey:     []byte(key),
		Issuer:         issuer,
		Audience:       strings.TrimSpace(getenv("SSO_AUDIENCE")),
		TokenTTL:       ttl,
		AllowedOrigins: allowed,
		Users:          users,
	}, nil
}

func main() {
	cfg, err := loadConfigFromEnv(os.Getenv)
	if err != nil {
		log.Fatalf("sso-portal config: %v", err)
	}
	srv := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           newPortalServer(cfg, nil).handler(),
		ReadHeaderTimeout: 5 * time.Second,
	}
	log.Printf("sso-portal listening on http://%s (issuer=%s, users=%d)", cfg.ListenAddr, cfg.Issuer, len(cfg.Users))
	if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
		log.Fatalf("sso-portal serve: %v", err)
	}
}
