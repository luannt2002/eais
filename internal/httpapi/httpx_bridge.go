package httpapi

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/luannt2002/eais/internal/httpapi/httpx"
)

type errBody = httpx.ErrBody

type statusWriter = httpx.StatusWriter

func inputErr(msg string) error {
	return httpx.InputErr(msg)
}

func decodeJSONBody(body io.Reader, limit int64, dst any) error {
	return httpx.DecodeJSONBody(body, limit, dst)
}

func decodeStrict(w http.ResponseWriter, r *http.Request, req any, fields string) (int, error) {
	return httpx.DecodeStrict(w, r, req, fields, maxAskBody)
}

func readStrictJSONBody(w http.ResponseWriter, r *http.Request, req any, fields string, limit int64) ([]byte, int, error) {
	return httpx.ReadStrictJSONBody(w, r, req, fields, limit)
}

func decodeAsk(w http.ResponseWriter, r *http.Request) (askRequest, int, error) {
	return decodeAskWithLimit(w, r, maxAskMediaBody)
}

func decodeAskWithLimit(w http.ResponseWriter, r *http.Request, limit int64) (askRequest, int, error) {
	if limit <= 0 {
		limit = maxAskMediaBody
	}
	var req askRequest
	raw, status, err := httpx.ReadStrictJSONBody(w, r, &req, "text, conversation_id, message_id", limit)
	if err != nil {
		return askRequest{}, status, err
	}
	if len(req.Attachments) == 0 && int64(len(raw)) > maxAskBody {
		return askRequest{}, http.StatusRequestEntityTooLarge, httpx.InputErr(fmt.Sprintf("thân yêu cầu quá %d byte", maxAskBody))
	}
	return req, 0, nil
}

func (s *server) acquireMediaSlot(ctx context.Context, r *http.Request, wait time.Duration) (func(), bool) {
	if s == nil || s.mediaSem == nil {
		return func() {}, true
	}
	if r.ContentLength >= 0 && r.ContentLength <= maxAskBody {
		return func() {}, true
	}
	select {
	case s.mediaSem <- struct{}{}:
		return func() { <-s.mediaSem }, true
	default:
	}
	if wait <= 0 {
		return nil, false
	}
	timer := time.NewTimer(wait)
	defer timer.Stop()
	select {
	case s.mediaSem <- struct{}{}:
		return func() { <-s.mediaSem }, true
	case <-timer.C:
		return nil, false
	case <-ctx.Done():
		return nil, false
	}
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	httpx.WriteJSON(w, status, v)
}

func deadline(w http.ResponseWriter, d time.Duration) {
	httpx.Deadline(w, d)
}

func isCallerFault(fault string) bool {
	return httpx.IsCallerFault(fault)
}

func publicMessage(fault, msg string) string {
	return httpx.PublicMessage(fault, msg)
}

func publicFault(fault string) string {
	return httpx.PublicFault(fault)
}
