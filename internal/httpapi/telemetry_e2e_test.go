package httpapi

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"testing"

	"github.com/luannt2002/eais/observability/telemetry"
)

func TestTelemetryEndpointDisabledByDefault(t *testing.T) {
	e := newEnv(t, newMemStore())
	if r := e.req(http.MethodGet, "/v1/telemetry", tokDirector, nil); r.status != http.StatusNotFound {
		t.Fatalf("flag tắt phải 404, got %d", r.status)
	}
}

func TestTelemetryTaggedAskAndAdminOnlyExport(t *testing.T) {
	t.Setenv("EAIS_ENABLE_TELEMETRY", "true")
	t.Setenv("EAIS_ENV", "dev")
	t.Setenv("EAIS_QA_CONTROLS", "true")
	e := newEnv(t, newMemStore())
	body, _ := json.Marshal(map[string]string{"text": qRAG, "conversation_id": "c-1", "message_id": "m-1"})
	req, _ := http.NewRequest(http.MethodPost, e.ts.URL+"/v1/ask", bytes.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+tokDirector)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-EAIS-Task-ID", "T1")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	io.Copy(io.Discard, res.Body)
	res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("ask: %d", res.StatusCode)
	}
	r := e.req(http.MethodGet, "/v1/telemetry", tokDirector, nil)
	if r.status != http.StatusOK {
		t.Fatalf("export: %d %s", r.status, r.body)
	}
	var l telemetry.Log
	if err := json.Unmarshal(r.body, &l); err != nil {
		t.Fatalf("export không phải JSON hợp lệ: %v", err)
	}
	for _, tk := range l.Tasks {
		if tk.TaskID != "T1" {
			t.Fatalf("mọi call của request có header phải gắn T1, got %q", tk.TaskID)
		}
		if tk.Totals.Calls != len(tk.Calls) {
			t.Fatalf("totals phải khớp calls: %+v", tk.Totals)
		}
	}
	if r := e.req(http.MethodGet, "/v1/telemetry", tokDriver, nil); r.status == http.StatusOK {
		t.Fatalf("vai thường không được xuất telemetry, got %d", r.status)
	}
	bad, _ := http.NewRequest(http.MethodPost, e.ts.URL+"/v1/ask", bytes.NewReader(body))
	bad.Header.Set("Authorization", "Bearer "+tokDirector)
	bad.Header.Set("X-EAIS-Task-ID", "bad id!")
	if res, err := http.DefaultClient.Do(bad); err != nil || res.StatusCode != http.StatusBadRequest {
		t.Fatalf("task id sai phải 400: %v %v", err, res)
	}
}
