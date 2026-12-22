package runtime

import (
	"bytes"
	"strings"
	"testing"

	"github.com/luannt2002/eais/observability/traces"
)

func TestFlowConfigTenantIDDocStemAndEnvBool(t *testing.T) {
	for _, ok := range []string{"a", "tenant-1", "acme_01", strings.Repeat("a", 63)} {
		if !ValidTenantID(ok) {
			t.Errorf("ValidTenantID(%q) expected true", ok)
		}
	}
	for _, bad := range []string{"", "-bad", "_bad", "Bad", "a b", strings.Repeat("a", 64)} {
		if ValidTenantID(bad) {
			t.Errorf("ValidTenantID(%q) expected false", bad)
		}
	}

	cases := map[string]string{
		"Báo cáo Quý 4 (2026).pdf": "bao_cao_quy_4_2026",
		"  ../secret/My_File-1.md": "my_file-1",
		"!!!.txt":                  "document",
	}
	for in, want := range cases {
		if got := SanitizeDocStem(in); got != want {
			t.Errorf("SanitizeDocStem(%q) = %q, want %q", in, got, want)
		}
	}

	if EnvBool(nil, "K") {
		t.Fatal("nil getenv must return false")
	}
	env := map[string]string{"A": "1", "B": "true", "C": "YES", "D": "false", "EAIS_FLOW_LOG": "true"}
	getter := func(k string) string { return env[k] }
	if !EnvBool(getter, "A") || !EnvBool(getter, "B") || !EnvBool(getter, "C") || EnvBool(getter, "D") {
		t.Fatal("unexpected EnvBool results")
	}

	cfgOff := LoadFlowLogConfig(func(string) string { return "" })
	if _, ok := cfgOff.NewLogger(&bytes.Buffer{}).(traces.NoopFlowLogger); !ok {
		t.Fatal("disabled FlowLogConfig must return NoopFlowLogger")
	}
	cfgOn := LoadFlowLogConfig(getter)
	if !cfgOn.Enabled {
		t.Fatal("expected FlowLogConfig.Enabled=true")
	}
	if _, ok := cfgOn.NewLogger(&bytes.Buffer{}).(traces.NoopFlowLogger); ok {
		t.Fatal("enabled FlowLogConfig must not return NoopFlowLogger")
	}
}
