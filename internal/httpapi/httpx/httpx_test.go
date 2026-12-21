package httpx

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestWriteJSONAndStatusWriter(t *testing.T) {
	rec := httptest.NewRecorder()
	sw := &StatusWriter{ResponseWriter: rec}
	WriteJSON(sw, http.StatusCreated, ErrBody{Error: "bad input", Fault: contracts.FaultInput, TraceID: "tr-1"})
	if sw.Status != http.StatusCreated {
		t.Fatalf("status=%d want %d", sw.Status, http.StatusCreated)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("unexpected content-type: %q", ct)
	}
	var got ErrBody
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if got.Error != "bad input" || got.Fault != contracts.FaultInput || got.TraceID != "tr-1" {
		t.Fatalf("unexpected body: %+v", got)
	}
	sw.Flush()
	if !rec.Flushed {
		t.Fatal("Flush must propagate to underlying ResponseWriter")
	}
	if sw.Unwrap() != rec {
		t.Fatal("Unwrap must return underlying ResponseWriter")
	}
}

func TestReadStrictJSONBodyValidation(t *testing.T) {
	type payload struct {
		Text string `json:"text"`
	}

	req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"text":"ok"}`))
	req.Header.Set("Content-Type", "text/plain")
	var p payload
	_, status, err := ReadStrictJSONBody(httptest.NewRecorder(), req, &p, "text", 64)
	if status != http.StatusUnsupportedMediaType || err == nil {
		t.Fatalf("expected 415, got status=%d err=%v", status, err)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"text":"`+strings.Repeat("a", 80)+`"}`))
	req2.Header.Set("Content-Type", "application/json")
	_, status, err = ReadStrictJSONBody(httptest.NewRecorder(), req2, &p, "text", 32)
	if status != http.StatusRequestEntityTooLarge || err == nil {
		t.Fatalf("expected 413, got status=%d err=%v", status, err)
	}

	req3 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"tenant_id":"t1"}`))
	req3.Header.Set("Content-Type", "application/json")
	_, status, err = ReadStrictJSONBody(httptest.NewRecorder(), req3, &p, "text", 64)
	if status != http.StatusBadRequest || err == nil || !strings.Contains(err.Error(), "token") {
		t.Fatalf("expected 400 token error, got status=%d err=%v", status, err)
	}

	req4 := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"text":"hello"}`))
	req4.Header.Set("Content-Type", "application/json")
	raw, status, err := ReadStrictJSONBody(httptest.NewRecorder(), req4, &p, "text", 64)
	if status != 0 || err != nil || p.Text != "hello" || len(raw) == 0 {
		t.Fatalf("expected success, got status=%d err=%v p=%+v", status, err, p)
	}
}

func TestDecodeJSONBodyAndFaultHelpers(t *testing.T) {
	type sample struct {
		Name string `json:"name"`
	}
	var s sample
	if err := DecodeJSONBody(strings.NewReader(`{"name":"eais"}`), 64, &s); err != nil || s.Name != "eais" {
		t.Fatalf("unexpected decode result: err=%v s=%+v", err, s)
	}
	if err := DecodeJSONBody(strings.NewReader(`{"name":"a"}{"name":"b"}`), 64, &s); err == nil {
		t.Fatal("expected trailing JSON error")
	}
	if !IsCallerFault(contracts.FaultInput) || !IsCallerFault(contracts.FaultPolicy) || IsCallerFault(contracts.FaultCode) {
		t.Fatal("unexpected IsCallerFault behavior")
	}
	if got := PublicMessage(contracts.FaultCode, "secret db err"); strings.Contains(got, "secret") {
		t.Fatalf("internal error leaked: %q", got)
	}
	if got := PublicMessage(contracts.FaultInput, "bad param"); got != "bad param" {
		t.Fatalf("unexpected public input message: %q", got)
	}
	if got := PublicFault("infra:ratelimit"); got != "infra" {
		t.Fatalf("unexpected PublicFault: %q", got)
	}
}
