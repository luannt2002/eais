package qa

import (
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/brief"
	"github.com/luannt2002/eais/core/normalizer"
	"github.com/luannt2002/eais/core/telemetry"
)

const (
	HeaderNow    = "X-EAIS-Now"
	HeaderTaskID = "X-EAIS-Task-ID"
	maxTaskIDLen = 32
)

func validTaskID(s string) bool {
	if s == "" || len(s) > maxTaskIDLen {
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

func Middleware(enabled bool, next http.Handler) http.Handler {
	if !enabled {
		return next
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if raw := r.Header.Get(HeaderNow); raw != "" {
			t, err := time.Parse(time.RFC3339, raw)
			if err != nil {
				http.Error(w, "X-EAIS-Now phải là RFC3339", http.StatusBadRequest)
				return
			}
			ctx = brief.WithClock(ctx, normalizer.FixedClock{T: t})
		}
		if id := r.Header.Get(HeaderTaskID); id != "" {
			if !validTaskID(id) {
				http.Error(w, "X-EAIS-Task-ID chỉ gồm chữ, số, '-' '_' (tối đa 32)", http.StatusBadRequest)
				return
			}
			ctx = telemetry.WithTask(ctx, id)
		}
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
