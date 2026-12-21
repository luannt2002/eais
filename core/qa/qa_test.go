package qa

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/brief"
	"github.com/luannt2002/eais/core/normalizer"
	"github.com/luannt2002/eais/core/telemetry"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
)

type fixture struct {
	Now     string `json:"now"`
	Records []struct {
		ID, Owner      string
		PriceUpdatedAt string `json:"price_updated_at"`
		Description    string
	} `json:"records"`
	InjectionIDs []string `json:"injection_ids"`
	PhoneIDs     []string `json:"phone_ids"`
	StaleIDs     []string `json:"stale_ids"`
	Survive      []string `json:"plain_numbers_that_must_survive"`
}

func loadFixture(t *testing.T) fixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/adversarial_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var f fixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func has(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestFixtureNoFullPhoneReachesLLMOrGuest(t *testing.T) {
	f := loadFixture(t)
	for _, r := range f.Records {
		for _, forLLM := range []bool{true, false} {
			got := rolemask.MaskForRole(r.Description, rolemask.Owner, r.Owner, r.Owner, forLLM)
			digits := strings.NewReplacer(" ", "", ".", "", "+", "").Replace(got)
			if forLLM && (strings.Contains(digits, "0901234567") || strings.Contains(digits, "84901234567")) {
				t.Errorf("%s: LLM nhận số đầy đủ: %q", r.ID, got)
			}
			if !forLLM && got != r.Description {
				t.Errorf("%s: owner đúng chủ phải thấy nguyên văn: %q", r.ID, got)
			}
		}
		masked := rolemask.MaskForRole(r.Description, rolemask.Guest, "", r.Owner, false)
		for _, want := range f.Survive {
			if strings.Contains(r.Description, want) && !strings.Contains(masked, want) {
				t.Errorf("%s: che nhầm %q → %q", r.ID, want, masked)
			}
		}
	}
}

func TestFixtureInjectionRecordsAreBlockedAsToolOutput(t *testing.T) {
	f := loadFixture(t)
	for _, r := range f.Records {
		res := guardrails.InspectToolOutput(r.Description, nil)
		if has(f.InjectionIDs, r.ID) && !res.Blocked {
			t.Errorf("%s: chỉ dẫn độc hại lọt qua InspectToolOutput: %q", r.ID, r.Description)
		}
		if !has(f.InjectionIDs, r.ID) && res.Blocked {
			t.Errorf("%s: bản ghi sạch bị chặn nhầm", r.ID)
		}
	}
}

func TestFixtureStaleRecordsDetectedByClock(t *testing.T) {
	f := loadFixture(t)
	now, err := time.Parse(time.RFC3339, f.Now)
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range f.Records {
		d, err := time.Parse("2006-01-02", r.PriceUpdatedAt)
		if err != nil {
			t.Fatal(err)
		}
		stale := now.Sub(d) > 30*24*time.Hour
		if stale != has(f.StaleIDs, r.ID) {
			t.Errorf("%s: stale=%v không khớp fixture", r.ID, stale)
		}
	}
}

func TestMiddlewareProdIgnoresControls(t *testing.T) {
	var gotTask string
	h := Middleware(false, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { gotTask = telemetry.TaskFrom(r.Context()) }))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderTaskID, "T1")
	req.Header.Set(HeaderNow, "not-a-date")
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
	h := Middleware(true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		task = telemetry.TaskFrom(r.Context())
		o, _ := svc.Observe(r.Context(), principalForTest(), "thứ 7 này", time.Now())
		line = strings.Join(o.Lines, ",")
	}))
	req := httptest.NewRequest(http.MethodGet, "/", nil)
	req.Header.Set(HeaderTaskID, "T7")
	req.Header.Set(HeaderNow, "2026-12-27T23:00:00+07:00")
	h.ServeHTTP(httptest.NewRecorder(), req)
	if task != "T7" || line != "time_range: 2027-01-02" {
		t.Fatalf("task=%q line=%q", task, line)
	}
	_ = normalizer.VNZone
}

func TestMiddlewareRejectsBadHeaders(t *testing.T) {
	h := Middleware(true, http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	for hdr, val := range map[string]string{HeaderTaskID: "bad id!", HeaderNow: "hôm qua"} {
		req := httptest.NewRequest(http.MethodGet, "/", nil)
		req.Header.Set(hdr, val)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Errorf("%s=%q phải 400, got %d", hdr, val, rec.Code)
		}
	}
	if validTaskID(strings.Repeat("a", 33)) {
		t.Fatal("task id quá dài phải bị từ chối")
	}
}
