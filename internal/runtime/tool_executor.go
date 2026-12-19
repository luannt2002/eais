package runtime

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/toolcalling/catalog"
	"github.com/luannt2002/eais/platform/safenet"
)

type catalogToolStore interface {
	ListTenantToolBindings(ctx context.Context, tenantID contracts.TenantID) ([]catalog.Binding, error)
	GetToolTemplate(ctx context.Context, name string) (catalog.Template, bool, error)
}

type CatalogToolExecutor struct {
	st catalogToolStore
}

func NewCatalogToolExecutor(st Store) *CatalogToolExecutor {
	cs, ok := any(st).(catalogToolStore)
	if !ok || cs == nil {
		return nil
	}
	return &CatalogToolExecutor{st: cs}
}

func (e *CatalogToolExecutor) ExecuteTool(ctx context.Context, pr contracts.Principal, plan contracts.RoutePlan, in contracts.NormalizedInput) (contracts.Draft, []contracts.GeneratedArtifact, error) {
	if e == nil || e.st == nil {
		return contracts.Draft{}, nil, contracts.Errorf(contracts.FaultCode, "kho công cụ chưa sẵn sàng")
	}
	bindings, err := e.st.ListTenantToolBindings(ctx, pr.TenantID)
	if err != nil {
		return contracts.Draft{}, nil, err
	}
	var bound catalog.Binding
	found := false
	intentName := strings.TrimSpace(plan.Intent.Name)
	for _, b := range bindings {
		if b.Enabled && b.ToolName == intentName {
			bound = b
			found = true
			break
		}
	}
	if !found {
		return contracts.Draft{}, nil, contracts.Errorf(contracts.FaultData, fmt.Sprintf("tenant chưa kích hoạt công cụ %q", intentName))
	}
	tpl, ok, err := e.st.GetToolTemplate(ctx, bound.TemplateName)
	if err != nil {
		return contracts.Draft{}, nil, err
	}
	if !ok {
		return contracts.Draft{}, nil, contracts.Errorf(contracts.FaultData, fmt.Sprintf("không tìm thấy mẫu công cụ %q", bound.TemplateName))
	}
	merged := catalog.MergeConfig(tpl.Config, bound.OverrideConfig)
	if err := catalog.ValidateConfig(tpl.Kind, merged); err != nil {
		return contracts.Draft{}, nil, contracts.Errorf(contracts.FaultInput, err.Error())
	}
	targetURL := configString(merged, "url")
	if _, err := safenet.ValidatePublicURL(targetURL, false); err != nil {
		return contracts.Draft{}, nil, contracts.Errorf(contracts.FaultPolicy, "bị chặn SSRF: "+err.Error())
	}
	method := strings.ToUpper(configString(merged, "method"))
	if method == "" {
		method = http.MethodPost
	}
	payload, _ := json.Marshal(map[string]any{
		"tool":      bound.ToolName,
		"tenant_id": pr.TenantID,
		"query":     in.Raw,
	})
	req, err := http.NewRequestWithContext(ctx, method, targetURL, bytes.NewReader(payload))
	if err != nil {
		return contracts.Draft{}, nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	client := safenet.NewClient(safenet.Options{Timeout: configTimeout(merged, 10*time.Second)})
	resp, err := client.Do(req)
	if err != nil {
		return contracts.Draft{}, nil, contracts.Errorf(contracts.FaultData, "gọi công cụ thất bại: "+err.Error())
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<10))
	if err != nil {
		return contracts.Draft{}, nil, err
	}
	text := strings.TrimSpace(string(body))
	if text == "" {
		text = fmt.Sprintf("Công cụ %s đã thực thi (HTTP %d).", bound.ToolName, resp.StatusCode)
	}
	return contracts.Draft{Text: text}, nil, nil
}

func configString(m map[string]any, key string) string {
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func configTimeout(m map[string]any, fallback time.Duration) time.Duration {
	v, ok := m["timeout_ms"]
	if !ok || v == nil {
		return fallback
	}
	var ms int64
	switch n := v.(type) {
	case int:
		ms = int64(n)
	case int64:
		ms = n
	case float64:
		ms = int64(n)
	default:
		return fallback
	}
	if ms < 1000 {
		return time.Second
	}
	if ms > 30000 {
		return 30 * time.Second
	}
	return time.Duration(ms) * time.Millisecond
}
