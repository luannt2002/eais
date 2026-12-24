package sheetops

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"io"
	"regexp"
	"strings"
)

var (
	wordParagraphRe = regexp.MustCompile(`(?s)<w:p\b[^>]*>.*?</w:p>`)
	wordTextNodeRe  = regexp.MustCompile(`(?s)(<w:t\b[^>]*>)(.*?)(</w:t>)`)
	wordTableRowRe  = regexp.MustCompile(`(?s)<w:tr\b[^>]*>.*?</w:tr>`)
	placeholderRe   = regexp.MustCompile(`\{\{[^{}]+\}\}`)
)

func renderDocxDocument(templateBytes []byte, placeholders map[string]string, tableRows []map[string]string) ([]byte, error) {
	zr, err := zip.NewReader(bytes.NewReader(templateBytes), int64(len(templateBytes)))
	if err != nil {
		return nil, fmt.Errorf("sheetops: invalid docx template: %w", err)
	}
	var out bytes.Buffer
	zw := zip.NewWriter(&out)
	for _, f := range zr.File {
		rc, err := f.Open()
		if err != nil {
			return nil, err
		}
		content, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return nil, err
		}
		if strings.HasPrefix(f.Name, "word/") && strings.HasSuffix(f.Name, ".xml") {
			s := normalizeDocxPlaceholders(string(content))
			if len(tableRows) > 0 && strings.Contains(s, "{{row.") {
				s = expandDocxTableRows(s, tableRows)
			}
			for k, v := range placeholders {
				s = strings.ReplaceAll(s, "{{"+k+"}}", escapeXMLText(v))
			}
			content = []byte(s)
		}
		if err := addZipEntry(zw, f.Name, content); err != nil {
			return nil, err
		}
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

func verifyRenderedDocx(docxBytes []byte, expectedTotal string) error {
	zr, err := zip.NewReader(bytes.NewReader(docxBytes), int64(len(docxBytes)))
	if err != nil {
		return fmt.Errorf("sheetops: post-gate invalid rendered docx: %w", err)
	}
	var allXML strings.Builder
	for _, f := range zr.File {
		if !strings.HasPrefix(f.Name, "word/") || !strings.HasSuffix(f.Name, ".xml") {
			continue
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		raw, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			return err
		}
		s := string(raw)
		if leftover := placeholderRe.FindString(s); leftover != "" {
			return fmt.Errorf("sheetops: post-gate blocked export due to unreplaced placeholder %s in %s", leftover, f.Name)
		}
		allXML.WriteString(s)
	}
	if total := strings.TrimSpace(expectedTotal); total != "" && total != "0" {
		if !strings.Contains(allXML.String(), escapeXMLText(total)) {
			return fmt.Errorf("sheetops: post-gate blocked export because total %q does not appear in rendered docx", total)
		}
	}
	return nil
}

func normalizeDocxPlaceholders(xmlBody string) string {
	return wordParagraphRe.ReplaceAllStringFunc(xmlBody, func(p string) string {
		if !strings.Contains(p, "{") {
			return p
		}
		matches := wordTextNodeRe.FindAllStringSubmatchIndex(p, -1)
		if len(matches) < 2 {
			return p
		}
		type textSpan struct {
			openStart, openEnd   int
			textStart, textEnd   int
			closeStart, closeEnd int
			text                 string
		}
		spans := make([]textSpan, len(matches))
		var full strings.Builder
		offsets := make([]int, len(matches)+1)
		for i, m := range matches {
			t := p[m[4]:m[5]]
			spans[i] = textSpan{
				openStart: m[2], openEnd: m[3],
				textStart: m[4], textEnd: m[5],
				closeStart: m[6], closeEnd: m[7],
				text: t,
			}
			offsets[i] = full.Len()
			full.WriteString(t)
		}
		offsets[len(matches)] = full.Len()
		joined := full.String()
		phLocs := placeholderRe.FindAllStringIndex(joined, -1)
		if len(phLocs) == 0 {
			return p
		}

		updated := make([]string, len(spans))
		for i, sp := range spans {
			updated[i] = sp.text
		}
		changed := false
		for _, loc := range phLocs {
			startPos, endPos := loc[0], loc[1]
			firstIdx, lastIdx := -1, -1
			for i := range spans {
				if offsets[i+1] > startPos && firstIdx == -1 {
					firstIdx = i
				}
				if offsets[i] < endPos {
					lastIdx = i
				}
			}
			if firstIdx == -1 || firstIdx == lastIdx {
				continue
			}
			changed = true
			prefix := joined[offsets[firstIdx]:startPos]
			placeholder := joined[startPos:endPos]
			suffix := ""
			if endPos < offsets[lastIdx+1] {
				suffix = joined[endPos:offsets[lastIdx+1]]
			}
			updated[firstIdx] = prefix + placeholder
			for i := firstIdx + 1; i < lastIdx; i++ {
				updated[i] = ""
			}
			updated[lastIdx] = suffix
		}
		if !changed {
			return p
		}

		var out strings.Builder
		cursor := 0
		for i, sp := range spans {
			out.WriteString(p[cursor:sp.textStart])
			out.WriteString(updated[i])
			cursor = sp.textEnd
		}
		out.WriteString(p[cursor:])
		return out.String()
	})
}

func expandDocxTableRows(xmlBody string, tableRows []map[string]string) string {
	return wordTableRowRe.ReplaceAllStringFunc(xmlBody, func(tr string) string {
		if !strings.Contains(tr, "{{row.") {
			return tr
		}
		var out strings.Builder
		for _, rowData := range tableRows {
			rendered := tr
			for k, v := range rowData {
				rendered = strings.ReplaceAll(rendered, "{{row."+k+"}}", escapeXMLText(v))
			}
			out.WriteString(rendered)
		}
		return out.String()
	})
}

func escapeXMLText(s string) string {
	var b bytes.Buffer
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}
