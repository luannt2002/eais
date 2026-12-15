package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func askBodyWithPayload(size int) string {
	return `{"text":"doc anh","attachments":[{"kind":"image","mime_type":"image/png","data_uri":"data:image/png;base64,` +
		strings.Repeat("A", size) + `"}]}`
}

func TestDecodeAskAcceptsImageBeyondPlainBodyCap(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/ask", strings.NewReader(askBodyWithPayload(200<<10)))
	r.Header.Set("Content-Type", "application/json")
	if _, status, err := decodeAsk(httptest.NewRecorder(), r); err != nil || status != 0 {
		t.Fatalf("media ask must decode, got status=%d err=%v", status, err)
	}
}

func TestDecodeAskRejectsBodyBeyondMediaCap(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/v1/ask", strings.NewReader(askBodyWithPayload(int(maxAskMediaBody)+1)))
	r.Header.Set("Content-Type", "application/json")
	if _, status, _ := decodeAsk(httptest.NewRecorder(), r); status != http.StatusRequestEntityTooLarge {
		t.Fatalf("oversized body must be 413, got %d", status)
	}
}
