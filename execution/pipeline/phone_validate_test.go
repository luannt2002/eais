package pipeline

import "testing"

func TestValidateVNPhoneInText(t *testing.T) {
	validCases := []string{
		"Tên Luân, SĐT 0912 345 678 ngày mai",
		"zalo: 0353988280",
		"số điện thoại +84 987 654 321",
		"Giá gói 10 buổi là 3999000 nhé",
	}
	for _, q := range validCases {
		if msg, ok := ValidateVNPhoneInText(q); !ok {
			t.Fatalf("expected valid for %q, got error %q", q, msg)
		}
	}

	invalidCases := []string{
		"ten luan, sdt 0433434443434343 ngyaf mốt nhé",
		"SĐT 0123456789",
		"zalo 0912345",
		"Đặt lịch gội đầu cho mình, sđt 012345",
	}
	for _, q := range invalidCases {
		if _, ok := ValidateVNPhoneInText(q); ok {
			t.Fatalf("expected invalid phone for %q", q)
		}
	}
}
