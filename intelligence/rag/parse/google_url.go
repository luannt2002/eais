package parse

import (
	"fmt"
	"regexp"
)

const (
	GoogleKindSheet = "gsheet"
	GoogleKindDoc   = "gdoc"
	GoogleKindSlide = "gslide"
	GoogleKindDrive = "gdrive"
)

var (
	googleSheetRe = regexp.MustCompile(`(?i)docs\.google\.com/spreadsheets/d/([a-zA-Z0-9_-]+)`)
	googleDocRe   = regexp.MustCompile(`(?i)docs\.google\.com/document/d/([a-zA-Z0-9_-]+)`)
	googleSlideRe = regexp.MustCompile(`(?i)docs\.google\.com/presentation/d/([a-zA-Z0-9_-]+)`)
	googleDriveRe = regexp.MustCompile(`(?i)drive\.google\.com/file/d/([a-zA-Z0-9_-]+)`)
	googleGIDRe   = regexp.MustCompile(`(?i)[?&#]gid=(\d+)`)
)

func BuildGoogleExportURL(rawURL string) (exportURL, kind string, err error) {
	if m := googleSheetRe.FindStringSubmatch(rawURL); m != nil {
		gid := ""
		if gm := googleGIDRe.FindStringSubmatch(rawURL); gm != nil {
			gid = "&gid=" + gm[1]
		}
		return fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=csv%s", m[1], gid), GoogleKindSheet, nil
	}
	if m := googleDocRe.FindStringSubmatch(rawURL); m != nil {
		return fmt.Sprintf("https://docs.google.com/document/d/%s/export?format=docx", m[1]), GoogleKindDoc, nil
	}
	if m := googleSlideRe.FindStringSubmatch(rawURL); m != nil {
		return fmt.Sprintf("https://docs.google.com/presentation/d/%s/export/pptx", m[1]), GoogleKindSlide, nil
	}
	if m := googleDriveRe.FindStringSubmatch(rawURL); m != nil {
		return fmt.Sprintf("https://drive.google.com/uc?export=download&id=%s", m[1]), GoogleKindDrive, nil
	}
	return "", "", fmt.Errorf("google_url: unsupported url (expected Google Sheets, Docs, Slides, or Drive file)")
}
