package parse

import "testing"

func TestBuildGoogleExportURLValidAndAdversarialSpoofing(t *testing.T) {
	valid := []struct {
		in       string
		wantURL  string
		wantKind string
	}{
		{
			in:       "https://docs.google.com/spreadsheets/d/abc_123-XYZ/edit#gid=456",
			wantURL:  "https://docs.google.com/spreadsheets/d/abc_123-XYZ/export?format=csv&gid=456",
			wantKind: GoogleKindSheet,
		},
		{
			in:       "https://docs.google.com/spreadsheets/d/abc123/edit?gid=789",
			wantURL:  "https://docs.google.com/spreadsheets/d/abc123/export?format=csv&gid=789",
			wantKind: GoogleKindSheet,
		},
		{
			in:       "https://docs.google.com/document/d/doc_99/edit",
			wantURL:  "https://docs.google.com/document/d/doc_99/export?format=docx",
			wantKind: GoogleKindDoc,
		},
		{
			in:       "https://docs.google.com/presentation/d/slide-1/edit",
			wantURL:  "https://docs.google.com/presentation/d/slide-1/export/pptx",
			wantKind: GoogleKindSlide,
		},
		{
			in:       "https://drive.google.com/file/d/file_77/view",
			wantURL:  "https://drive.google.com/uc?export=download&id=file_77",
			wantKind: GoogleKindDrive,
		},
	}
	for _, tc := range valid {
		gotURL, gotKind, err := BuildGoogleExportURL(tc.in)
		if err != nil || gotURL != tc.wantURL || gotKind != tc.wantKind {
			t.Errorf("BuildGoogleExportURL(%q) = (%q, %q, %v), want (%q, %q, nil)", tc.in, gotURL, gotKind, err, tc.wantURL, tc.wantKind)
		}
	}

	spoofed := []string{
		"",
		"http://docs.google.com/document/d/abc123/edit",
		"https://evil-docs.google.com/document/d/abc123/edit",
		"https://evil.com/docs.google.com/spreadsheets/d/abc123/edit",
		"https://docs.google.com@evil.com/document/d/abc123/edit",
		"javascript://docs.google.com/document/d/abc123",
		"file:///docs.google.com/document/d/abc123",
		"https://docs.google.com/document/d/../etc/passwd",
		"https://docs.google.com/spreadsheets/d/abc123/edit#gid=123&evil=1",
	}
	for _, bad := range spoofed {
		if bad == "https://docs.google.com/spreadsheets/d/abc123/edit#gid=123&evil=1" {
			got, _, err := BuildGoogleExportURL(bad)
			if err != nil || got != "https://docs.google.com/spreadsheets/d/abc123/export?format=csv&gid=123" {
				t.Errorf("expected sanitized gid only, got %q err=%v", got, err)
			}
			continue
		}
		if got, _, err := BuildGoogleExportURL(bad); err == nil {
			t.Errorf("spoofed URL %q must be rejected, got %q", bad, got)
		}
	}
}
