package ingestion

import (
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/safenet"
)

const (
	maxAttachmentFileBytes = 8 << 20
	maxAttachmentTextRunes = 16000
)

type AttachmentExtractor struct {
	Client *http.Client
}

func NewAttachmentExtractor() *AttachmentExtractor {
	return &AttachmentExtractor{
		Client: safenet.NewClient(safenet.Options{Timeout: 20 * time.Second}),
	}
}

func (e *AttachmentExtractor) ExtractFile(ctx context.Context, att contracts.Attachment) (contracts.MediaObservation, error) {
	if t := strings.TrimSpace(att.Text); t != "" {
		return contracts.MediaObservation{
			Kind:    contracts.MediaFile,
			Name:    att.Name,
			Model:   "inline_text",
			OCRText: trimAttachmentRunes(t, maxAttachmentTextRunes),
		}, nil
	}
	raw, err := e.loadBytes(ctx, att)
	if err != nil {
		return contracts.MediaObservation{}, err
	}
	text, parser, err := extractAttachmentByExt(ctx, att.Name, att.MIMEType, raw)
	if err != nil {
		return contracts.MediaObservation{}, err
	}
	return contracts.MediaObservation{
		Kind:    contracts.MediaFile,
		Name:    att.Name,
		Model:   parser,
		OCRText: trimAttachmentRunes(strings.TrimSpace(text), maxAttachmentTextRunes),
	}, nil
}

func (e *AttachmentExtractor) loadBytes(ctx context.Context, att contracts.Attachment) ([]byte, error) {
	if uri := strings.TrimSpace(att.DataURI); uri != "" {
		_, payload, ok := strings.Cut(uri, ",")
		if !ok {
			return nil, contracts.Errorf(contracts.FaultInput, "data_uri tệp không hợp lệ")
		}
		if base64.StdEncoding.DecodedLen(len(payload)) > maxAttachmentFileBytes+3 {
			return nil, contracts.Errorf(contracts.FaultInput, "tệp đính kèm vượt quá 8MB")
		}
		raw, err := base64.StdEncoding.DecodeString(payload)
		if err != nil {
			return nil, contracts.Errorf(contracts.FaultInput, "không giải mã được base64 của tệp đính kèm")
		}
		if len(raw) > maxAttachmentFileBytes {
			return nil, contracts.Errorf(contracts.FaultInput, "tệp đính kèm vượt quá 8MB")
		}
		return raw, nil
	}
	u := strings.TrimSpace(att.URL)
	if u == "" {
		return nil, contracts.Errorf(contracts.FaultInput, "tệp đính kèm thiếu url, data_uri hoặc text")
	}
	if _, err := safenet.ValidatePublicURL(u, false); err != nil {
		return nil, contracts.Errorf(contracts.FaultPolicy, "url tệp đính kèm bị chặn bởi tường lửa egress: "+err.Error())
	}
	client := e.Client
	if client == nil {
		client = safenet.NewClient(safenet.Options{Timeout: 20 * time.Second})
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("tải tệp đính kèm thất bại (HTTP %d)", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxAttachmentFileBytes+1))
	if err != nil {
		return nil, err
	}
	if len(raw) > maxAttachmentFileBytes {
		return nil, contracts.Errorf(contracts.FaultInput, "tệp đính kèm vượt quá 8MB")
	}
	return raw, nil
}

func extractAttachmentByExt(ctx context.Context, name, mimeType string, raw []byte) (string, string, error) {
	ext := strings.ToLower(filepath.Ext(strings.TrimSpace(name)))
	mt := strings.ToLower(strings.TrimSpace(mimeType))
	switch {
	case ext == ".docx" || strings.Contains(mt, "wordprocessingml"):
		s, err := ParseDOCX(raw)
		return s, "docx_parser", err
	case ext == ".pptx" || strings.Contains(mt, "presentationml"):
		s, err := ParsePPTX(raw)
		return s, "pptx_parser", err
	case ext == ".xlsx" || strings.Contains(mt, "spreadsheetml"):
		s, err := parseTempFile(".xlsx", raw, func(p string) (string, error) { return ParseXLSXFile(p, nil) })
		return s, "xlsx_parser", err
	case ext == ".pdf" || strings.Contains(mt, "pdf"):
		s, err := parseTempFile(".pdf", raw, func(p string) (string, error) { return PdfToText{}.PDFTextContext(ctx, p) })
		return s, "pdf_parser", err
	case ext == ".txt" || ext == ".md" || ext == ".csv" || ext == ".json" || strings.HasPrefix(mt, "text/"):
		return string(raw), "plain_text", nil
	default:
		return "", "", contracts.Errorf(contracts.FaultInput, fmt.Sprintf("chưa hỗ trợ định dạng tệp %q", ext))
	}
}

func parseTempFile(ext string, raw []byte, fn func(string) (string, error)) (string, error) {
	f, err := os.CreateTemp("", "eais-att-*"+ext)
	if err != nil {
		return "", err
	}
	path := f.Name()
	defer os.Remove(path)
	if _, err := f.Write(raw); err != nil {
		_ = f.Close()
		return "", err
	}
	if err := f.Close(); err != nil {
		return "", err
	}
	return fn(path)
}

func trimAttachmentRunes(s string, maxRunes int) string {
	if utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	r := []rune(s)
	return string(r[:maxRunes])
}
