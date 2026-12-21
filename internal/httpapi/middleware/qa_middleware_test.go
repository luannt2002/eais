package middleware

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/execution/brief"
	"github.com/luannt2002/eais/observability/telemetry"
)

func TestMiddlewareProdIgnoresControls(t *testing.T) {
	var gotTask string
	h := QA(false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { gotTask = telemetry.TaskFrom(r.Context()) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(QAHeaderTaskID, "T1")
	req.Header.Set(QAHeaderNow, "not-a-date")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK || gotTask != telemetry.UntaggedTask {
		t.Fatalf("prod phải bỏ qua header QA: code=%d task=%q", rec.Code, gotTask)
	}
}

func TestMiddlewareDevAppliesClockAndTask(t *testing.T) {
	var task string
	var line string
	svc := brief.NewService(brief.NewStore(), nil)
	h := QA(true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		task = telemetry.TaskFrom(r.Context())
		o, _ := svc.Observe(r.Context(), contracts.Principal{ID: "u1", TenantID: "t1"}, "thứ 7 này", time.Now())
		line = strings.Join(o.Lines, ",")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(QAHeaderTaskID, "T7")
	req.Header.Set(QAHeaderNow, "2026-12-27T23:00:00+07:00")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if task != "T7" || line != "time_range: 2027-01-02" {
		t.Fatalf("task=%q line=%q", task, line)
	}
	_ = normalization.VNZone
}

func TestMiddlewareRejectsBadHeaders(t *testing.T) {
	h := QA(true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for hdr, val := range map[string]string{QAHeaderTaskID: "bad id!", QAHeaderNow: "hôm qua"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(hdr, val)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s=%q phải 400, got %d", hdr, val, rec.Code)
		}
	}
	if ValidQATaskID(strings.Repeat("a", 33)) {
		t.Fatal("task id quá dài phải bị từ chối")
	}
}
