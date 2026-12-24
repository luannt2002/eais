package sheetops

import (
	"strings"
	"testing"
)

func TestNormalizeSpreadsheetHTTPSURL(t *testing.T) {
	got, err := NormalizeSpreadsheetHTTPSURL("https://docs.google.com/spreadsheets/d/1yZa4oLZr-WeK74uGQu6c93SX-VPk8DpExY6fzox6qsc/edit#gid=12345")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := "https://docs.google.com/spreadsheets/d/1yZa4oLZr-WeK74uGQu6c93SX-VPk8DpExY6fzox6qsc/export?format=xlsx"
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}

	blocked := []string{
		"http://docs.google.com/spreadsheets/d/abc/edit",
		"https://localhost:8080/file.xlsx",
		"https://127.0.0.1/file.xlsx",
		"https://10.0.1.16/file.xlsx",
		"https://169.254.169.254/latest/meta-data",
	}
	for _, raw := range blocked {
		if _, err := NormalizeSpreadsheetHTTPSURL(raw); err == nil {
			t.Fatalf("expected error for blocked URL %q", raw)
		}
	}

	direct, err := NormalizeSpreadsheetHTTPSURL("https://example.com/files/report.xlsx")
	if err != nil || !strings.HasSuffix(direct, "/report.xlsx") {
		t.Fatalf("expected direct https xlsx url allowed, got %q (err=%v)", direct, err)
	}
}
