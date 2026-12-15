package httpsec

import (
	"net/http"
	"strings"
)

func ParseAllowedOrigins(raw string) map[string]bool {
	out := map[string]bool{}
	for _, part := range strings.Split(raw, ",") {
		if o := strings.TrimRight(strings.TrimSpace(part), "/"); o != "" {
			out[o] = true
		}
	}
	return out
}

func SecurityHeaders(allowedOriginsRaw string, next http.Handler) http.Handler {
	allowed := ParseAllowedOrigins(allowedOriginsRaw)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Referrer-Policy", "strict-origin-when-cross-origin")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("Cross-Origin-Opener-Policy", "same-origin")
		if strings.HasPrefix(r.URL.Path, "/debug/inspector") {
			w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; base-uri 'self'; form-action 'self'; frame-ancestors 'none'")
		} else {
			w.Header().Set("Content-Security-Policy", "default-src 'none'; base-uri 'none'; form-action 'none'; frame-ancestors 'none'")
		}

		origin := strings.TrimRight(strings.TrimSpace(r.Header.Get("Origin")), "/")
		if origin != "" {
			if allowed[origin] {
				w.Header().Set("Access-Control-Allow-Origin", origin)
				w.Header().Set("Vary", "Origin")
			} else if allowed["*"] {
				w.Header().Set("Access-Control-Allow-Origin", "*")
			}
			if w.Header().Get("Access-Control-Allow-Origin") != "" {
				w.Header().Set("Access-Control-Allow-Methods", "GET, POST, PUT, DELETE, OPTIONS")
				w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Tenant-Hint, X-Request-Id")
				w.Header().Set("Access-Control-Expose-Headers", "X-Trace-Id")
				if r.Method == http.MethodOptions {
					w.WriteHeader(http.StatusNoContent)
					return
				}
			}
		}
		next.ServeHTTP(w, r)
	})
}

func ParseStrictACL(raw string, fallbackRoles []string) []string {
	var candidates []string
	if trimmed := strings.TrimSpace(raw); trimmed != "" {
		candidates = strings.Split(trimmed, ",")
	} else {
		candidates = fallbackRoles
	}
	var out []string
	seen := map[string]bool{}
	for _, item := range candidates {
		role := strings.TrimSpace(item)
		if role == "" || role == "*" {
			if strings.TrimSpace(raw) != "" && role == "*" {
				return nil
			}
			continue
		}
		if !seen[role] {
			seen[role] = true
			out = append(out, role)
		}
	}
	return out
}
