package traces

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

const defaultWireTapMaxBody = 64 << 10

type WireTapConfig struct {
	Dir          string
	MaxBodyBytes int64
}

type WireTapRecord struct {
	Timestamp  string            `json:"ts"`
	TraceID    string            `json:"trace_id"`
	Method     string            `json:"method"`
	URL        string            `json:"url"`
	Status     int               `json:"status"`
	LatencyMs  int64             `json:"latency_ms"`
	ReqHeaders map[string]string `json:"req_headers,omitempty"`
	ReqBody    string            `json:"req_body,omitempty"`
	RespBody   string            `json:"resp_body,omitempty"`
	Error      string            `json:"error,omitempty"`
}

type WireTapTransport struct {
	Base         http.RoundTripper
	Dir          string
	MaxBodyBytes int64
	mu           sync.Mutex
}

var redactedHeaders = map[string]struct{}{
	"authorization":       {},
	"x-api-key":           {},
	"api-key":             {},
	"cookie":              {},
	"set-cookie":          {},
	"proxy-authorization": {},
}

func NewWireTapTransport(base http.RoundTripper, cfg WireTapConfig) *WireTapTransport {
	if base == nil {
		base = http.DefaultTransport
	}
	dir := strings.TrimSpace(cfg.Dir)
	if dir == "" {
		dir = ".traces/dev"
	}
	maxBody := cfg.MaxBodyBytes
	if maxBody <= 0 {
		maxBody = defaultWireTapMaxBody
	}
	return &WireTapTransport{
		Base:         base,
		Dir:          dir,
		MaxBodyBytes: maxBody,
	}
}

func (t *WireTapTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	start := time.Now()
	var reqBody string
	if req.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(req.Body, t.MaxBodyBytes+1))
		if err == nil {
			if int64(len(raw)) > t.MaxBodyBytes {
				reqBody = string(raw[:t.MaxBodyBytes]) + "...[truncated]"
			} else {
				reqBody = string(raw)
			}
			req.Body = &restoredBody{Reader: io.MultiReader(bytes.NewReader(raw), req.Body), Closer: req.Body}
		}
	}

	resp, err := t.Base.RoundTrip(req)
	latencyMs := time.Since(start).Milliseconds()

	rec := WireTapRecord{
		Timestamp:  start.UTC().Format(time.RFC3339Nano),
		TraceID:    TraceIDFrom(req.Context()),
		Method:     req.Method,
		URL:        req.URL.Redacted(),
		LatencyMs:  latencyMs,
		ReqHeaders: sanitizeHeaders(req.Header),
		ReqBody:    Sanitize(reqBody),
	}
	if err != nil {
		rec.Error = Sanitize(err.Error())
		t.writeRecord(rec)
		return resp, err
	}

	rec.Status = resp.StatusCode
	if resp.Body != nil && !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		raw, rErr := io.ReadAll(io.LimitReader(resp.Body, t.MaxBodyBytes+1))
		if rErr == nil {
			if int64(len(raw)) > t.MaxBodyBytes {
				rec.RespBody = Sanitize(string(raw[:t.MaxBodyBytes]) + "...[truncated]")
			} else {
				rec.RespBody = Sanitize(string(raw))
			}
			resp.Body = &restoredBody{Reader: io.MultiReader(bytes.NewReader(raw), resp.Body), Closer: resp.Body}
		}
	}
	t.writeRecord(rec)
	return resp, nil
}

type restoredBody struct {
	io.Reader
	io.Closer
}

func sanitizeHeaders(h http.Header) map[string]string {
	if len(h) == 0 {
		return nil
	}
	out := make(map[string]string, len(h))
	for k, vals := range h {
		if _, secret := redactedHeaders[strings.ToLower(k)]; secret {
			out[k] = "[REDACTED]"
			continue
		}
		out[k] = Sanitize(strings.Join(vals, ", "))
	}
	return out
}

func safeTraceFilename(traceID string) string {
	var b strings.Builder
	for _, r := range strings.TrimSpace(traceID) {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-' || r == '_' {
			b.WriteRune(r)
		}
	}
	if b.Len() == 0 {
		return "_no_trace.jsonl"
	}
	return b.String() + ".jsonl"
}

func (t *WireTapTransport) writeRecord(rec WireTapRecord) {
	dayDir := filepath.Join(t.Dir, time.Now().UTC().Format("2006-01-02"))
	path := filepath.Join(dayDir, safeTraceFilename(rec.TraceID))
	line, err := json.Marshal(rec)
	if err != nil {
		return
	}
	line = append(line, '\n')
	t.mu.Lock()
	defer t.mu.Unlock()
	if err := os.MkdirAll(dayDir, 0o750); err != nil {
		return
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
	if err != nil {
		return
	}
	_, _ = f.Write(line)
	_ = f.Close()
}
