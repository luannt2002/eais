package httpapi

import (
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
)

func TestNewRecordUUIDv7(t *testing.T) {
	id1 := newRecordUUIDv7()
	id2 := newRecordUUIDv7()
	if id1 == id2 {
		t.Fatalf("expected unique UUIDv7 values, got duplicate %q", id1)
	}
	u1, err := uuid.Parse(id1)
	if err != nil {
		t.Fatalf("parse uuid %q: %v", id1, err)
	}
	if u1.Version() != 7 {
		t.Fatalf("expected UUID version 7, got %d (%s)", u1.Version(), id1)
	}
}

func TestResolveRequestAgentID_LockedToDelegatedAgent(t *testing.T) {
	req := httptest.NewRequest("POST", "/v1/ask", nil)
	req.Header.Set("X-Agent-Hint", "01a2a105-c590-7ece-b9d0-c08cfd61feaf")
	pr := contracts.Principal{
		ID:       "u-staff",
		TenantID: "enterprise-prod",
		ActedBy:  &contracts.Actor{ID: "01a2a105-c590-73da-9bdd-cb0c47b7e069", Kind: contracts.PrincipalAgent},
	}
	if got := resolveRequestAgentID(req, pr); got != "01a2a105-c590-73da-9bdd-cb0c47b7e069" {
		t.Fatalf("delegated agent must not be overridden by X-Agent-Hint, got %q", got)
	}
}

func TestSanitizeAgentHint_RejectsInjection(t *testing.T) {
	bad := []string{"", "bot a", "bot,other", "bot\ninject", "../etc", strings.Repeat("a", 65)}
	for _, in := range bad {
		if got := sanitizeAgentHint(in); got != "" {
			t.Fatalf("expected empty for invalid agent hint %q, got %q", in, got)
		}
	}
	valid := "01a2a105-c590-73da-9bdd-cb0c47b7e069"
	if got := sanitizeAgentHint(valid); got != valid {
		t.Fatalf("expected valid UUIDv7 %q, got %q", valid, got)
	}
}

func TestUploadExtraScopes_SanitizesUnsafeMetadata(t *testing.T) {
	req := httptest.NewRequest("POST", "/v1/ingest/upload", nil)
	req.Header.Set("X-Agent-Hint", "bad\nagent")
	scopes := uploadExtraScopes(req, "", "javascript:alert(1)", "price\nlist.csv")
	for _, sc := range scopes {
		if strings.HasPrefix(sc, "bot:") || strings.HasPrefix(sc, "url:") {
			t.Fatalf("expected invalid bot/url scopes to be dropped, got %v", scopes)
		}
		if strings.ContainsAny(sc, "\r\n") {
			t.Fatalf("control character leaked into scope: %q", sc)
		}
	}
}
