package httpapi

import (
	"net/http"
	"time"

	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/brief"
	"github.com/luannt2002/eais/observability/telemetry"
)

const (
	QAHeaderNow    = "X-EAIS-Now"
	QAHeaderTaskID = "X-EAIS-Task-ID"
	maxQATaskIDLen = 32
)

func validQATaskID(s string) bool {
	if s == "" || len(s) > maxQATaskIDLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= 'a' && c <= 'z' || c >= 'A' && c <= 'Z' || c >= '0' && c <= '9' || c == '-' || c == '_') {
			return false
		}
	}
	return true
}

func qaMiddleware(enabled bool, next http.Handler) http.Handler {
	if !enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if raw := r.Header.Get(QAHeaderNow); raw != "" {
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				http.Error(w, "X-EAIS-Now phải là RFC3339", http.StatusBadRequest)
				return
			}
			ctx = brief.WithClock(ctx, normalization.FixedClock{T: t})
		}
		if id := r.Header.Get(QAHeaderTaskID); id != "" {
			if !validQATaskID(id) {
				http.Error(w, "X-EAIS-Task-ID chỉ gồm chữ, số, '-' '_' (tối đa 32)", http.StatusBadRequest)
				return
			}
			ctx = telemetry.WithTask(ctx, id)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
