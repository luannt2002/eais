package parse

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strings"
	"time"

	"github.com/luannt2002/eais/intelligence/rag/audit"
)

const (
	defaultLayoutParserTimeout = 30 * time.Second
	maxLayoutResponseBytes     = 16 << 20
)

var defaultLayoutHTTPClient = &http.Client{Timeout: defaultLayoutParserTimeout}

type LayoutParser interface {
	ParseLayout(ctx context.Context, filename string, data []byte) (string, error)
}

type HTTPLayoutParser struct {
	Endpoint string
	APIKey   string
	Client   *http.Client
}

type layoutParseRequest struct {
	Filename      string `json:"filename"`
	ContentBase64 string `json:"content_base64"`
}

func (p *HTTPLayoutParser) buildRequest(ctx context.Context, filename string, data []byte) (*http.Request, error) {
	body, err := json.Marshal(layoutParseRequest{
		Filename:      filepath.Base(filename),
		ContentBase64: base64.StdEncoding.EncodeToString(data),
	})
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.Endpoint, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	if key := strings.TrimSpace(p.APIKey); key != "" {
		req.Header.Set("Authorization", "Bearer "+key)
	}
	return req, nil
}

func (p *HTTPLayoutParser) ParseLayout(ctx context.Context, filename string, data []byte) (string, error) {
	if p == nil || strings.TrimSpace(p.Endpoint) == "" {
		return "", fmt.Errorf("layout_parser: missing endpoint")
	}
	if len(data) == 0 {
		return "", fmt.Errorf("layout_parser: empty input")
	}
	req, err := p.buildRequest(ctx, filename, data)
	if err != nil {
		return "", err
	}
	client := p.Client
	if client == nil {
		client = defaultLayoutHTTPClient
	}
	resp, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("layout_parser: request failed: %w", err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxLayoutResponseBytes+1))
	if err != nil {
		return "", fmt.Errorf("layout_parser: read response: %w", err)
	}
	if len(raw) > maxLayoutResponseBytes {
		return "", fmt.Errorf("layout_parser: response exceeds %d byte limit", maxLayoutResponseBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("layout_parser: HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(raw)))
	}
	md, err := ParseJSON(raw)
	if err != nil {
		return "", fmt.Errorf("layout_parser: invalid response payload: %w", err)
	}
	sanitized, _ := audit.SanitizeIngestText(md)
	if sanitized == "" {
		return "", fmt.Errorf("layout_parser: empty markdown output")
	}
	return sanitized, nil
}
