package runtime

import (
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/documents/parse"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
)

type ParserConfig struct {
	SidecarURL    string
	SidecarAPIKey string
	ExcludeSheets []string
}

func LoadParserConfig(getenv func(string) string) ParserConfig {
	if getenv == nil {
		return ParserConfig{}
	}
	cfg := ParserConfig{
		SidecarURL:    strings.TrimSpace(getenv("EAIS_PARSE_SIDECAR_URL")),
		SidecarAPIKey: strings.TrimSpace(getenv("EAIS_PARSE_SIDECAR_KEY")),
	}
	if raw := strings.TrimSpace(getenv("EAIS_PARSE_EXCLUDE_SHEETS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if p := strings.TrimSpace(part); p != "" {
				cfg.ExcludeSheets = append(cfg.ExcludeSheets, p)
			}
		}
	}
	return cfg
}

func BuildTieredParser(cfg ParserConfig, localPDF func(string) (string, error)) *documents.TieredParser {
	tp := &documents.TieredParser{
		LocalPDF:      localPDF,
		ExcludeSheets: cfg.ExcludeSheets,
	}
	if cfg.SidecarURL != "" {
		tp.Sidecar = &parse.HTTPLayoutParser{
			Endpoint: cfg.SidecarURL,
			APIKey:   cfg.SidecarAPIKey,
			Client:   &http.Client{Timeout: 60 * time.Second},
		}
	}
	return tp
}

func OpenFailureRecorderFromEnv(path string, dlp *guardrails.DLPGuard) (*traces.FailureRecorder, io.Closer, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return nil, nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return nil, nil, fmt.Errorf("failure flywheel mkdir: %w", err)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("failure flywheel open: %w", err)
	}
	var scrub func(string) (string, bool)
	if dlp != nil {
		scrub = dlp.Scrub
	}
	return traces.NewFailureRecorder(f, scrub), f, nil
}

func ParseBoolEnv(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	return s == "1" || s == "true" || s == "yes"
}

func ParseBoolEnvDefault(v string, fallback bool) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" {
		return fallback
	}
	return s == "1" || s == "true" || s == "yes"
}
