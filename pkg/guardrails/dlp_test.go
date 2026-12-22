package guardrails

import (
	"strings"
	"testing"
)

func TestNewDLPGuardValidation(t *testing.T) {
	if _, err := NewDLPGuard("unknown_profile", nil); err == nil {
		t.Fatal("expected error for unknown profile")
	}
	if _, err := NewDLPGuard(DLPProfileNone, []DLPRule{{Name: "bad", Regex: "[unclosed"}}); err == nil {
		t.Fatal("expected error for invalid custom regex")
	}
	if _, err := NewDLPGuard(DLPProfileNone, []DLPRule{{Name: "empty", Regex: ""}}); err == nil {
		t.Fatal("expected error for empty custom regex")
	}
}

func TestDLPGuardVNStandardAndCustomRules(t *testing.T) {
	g, err := NewDLPGuard(DLPProfileVNStandard, []DLPRule{
		{Name: "contract-secret", Regex: `SEC-[0-9]{4}`, Replacement: "[SECRET]"},
	})
	if err != nil {
		t.Fatal(err)
	}
	in := "Liên hệ 0912345678, email test@example.com, CCCD: 012345678901, mã SEC-4321."
	out, changed := g.Scrub(in)
	if !changed {
		t.Fatal("expected text to be scrubbed")
	}
	for _, forbidden := range []string{"0912345678", "test@example.com", "012345678901", "SEC-4321"} {
		if strings.Contains(out, forbidden) {
			t.Errorf("PII leaked in output: %q still present in %q", forbidden, out)
		}
	}
	if !strings.Contains(out, "[SĐT ĐÃ CHE]") || !strings.Contains(out, "[EMAIL ĐÃ CHE]") || !strings.Contains(out, "[SECRET]") {
		t.Errorf("expected replacement markers, got %q", out)
	}
}

func TestDLPGuardCleanTextUnchanged(t *testing.T) {
	g, err := NewDLPGuard(DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	in := "Quy trình phê duyệt hợp đồng mất 2 ngày làm việc."
	if g.HasPII(in) {
		t.Fatal("clean text should report HasPII=false")
	}
	if !g.HasPII("Liên hệ 0912345678") {
		t.Fatal("phone number should report HasPII=true")
	}
	out, changed := g.Scrub(in)
	if changed || out != in {
		t.Fatalf("clean text should not change: changed=%v out=%q", changed, out)
	}
}

func TestDLPGuardTwoStageLuhnAndEntropy(t *testing.T) {
	g, err := NewDLPGuard(DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	nonLuhnOrderID := "Mã đơn hàng 1234567812345678 và placeholder sk-aaaaaaaaaaaaaaaaaaaaaaaa"
	if g.HasPII(nonLuhnOrderID) {
		t.Fatalf("expected non-Luhn 16-digit ID and low-entropy placeholder to NOT trigger PII")
	}
	validCard := "Thẻ test 4111-1111-1111-1111 và key sk-or-v1-a9f8c7b6e5d41234567890abcdef"
	if !g.HasPII(validCard) {
		t.Fatal("expected valid Luhn card and secret to report HasPII=true")
	}
	if !g.HasPII("Thẻ test 4532 0151 1283 0366") {
		t.Fatal("expected space-separated valid Luhn card to report HasPII=true")
	}
	if !g.HasPII("key sk-or-v1-a9f8c7b6e5d41234567890abcdef") {
		t.Fatal("expected high-entropy secret to report HasPII=true")
	}
	out, changed := g.Scrub(validCard)
	if !changed || !strings.Contains(out, "[THẺ ĐÃ CHE]") || !strings.Contains(out, "[SECRET ĐÃ CHE]") {
		t.Fatalf("expected valid Luhn card and high-entropy secret to be scrubbed, got %q", out)
	}
}

func TestDLPGuardBoundaryInputs(t *testing.T) {
	var nilGuard *DLPGuard
	if nilGuard.HasPII("0912345678") {
		t.Fatal("nil guard must report HasPII=false")
	}
	if out, changed := nilGuard.Scrub("0912345678"); changed || out != "0912345678" {
		t.Fatalf("nil guard must not modify text: changed=%v out=%q", changed, out)
	}

	noneGuard, err := NewDLPGuard(DLPProfileNone, nil)
	if err != nil {
		t.Fatal(err)
	}
	if noneGuard.HasPII("0912345678") {
		t.Fatal("empty-rule guard must report HasPII=false")
	}

	stdGuard, err := NewDLPGuard(DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	if stdGuard.HasPII("") {
		t.Fatal("empty text must report HasPII=false")
	}

	if hasSecretEntropy("aB3dE6gH9jK2mN5") {
		t.Fatal("strings shorter than 16 bytes must fail hasSecretEntropy")
	}
	if !isValidLuhn("4532 0151 1283 0366") {
		t.Fatal("valid Luhn card with spaces must pass isValidLuhn")
	}
	if isValidLuhn("4532 0151 1283 0367") {
		t.Fatal("invalid Luhn card with spaces must fail isValidLuhn")
	}
}
