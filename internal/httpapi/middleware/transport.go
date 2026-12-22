package middleware

import (
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/internal/httpapi/httpx"
	"github.com/luannt2002/eais/observability/traces"
)

func RecoverPanic(log *slog.Logger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			defer func() {
				if p := recover(); p != nil {
					if log != nil {
						log.Error("panic trong HTTP handler", "path", r.URL.Path, "panic", traces.Sanitize(fmt.Sprint(p)))
					}
					httpx.WriteJSON(w, http.StatusInternalServerError, httpx.ErrBody{Error: "lỗi hệ thống nội bộ", Fault: contracts.FaultCode})
				}
			}()
			next.ServeHTTP(w, r)
		})
	}
}

func RequestLogger(log *slog.Logger, flowLog traces.FlowLogger) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			start := time.Now()
			if flowLog != nil && flowLog.Enabled() {
				r = r.WithContext(traces.WithFlowLogger(r.Context(), flowLog))
			}
			sw := &httpx.StatusWriter{ResponseWriter: w}
			next.ServeHTTP(sw, r)
			if (r.URL.Path == "/healthz" || r.URL.Path == "/livez" || r.URL.Path == "/readyz") && sw.Status == http.StatusOK {
				return
			}
			if log != nil {
				log.Info("yêu cầu", "method", r.Method, "path", r.URL.Path, "status", sw.Status, "ms", time.Since(start).Milliseconds(), "trace_id", w.Header().Get("X-Trace-Id"))
			}
		})
	}
}

func HostGuard(enabled bool, log *slog.Logger, onReject func()) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		if !enabled {
			return next
		}
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !LoopbackHost(r.Host) {
				if onReject != nil {
					onReject()
				}
				if log != nil {
					log.Warn("từ chối Host không phải loopback (chế độ dev)", "host", traces.Sanitize(r.Host), "remote", r.RemoteAddr)
				}
				httpx.WriteJSON(w, http.StatusForbidden, httpx.ErrBody{Error: "Host không phải loopback (chế độ dev)", Fault: contracts.FaultPolicy})
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func CheckListenAddr(addr string) error {
	host, _, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("địa chỉ nghe %q: %w", addr, err)
	}
	if host == "localhost" {
		return nil
	}
	if ip := net.ParseIP(host); ip != nil && ip.IsLoopback() {
		return nil
	}
	return fmt.Errorf("địa chỉ nghe %q không phải loopback: chế độ -dev chỉ được nghe 127.0.0.1 / ::1 / localhost", addr)
}

func LoopbackHost(hostHeader string) bool {
	host := hostHeader
	if h, _, err := net.SplitHostPort(hostHeader); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host == "localhost" {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
