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
	for _, valid := range []string{"", DLPProfileNone, DLPProfileOff, DLPProfileVNStandard, DLPProfileStrict} {
		if _, err := NewDLPGuard(valid, nil); err != nil {
			t.Fatalf("expected profile %q to succeed, got %v", valid, err)
		}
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

func TestDLPGuardVNRealWorldPIIFormats(t *testing.T) {
	g, err := NewDLPGuard(DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		name      string
		input     string
		forbidden string
		wantMark  string
	}{
		{"phone_dots", "Gọi số 0912.345.678 nhé", "0912.345.678", "[SĐT ĐÃ CHE]"},
		{"phone_spaces", "SĐT 0912 345 678 gặp anh Nam", "0912 345 678", "[SĐT ĐÃ CHE]"},
		{"phone_dashes", "Hotline 0987-654-321", "0987-654-321", "[SĐT ĐÃ CHE]"},
		{"phone_plus84_space", "Zalo +84 912 345 678", "+84 912 345 678", "[SĐT ĐÃ CHE]"},
		{"phone_plus84_dot", "Liên hệ +84.909.111.222", "+84.909.111.222", "[SĐT ĐÃ CHE]"},
		{"cccd_bare_hcm", "Số định danh 079092001234 đã xác thực", "079092001234", "[CCCD/ID ĐÃ CHE]"},
		{"cccd_bare_hn", "Hồ sơ 001203012345 mới nộp", "001203012345", "[CCCD/ID ĐÃ CHE]"},
		{"stk_vietcombank", "Chuyển khoản Vietcombank 0071001234567", "0071001234567", "[SỐ TK ĐÃ BẢO VỆ]"},
		{"stk_techcombank_spaced", "Techcombank 1903 4567 8901 23", "1903 4567 8901 23", "[SỐ TK ĐÃ BẢO VỆ]"},
		{"stk_bidv", "BIDV: 21510001234567", "21510001234567", "[SỐ TK ĐÃ BẢO VỆ]"},
	}
	for _, tc := range cases {
		if !g.HasPII(tc.input) {
			t.Errorf("%s: HasPII(%q) = false, want true", tc.name, tc.input)
		}
		out, changed := g.Scrub(tc.input)
		if !changed || strings.Contains(out, tc.forbidden) || !strings.Contains(out, tc.wantMark) {
			t.Errorf("%s: Scrub(%q) = (%q, %v), want scrubbed without %q containing %q", tc.name, tc.input, out, changed, tc.forbidden, tc.wantMark)
		}
	}

	benign := []string{
		"Đơn hàng mã 123456789012 giá 3.500.000 VNĐ",
		"Số hiệu 099999999999 không phải mã tỉnh VN",
		"Ngày 01.02.2026 báo cáo quý 1",
		"Liên hệ số nội bộ 02438251234",
	}
	for _, b := range benign {
		if g.HasPII(b) {
			t.Errorf("benign %q should not trigger HasPII", b)
		}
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
	if !hasSecretEntropy("aB3dE6gH9jK2mN5p") {
		t.Fatal("exact 16-byte high-entropy string must pass hasSecretEntropy")
	}
	if !isValidLuhn("4532 0151 1283 0366") {
		t.Fatal("valid Luhn card with spaces must pass isValidLuhn")
	}
	if !isValidLuhn("4000000000000002") {
		t.Fatal("valid Luhn card with digit 4 doubled to 8 must pass")
	}
	if !isValidLuhn("5500000000000004") {
		t.Fatal("valid Luhn card with digit 5 doubled to 10 (d>9) must pass")
	}
	if isValidLuhn("4532 0151 1283 0367") {
		t.Fatal("invalid Luhn card with spaces must fail isValidLuhn")
	}
	if isValidVNPhone("02438251234") || isValidVNPhone("0112345678") || isValidVNPhone("091234567") || !isValidVNPhone("+84 912.345.678") {
		t.Fatal("isValidVNPhone boundary check failed")
	}
	if isValidVNCCCD("000123456789") || isValidVNCCCD("097123456789") || isValidVNCCCD("079123") || !isValidVNCCCD("096123456789") || !isValidVNCCCD("001123456789") {
		t.Fatal("isValidVNCCCD boundary check failed")
	}
	if hasBankAccountDigits("1234567") || hasBankAccountDigits("12345678901234567") || !hasBankAccountDigits("12345678") || !hasBankAccountDigits("1234567890123456") {
		t.Fatal("hasBankAccountDigits boundary check failed")
	}
	g, err := NewDLPGuard(DLPProfileVNStandard, nil)
	if err != nil {
		t.Fatal(err)
	}
	if scrubbed, changed := g.Scrub("+84912345678"); !changed || scrubbed != "[SĐT ĐÃ CHE]" {
		t.Fatalf("leading +84 must scrub without stray + prefix, got %q changed=%v", scrubbed, changed)
	}
}
