package runtime

import (
	"io"
	"path/filepath"
	"strings"

	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/observability/traces"
)

func ValidTenantID(id string) bool {
	if len(id) == 0 || len(id) > 63 {
		return false
	}
	c0 := id[0]
	if !((c0 >= 'a' && c0 <= 'z') || (c0 >= '0' && c0 <= '9')) {
		return false
	}
	for i := 1; i < len(id); i++ {
		c := id[i]
		if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '-') {
			return false
		}
	}
	return true
}

func SanitizeDocStem(filename string) string {
	base := filepath.Base(strings.TrimSpace(filename))
	stem := strings.TrimSuffix(base, filepath.Ext(base))
	folded := normalization.Fold(stem)
	var b strings.Builder
	b.Grow(len(folded))
	prevUnderscore := false
	for i := 0; i < len(folded); i++ {
		c := folded[i]
		isSafe := (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '_' || c == '-'
		if isSafe {
			b.WriteByte(c)
			prevUnderscore = false
		} else if !prevUnderscore {
			b.WriteByte('_')
			prevUnderscore = true
		}
	}
	clean := strings.Trim(b.String(), "_")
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
