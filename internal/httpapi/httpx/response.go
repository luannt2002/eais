package httpx

import (
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

type ErrBody struct {
	Error   string `json:"error"`
	Fault   string `json:"fault,omitempty"`
	TraceID string `json:"trace_id,omitempty"`
}

type StatusWriter struct {
	http.ResponseWriter
	Status int
}

func (w *StatusWriter) WriteHeader(code int) {
	if w.Status == 0 {
		w.Status = code
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *StatusWriter) Write(b []byte) (int, error) {
	if w.Status == 0 {
		w.Status = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *StatusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

func (w *StatusWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
}

func Deadline(w http.ResponseWriter, d time.Duration) {
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(d))
}

func IsCallerFault(fault string) bool {
	return fault == contracts.FaultInput || fault == contracts.FaultPolicy
}

func PublicMessage(fault, msg string) string {
	if IsCallerFault(fault) {
		return msg
	}
	return "lỗi hệ thống (chi tiết nội bộ không công bố qua API)"
}

func PublicFault(fault string) string {
	class, _, _ := strings.Cut(fault, ":")
	return class
}
