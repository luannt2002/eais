package ingestion

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

const (
	DefaultPDFTimeout = 30 * time.Second
	maxPDFOutputBytes = 32 << 20
	maxPDFStderrBytes = 64 << 10
)

type limitedBuffer struct {
	buf   bytes.Buffer
	limit int
}

func (l *limitedBuffer) Write(p []byte) (int, error) {
	rem := l.limit - l.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			_, _ = l.buf.Write(p[:rem])
		} else {
			_, _ = l.buf.Write(p)
		}
	}
	return len(p), nil
}

func (l *limitedBuffer) String() string { return l.buf.String() }

type TextExtractor interface {
	PDFText(path string) (string, error)
}

type ContextTextExtractor interface {
	PDFTextContext(ctx context.Context, path string) (string, error)
}

type PdfToText struct {
	Timeout time.Duration
}

func (p PdfToText) PDFTextContext(ctx context.Context, path string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = DefaultPDFTimeout
	}
	cctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	cmd := exec.CommandContext(cctx, "pdftotext", "-layout", "-enc", "UTF-8", "--", path, "-")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", contracts.Label(contracts.Infra("pdftotext"), fmt.Errorf("pdftotext %s: %w", path, err))
	}
	stderr := &limitedBuffer{limit: maxPDFStderrBytes}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		return "", contracts.Label(contracts.Infra("pdftotext"), fmt.Errorf("pdftotext %s: %w", path, err))
	}
	out, readErr := io.ReadAll(io.LimitReader(stdout, maxPDFOutputBytes+1))
	exceeded := int64(len(out)) > maxPDFOutputBytes
	if exceeded {
		cancel()
	}
	waitErr := cmd.Wait()
	if readErr != nil {
		return "", contracts.Label(contracts.Infra("pdftotext"), fmt.Errorf("pdftotext %s: %w", path, readErr))
	}
	if exceeded {
		return "", contracts.Errorf(contracts.FaultData, fmt.Sprintf("pdftotext %s vượt giới hạn dung lượng đầu ra", path))
	}
	if waitErr != nil {
		return "", contracts.Label(contracts.Infra("pdftotext"), fmt.Errorf("pdftotext %s: %w (%s)", path, waitErr, strings.TrimSpace(stderr.String())))
	}
	return string(out), nil
}

func (p PdfToText) PDFText(path string) (string, error) {
	return p.PDFTextContext(context.Background(), path)
}

var pdfPageNumberRe = regexp.MustCompile(`(?i)^(?:(?:trang|page|p\.?)\s*\d+(?:\s*(?:/|of|trên)\s*\d+)?|[-–—]?\s*\d+\s*[-–—]?)$`)

func matchDefaultPDFLine(line string) (string, string, bool) {
	s := strings.TrimSpace(line)
	i := 0
	for i < len(s) && s[i] >= '0' && s[i] <= '9' {
		i++
	}
	if i == 0 || i >= len(s) || s[i] != '.' {
		return "", "", false
	}
	rest := s[i+1:]
	trimmed := strings.TrimLeft(rest, " \t\r\n\v\f")
	if len(trimmed) == len(rest) || trimmed == "" {
		return "", "", false
	}
	return s[:i], trimmed, true
}

func StripRepeatingPDFNoise(text string) string {
	pages := strings.Split(text, "\f")
	if len(pages) < 3 {
		return text
	}
	type pageLines struct {
		lines []string
		edges map[string]struct{}
	}
	parsed := make([]pageLines, len(pages))
	freq := make(map[string]int)
	nonEmptyPages := 0
	for i, p := range pages {
		raw := strings.Split(p, "\n")
		var nonEmpty []int
		for idx, l := range raw {
			if strings.TrimSpace(l) != "" {
				nonEmpty = append(nonEmpty, idx)
			}
		}
		edges := make(map[string]struct{})
		if len(nonEmpty) > 0 {
			nonEmptyPages++
			edgeCount := min(2, len(nonEmpty))
			for k := 0; k < edgeCount; k++ {
				edges[normalizePDFEdgeLine(raw[nonEmpty[k]])] = struct{}{}
				edges[normalizePDFEdgeLine(raw[nonEmpty[len(nonEmpty)-1-k]])] = struct{}{}
			}
			for key := range edges {
				freq[key]++
			}
		}
		parsed[i] = pageLines{lines: raw, edges: edges}
	}
	if nonEmptyPages < 3 {
		return text
	}
	threshold := (nonEmptyPages*3 + 4) / 5
	cleanedPages := make([]string, 0, len(pages))
	for _, pl := range parsed {
		var kept []string
		for _, l := range pl.lines {
			t := strings.TrimSpace(l)
			if t == "" || pdfPageNumberRe.MatchString(t) {
				continue
			}
			norm := normalizePDFEdgeLine(t)
			if _, isEdge := pl.edges[norm]; isEdge && freq[norm] >= threshold {
				continue
			}
			kept = append(kept, l)
		}
		if len(kept) > 0 {
			cleanedPages = append(cleanedPages, strings.Join(kept, "\n"))
		}
	}
	return strings.Join(cleanedPages, "\f")
}

func normalizePDFEdgeLine(line string) string {
	return strings.ToLower(strings.Join(strings.Fields(line), " "))
}

func readPDFLines(ctx context.Context, path string, f FileSpec, x TextExtractor) ([]map[string]string, error) {
	if x == nil {
		return nil, contracts.Errorf(contracts.FaultCode, "thiếu TextExtractor cho nguồn pdf_lines")
	}
	if err := checkFileSize(path, f.MaxBytes); err != nil {
		return nil, err
	}
	var (
		txt string
		err error
	)
	if cx, ok := x.(ContextTextExtractor); ok {
		txt, err = cx.PDFTextContext(ctx, path)
	} else {
		txt, err = x.PDFText(path)
	}
	if err != nil {
		return nil, err
	}
	var customRe *regexp.Regexp
	if f.compiledLinePattern != nil {
		customRe = f.compiledLinePattern
	} else if f.LinePattern != "" {
		compiled, err := regexp.Compile(f.LinePattern)
		if err != nil {
			return nil, contracts.Errorf(contracts.FaultData, fmt.Sprintf("line_pattern không hợp lệ: %v", err))
		}
		customRe = compiled
	}
	headerBudget := f.HeaderLines
	if headerBudget <= 0 {
		headerBudget = 1
	}
	var out []map[string]string
	nonEmptySeen := 0
	for i, l := range strings.Split(txt, "\n") {
		text := strings.TrimSpace(l)
		if text == "" {
			continue
		}
		nonEmptySeen++
		var id, body string
		var matched bool
		if customRe != nil {
			if m := customRe.FindStringSubmatch(l); len(m) >= 3 {
				id, body, matched = m[1], m[2], true
			}
		} else {
			id, body, matched = matchDefaultPDFLine(l)
		}
		if matched {
			out = append(out, map[string]string{"record_id": id, "text": body})
			headerBudget = 0
		} else if headerBudget > 0 {
			headerBudget--
		} else {
			out = append(out, map[string]string{
				"record_id": "L" + strconv.Itoa(i+1),
				"text":      text,
				rowProblem:  fmt.Sprintf("dòng %q không theo mẫu \"<n>. <chữ>\" của báo cáo ngày", text),
			})
		}
	}
	if nonEmptySeen == 0 {
		return nil, contracts.Errorf(contracts.FaultData, "PDF không có chữ nào (bản scan chưa có lớp chữ?)")
	}
	return out, nil
}
