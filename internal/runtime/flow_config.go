package runtime

import (
	"io"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/observability/traces"
)

var (
	tenantSlug    = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,62}$`)
	safeDocStemRe = regexp.MustCompile(`[^a-zA-Z0-9_-]+`)
)

func ValidTenantID(id string) bool { return tenantSlug.MatchString(id) }

func SanitizeDocStem(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	folded := normalization.Fold(stem)
	clean := strings.Trim(safeDocStemRe.ReplaceAllString(folded, "_"), "_")
	if clean == "" {
		return "document"
	}
	return strings.ToLower(clean)
}

type FlowLogConfig struct {
	Enabled bool
}

func EnvBool(getenv func(string) string, key string) bool {
	if getenv == nil {
		return false
	}
	raw := strings.ToLower(strings.TrimSpace(getenv(key)))
	return raw == "1" || raw == "true" || raw == "yes"
}

func LoadFlowLogConfig(getenv func(string) string) FlowLogConfig {
	return FlowLogConfig{Enabled: EnvBool(getenv, "EAIS_FLOW_LOG")}
}

func (c FlowLogConfig) NewLogger(w io.Writer) traces.FlowLogger {
	if !c.Enabled {
		return traces.NoopFlowLogger{}
	}
	return traces.NewDevFlowLogger(w)
}
