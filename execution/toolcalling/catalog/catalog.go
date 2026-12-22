package catalog

import (
	"errors"
	"fmt"
	"maps"
	"strings"
)

type ToolKind string

const (
	KindWebhook   ToolKind = "webhook"
	KindHTTPQuery ToolKind = "http_query"
	KindEmail     ToolKind = "email"
	KindMCPTool   ToolKind = "mcp_tool"
)

var (
	ErrInvalidName   = errors.New("catalog: tool name must be snake_case (1..100 chars)")
	ErrInvalidKind   = errors.New("catalog: unsupported tool kind")
	ErrInvalidConfig = errors.New("catalog: invalid tool config")
	ErrInUse         = errors.New("catalog: template is still bound to tenants")
	ErrNotFound      = errors.New("catalog: template or binding not found")
)

type Template struct {
	Name        string         `json:"name"`
	Kind        ToolKind       `json:"kind"`
	Description string         `json:"description"`
	Config      map[string]any `json:"config"`
	Version     int            `json:"version"`
	Bindings    int            `json:"bindings"`
	UpdatedAt   string         `json:"updated_at,omitempty"`
}

type Binding struct {
	ToolName       string         `json:"tool_name"`
	TemplateName   string         `json:"template_name"`
	Kind           ToolKind       `json:"kind"`
	Enabled        bool           `json:"enabled"`
	OverrideConfig map[string]any `json:"override_config"`
	UpdatedAt      string         `json:"updated_at,omitempty"`
}

type configValidator func(cfg map[string]any) error

var kindValidators = map[ToolKind]configValidator{
	KindWebhook:   validateWebhookConfig,
	KindHTTPQuery: validateWebhookConfig,
	KindEmail:     validateEmailConfig,
	KindMCPTool:   validateMCPConfig,
}

func ValidName(name string) bool {
	s := strings.TrimSpace(name)
	if len(s) == 0 || len(s) > 100 || s[0] < 'a' || s[0] > 'z' {
		return false
	}
	for i := 1; i < len(s); i++ {
		c := s[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_') {
			return false
		}
	}
	return true
}

func ValidKind(kind ToolKind) bool {
	_, ok := kindValidators[kind]
	return ok
}

func MergeConfig(base, override map[string]any) map[string]any {
	out := make(map[string]any, len(base)+len(override))
	maps.Copy(out, base)
	maps.Copy(out, override)
	bh, bok := base["headers"].(map[string]any)
	oh, ook := override["headers"].(map[string]any)
	if bok || ook {
		mergedHeaders := make(map[string]any, len(bh)+len(oh))
		maps.Copy(mergedHeaders, bh)
		maps.Copy(mergedHeaders, oh)
		out["headers"] = mergedHeaders
	}
	return out
}

func ValidateConfig(kind ToolKind, cfg map[string]any) error {
	fn, ok := kindValidators[kind]
	if !ok {
		return fmt.Errorf("%w: %q", ErrInvalidKind, kind)
	}
	if cfg == nil {
		return fmt.Errorf("%w: config object is required", ErrInvalidConfig)
	}
	return fn(cfg)
}

func validateWebhookConfig(cfg map[string]any) error {
	u, _ := cfg["url"].(string)
	u = strings.TrimSpace(u)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return fmt.Errorf("%w: url must start with http:// or https://", ErrInvalidConfig)
	}
	method, _ := cfg["method"].(string)
	switch strings.ToUpper(strings.TrimSpace(method)) {
	case "GET", "POST", "PUT", "PATCH", "DELETE":
	default:
		return fmt.Errorf("%w: invalid HTTP method %q", ErrInvalidConfig, method)
	}
	if rawTimeout, ok := cfg["timeout_ms"]; ok {
		ms := asFloat(rawTimeout)
		if ms < 1000 || ms > 60000 {
			return fmt.Errorf("%w: timeout_ms must be within 1000..60000", ErrInvalidConfig)
		}
	}
	if rawRetry, ok := cfg["retry_max"]; ok {
		r := asFloat(rawRetry)
		if r < 0 || r > 5 {
			return fmt.Errorf("%w: retry_max must be within 0..5", ErrInvalidConfig)
		}
	}
	return nil
}

func validateEmailConfig(cfg map[string]any) error {
	subj, _ := cfg["subject"].(string)
	body, _ := cfg["body"].(string)
	if strings.TrimSpace(subj) == "" || strings.TrimSpace(body) == "" {
		return fmt.Errorf("%w: email requires non-empty subject and body", ErrInvalidConfig)
	}
	return nil
}

func validateMCPConfig(cfg map[string]any) error {
	serverURL, _ := cfg["server_url"].(string)
	toolName, _ := cfg["remote_tool"].(string)
	if (!strings.HasPrefix(serverURL, "https://") && !strings.HasPrefix(serverURL, "http://")) || strings.TrimSpace(toolName) == "" {
		return fmt.Errorf("%w: mcp_tool requires valid server_url and remote_tool", ErrInvalidConfig)
	}
	return nil
}

func asFloat(v any) float64 {
	switch n := v.(type) {
	case float64:
		return n
	case int:
		return float64(n)
	case int64:
		return float64(n)
	default:
		return -1
	}
}
