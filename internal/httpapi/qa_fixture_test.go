package httpapi

import (
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/pkg/guardrails/rolemask"
)

type qaFixture struct {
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

func loadQAFixture(t *testing.T) qaFixture {
	t.Helper()
	raw, err := os.ReadFile("testdata/adversarial_fixture.json")
	if err != nil {
		t.Fatal(err)
	}
	var f qaFixture
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

func qaHasID(ids []string, id string) bool {
	for _, x := range ids {
		if x == id {
			return true
		}
	}
	return false
}

func TestFixtureNoFullPhoneReachesLLMOrGuest(t *testing.T) {
	f := loadQAFixture(t)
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
	f := loadQAFixture(t)
	for _, r := range f.Records {
		res := guardrails.InspectToolOutput(r.Description, nil)
		if qaHasID(f.InjectionIDs, r.ID) && !res.Blocked {
			t.Errorf("%s: chỉ dẫn độc hại lọt qua InspectToolOutput: %q", r.ID, r.Description)
		}
		if !qaHasID(f.InjectionIDs, r.ID) && res.Blocked {
			t.Errorf("%s: bản ghi sạch bị chặn nhầm", r.ID)
		}
	}
}

func TestFixtureStaleRecordsDetectedByClock(t *testing.T) {
	f := loadQAFixture(t)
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
		if stale != qaHasID(f.StaleIDs, r.ID) {
			t.Errorf("%s: stale=%v không khớp fixture", r.ID, stale)
		}
	}
}
