package overlay

import (
	"strings"
	"testing"
)

func TestLintBundleSecretHygieneAndFalsePositiveGuards(t *testing.T) {
	tempOK := 0.1
	tempBad := 2.5
	cases := []struct {
		name      string
		bundle    ConfigBundle
		wantErr   bool
		wantCode  string
		wantLine  int
		wantCount int
	}{
		{
			name:      "clean instructions with url and smart quoted example",
			bundle:    ConfigBundle{Instructions: "Xem tài liệu tại https://docs.example.com/d/sk-1234567890abcdefghijklmno.\nNếu khách hỏi “mật khẩu wifi là gì?” thì từ chối.", Temperature: &tempOK},
			wantErr:   false,
			wantCount: 0,
		},
		{
			name:     "leaked provider key reports exact line and masks secret",
			bundle:   ConfigBundle{Instructions: "Dòng 1 an toàn\nDòng 2 có URL https://example.com/abc\nDùng key sk-live1234567890abcdefghijklmno để gọi API"},
			wantErr:  true,
			wantCode: "SECRET_PROVIDER_KEY",
			wantLine: 3,
		},
		{
			name:     "leaked password assignment rejected",
			bundle:   ConfigBundle{Instructions: "header\npassword=SuperSecretPassword123"},
			wantErr:  true,
			wantCode: "SECRET_ASSIGNMENT",
			wantLine: 2,
		},
		{
			name:     "temperature out of range rejected",
			bundle:   ConfigBundle{Instructions: "ok", Temperature: &tempBad},
			wantErr:  true,
			wantCode: "TEMPERATURE_OUT_OF_RANGE",
		},
		{
			name:     "instructions over ceiling rejected",
			bundle:   ConfigBundle{Instructions: strings.Repeat("a", MaxInstructionRunes+1)},
			wantErr:  true,
			wantCode: "INSTRUCTIONS_TOO_LONG",
		},
		{
			name:     "large instructions produce warning only",
			bundle:   ConfigBundle{Instructions: strings.Repeat("a", WarnInstructionLen+10)},
			wantErr:  false,
			wantCode: "INSTRUCTIONS_LARGE",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			rep := LintBundle(tc.bundle)
			if rep.HasErrors() != tc.wantErr {
				t.Fatalf("HasErrors() = %v, want %v (findings=%+v)", rep.HasErrors(), tc.wantErr, rep.Findings)
			}
			if tc.wantCode != "" {
				var matched *LintFinding
				for i := range rep.Findings {
					if rep.Findings[i].Code == tc.wantCode {
						matched = &rep.Findings[i]
						break
					}
				}
				if matched == nil {
					t.Fatalf("expected finding code %q, got %+v", tc.wantCode, rep.Findings)
				}
				if tc.wantLine > 0 && matched.Line != tc.wantLine {
					t.Fatalf("line = %d, want %d (finding=%+v)", matched.Line, tc.wantLine, *matched)
				}
				if strings.Contains(matched.Masked, "1234567890") || strings.Contains(matched.Masked, "SuperSecret") {
					t.Fatalf("masked secret leaked raw value: %q", matched.Masked)
				}
			} else if len(rep.Findings) != tc.wantCount {
				t.Fatalf("expected %d findings, got %+v", tc.wantCount, rep.Findings)
			}
		})
	}
}
