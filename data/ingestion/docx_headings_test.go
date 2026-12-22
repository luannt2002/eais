package ingestion

import "testing"

func TestInferStructuralHeadingLevel(t *testing.T) {
	cases := []struct {
		text string
		want int
	}{
		{"Phần I. Quy định chung", 1},
		{"Chương III: Quản lý truy cập", 2},
		{"II. Phạm vi áp dụng", 2},
		{"Điều 14. Quản lý tài khoản người dùng", 3},
		{"Mục 2. Sao lưu dự phòng", 3},
		{"Article 5: Data Retention", 3},
		{"1. Tổ chức quy định chi tiết về mật khẩu.", 0},
		{"| Col1 | Col2 |", 0},
		{"# Already Heading", 0},
	}
	for _, tc := range cases {
		if got := inferStructuralHeadingLevel(tc.text); got != tc.want {
			t.Errorf("inferStructuralHeadingLevel(%q) = %d, want %d", tc.text, got, tc.want)
		}
	}
}
