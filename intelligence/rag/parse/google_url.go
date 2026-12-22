package parse

import (
	"fmt"
	"net/url"
	"strings"
)

const (
	GoogleKindSheet = "gsheet"
	GoogleKindDoc   = "gdoc"
	GoogleKindSlide = "gslide"
	GoogleKindDrive = "gdrive"
)

func BuildGoogleExportURL(rawURL string) (exportURL, kind string, err error) {
	u, parseErr := url.Parse(strings.TrimSpace(rawURL))
	if parseErr != nil || !strings.EqualFold(u.Scheme, "https") || u.User != nil {
		return "", "", fmt.Errorf("google_url: unsupported url (expected https Google Sheets, Docs, Slides, or Drive file)")
	}
	host := strings.ToLower(u.Host)
	segs := splitNonEmptyPath(u.Path)
	switch host {
	case "docs.google.com":
		if len(segs) >= 3 && segs[1] == "d" && isGoogleFileID(segs[2]) {
			id := segs[2]
			switch strings.ToLower(segs[0]) {
			case "spreadsheets":
				gid := extractGoogleGID(u)
				if gid != "" {
					gid = "&gid=" + gid
				}
				return fmt.Sprintf("https://docs.google.com/spreadsheets/d/%s/export?format=csv%s", id, gid), GoogleKindSheet, nil
			case "document":
				return fmt.Sprintf("https://docs.google.com/document/d/%s/export?format=docx", id), GoogleKindDoc, nil
			case "presentation":
				return fmt.Sprintf("https://docs.google.com/presentation/d/%s/export/pptx", id), GoogleKindSlide, nil
			}
		}
	case "drive.google.com":
		if len(segs) >= 3 && strings.EqualFold(segs[0], "file") && segs[1] == "d" && isGoogleFileID(segs[2]) {
			return fmt.Sprintf("https://drive.google.com/uc?export=download&id=%s", segs[2]), GoogleKindDrive, nil
		}
	}
	return "", "", fmt.Errorf("google_url: unsupported url (expected Google Sheets, Docs, Slides, or Drive file)")
}

func splitNonEmptyPath(p string) []string {
	var out []string
	for _, s := range strings.Split(p, "/") {
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}

func isGoogleFileID(id string) bool {
	if id == "" {
		return false
	}
	for i := 0; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func extractGoogleGID(u *url.URL) string {
	if g := u.Query().Get("gid"); isASCIIDigits(g) {
		return g
	}
	for _, part := range strings.Split(u.Fragment, "&") {
		if k, v, ok := strings.Cut(part, "="); ok && strings.EqualFold(k, "gid") && isASCIIDigits(v) {
			return v
		}
	}
	return ""
}

func isASCIIDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}
