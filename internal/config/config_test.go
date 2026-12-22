package config

import (
	"strings"
	"testing"
	"time"
)

func envMap(m map[string]string) func(string) string {
	return func(k string) string { return m[k] }
}

func TestLoadDefaultsWhenEmpty(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{}))
	if err != nil {
		t.Fatalf("expected defaults to load cleanly, got %v", err)
	}
	if cfg.Env != "dev" {
		t.Errorf("Env = %q, want dev", cfg.Env)
	}
	if cfg.HTTP.ListenAddr != ":8080" || cfg.HTTP.ShutdownGrace != 30*time.Second || cfg.HTTP.AskTimeout != 660*time.Second {
		t.Errorf("unexpected HTTP defaults: %+v", cfg.HTTP)
	}
	if cfg.PG.MaxConns != 20 || cfg.PG.MinConns != 2 || cfg.PG.ConnMaxLifetime != 30*time.Minute {
		t.Errorf("unexpected PG defaults: %+v", cfg.PG)
	}
	if cfg.RateLimit.AskRPM != 120 || cfg.RateLimit.LoginRPM != 20 || cfg.RateLimit.Distributed {
		t.Errorf("unexpected RateLimit defaults: %+v", cfg.RateLimit)
	}
	if !cfg.Features.PluginEnabled(PluginReconcile) || !cfg.Features.PluginEnabled(PluginDiscrepancy) {
		t.Errorf("expected both plugins enabled by default, got %v", cfg.Features.EnabledPlugins)
	}
	if !cfg.Features.EnableEvalAPI {
		t.Error("expected EnableEvalAPI true by default")
	}
}

func TestLoadValidExplicitValues(t *testing.T) {
	secret := strings.Repeat("s", 32)
	cfg, err := Load(envMap(map[string]string{
		"EAIS_ENV":                    "prod",
		"EAIS_LISTEN":                 "127.0.0.1:8080",
		"EAIS_OPS_LISTEN":             "127.0.0.1:9090",
		"EAIS_SHUTDOWN_GRACE_SECONDS": "45",
		"EAIS_PG_MAX_CONNS":           "50",
		"EAIS_PG_MIN_CONNS":           "5",
		"EAIS_PG_CONN_MAX_LIFETIME":   "45m",
		"EAIS_ASK_RPM":                "240",
		"EAIS_LOGIN_RPM":              "30",
		"EAIS_DISTRIBUTED_RATELIMIT":  "true",
		"EAIS_COALESCE_WINDOW_MS":     "250",
		"EAIS_ENABLE_WORKING_BRIEF":   "true",
		"EAIS_BRIEF_HISTORY_TURNS":    "6",
		"EAIS_ENABLE_TELEMETRY":       "true",
		"EAIS_CONFIRM_TOKEN_SECRET":   secret,
		"EAIS_BYOK_KEK":               secret,
		"EAIS_SSO_SIGNING_KEY":        secret,
		"EAIS_HEDGE_DELAY_MS":         "150",
		"EAIS_ENABLE_PLUGINS":         "reconcile",
		"EAIS_ENABLE_EVAL_API":        "false",
	}))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !cfg.IsProd() {
		t.Error("expected IsProd() true")
	}
	if cfg.HTTP.OpsListenAddr != "127.0.0.1:9090" || cfg.HTTP.ShutdownGrace != 45*time.Second {
		t.Errorf("unexpected HTTP config: %+v", cfg.HTTP)
	}
	if cfg.PG.MaxConns != 50 || cfg.PG.MinConns != 5 || cfg.PG.ConnMaxLifetime != 45*time.Minute {
		t.Errorf("unexpected PG config: %+v", cfg.PG)
	}
	if cfg.RateLimit.AskRPM != 240 || !cfg.RateLimit.Distributed || cfg.RateLimit.CoalesceWindow != 250*time.Millisecond {
		t.Errorf("unexpected RateLimit config: %+v", cfg.RateLimit)
	}
	if !cfg.Features.EnableWorkingBrief || cfg.Features.BriefHistoryTurns != 6 || !cfg.Features.EnableTelemetry {
		t.Errorf("unexpected Feature config: %+v", cfg.Features)
	}
	if !cfg.Features.PluginEnabled(PluginReconcile) || cfg.Features.PluginEnabled(PluginDiscrepancy) || cfg.Features.EnableEvalAPI {
		t.Errorf("unexpected Feature plugin/eval config: %+v", cfg.Features)
	}
}

func TestLoadFailFastOnInvalidValues(t *testing.T) {
	cases := []struct {
		name string
		env  map[string]string
		want string
	}{
		{"bad bool", map[string]string{"EAIS_DISTRIBUTED_RATELIMIT": "maybe"}, "EAIS_DISTRIBUTED_RATELIMIT"},
		{"bad int", map[string]string{"EAIS_ASK_RPM": "not-a-number"}, "EAIS_ASK_RPM"},
		{"rpm zero out of range", map[string]string{"EAIS_ASK_RPM": "0"}, "EAIS_ASK_RPM"},
		{"pg max conns negative", map[string]string{"EAIS_PG_MAX_CONNS": "-5"}, "EAIS_PG_MAX_CONNS"},
		{"pg min exceeds max", map[string]string{"EAIS_PG_MAX_CONNS": "10", "EAIS_PG_MIN_CONNS": "15"}, "EAIS_PG_MIN_CONNS"},
		{"bad duration", map[string]string{"EAIS_PG_CONN_MAX_LIFETIME": "forever"}, "EAIS_PG_CONN_MAX_LIFETIME"},
		{"duration too short", map[string]string{"EAIS_PG_CONN_MAX_LIFETIME": "5s"}, "EAIS_PG_CONN_MAX_LIFETIME"},
		{"shutdown grace too high", map[string]string{"EAIS_SHUTDOWN_GRACE_SECONDS": "999"}, "EAIS_SHUTDOWN_GRACE_SECONDS"},
		{"weak confirm secret", map[string]string{"EAIS_CONFIRM_TOKEN_SECRET": "too-short"}, "EAIS_CONFIRM_TOKEN_SECRET"},
		{"weak byok kek", map[string]string{"EAIS_BYOK_KEK": "short"}, "EAIS_BYOK_KEK"},
		{"weak sso signing key", map[string]string{"EAIS_SSO_SIGNING_KEY": "short"}, "EAIS_SSO_SIGNING_KEY"},
		{"bad ops listen", map[string]string{"EAIS_OPS_LISTEN": "invalid-addr"}, "EAIS_OPS_LISTEN"},
		{"bad listen addr", map[string]string{"EAIS_LISTEN": "invalid-addr"}, "EAIS_LISTEN"},
		{"read header exceeds read timeout", map[string]string{"EAIS_HTTP_READ_HEADER_TIMEOUT_SECONDS": "30", "EAIS_HTTP_READ_TIMEOUT_SECONDS": "10"}, "EAIS_HTTP_READ_HEADER_TIMEOUT_SECONDS"},
		{"ops listen collides with listen", map[string]string{"EAIS_LISTEN": ":8080", "EAIS_OPS_LISTEN": ":8080"}, "EAIS_OPS_LISTEN"},
		{"bad env enum", map[string]string{"EAIS_ENV": "mars"}, "EAIS_ENV"},
		{"bad brief turns", map[string]string{"EAIS_BRIEF_HISTORY_TURNS": "-1"}, "EAIS_BRIEF_HISTORY_TURNS"},
		{"bad coalesce ms", map[string]string{"EAIS_COALESCE_WINDOW_MS": "abc"}, "EAIS_COALESCE_WINDOW_MS"},
		{"invalid plugin name", map[string]string{"EAIS_ENABLE_PLUGINS": "unknown"}, "EAIS_ENABLE_PLUGINS"},
		{"invalid plugin mixed with valid", map[string]string{"EAIS_ENABLE_PLUGINS": "reconcile,bad"}, "EAIS_ENABLE_PLUGINS"},
		{"none mixed with plugin", map[string]string{"EAIS_ENABLE_PLUGINS": "none,reconcile"}, "EAIS_ENABLE_PLUGINS"},
		{"empty commas plugin list", map[string]string{"EAIS_ENABLE_PLUGINS": " , "}, "EAIS_ENABLE_PLUGINS"},
		{"invalid eval api bool", map[string]string{"EAIS_ENABLE_EVAL_API": "maybe"}, "EAIS_ENABLE_EVAL_API"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(envMap(tc.env))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.want)
			}
			if !strings.Contains(err.Error(), tc.want) {
				t.Fatalf("error %q does not mention %q", err.Error(), tc.want)
			}
		})
	}
}

func TestLoadFeatureFlagsPluginsAndEval(t *testing.T) {
	cases := []struct {
		name            string
		plugins         string
		evalAPI         string
		wantReconcile   bool
		wantDiscrepancy bool
		wantEvalAPI     bool
	}{
		{"pilot lean mode", "none", "false", false, false, false},
		{"reconcile only", "reconcile", "false", true, false, false},
		{"discrepancy only", "discrepancy", "true", false, true, true},
		{"both case insensitive and dedup", "RECONCILE, discrepancy, reconcile", "true", true, true, true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg, err := Load(envMap(map[string]string{
				"EAIS_ENABLE_PLUGINS":  tc.plugins,
				"EAIS_ENABLE_EVAL_API": tc.evalAPI,
			}))
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got := cfg.Features.PluginEnabled(PluginReconcile); got != tc.wantReconcile {
				t.Errorf("PluginEnabled(reconcile) = %v, want %v", got, tc.wantReconcile)
			}
			if got := cfg.Features.PluginEnabled(PluginDiscrepancy); got != tc.wantDiscrepancy {
				t.Errorf("PluginEnabled(discrepancy) = %v, want %v", got, tc.wantDiscrepancy)
			}
			if cfg.Features.EnableEvalAPI != tc.wantEvalAPI {
				t.Errorf("EnableEvalAPI = %v, want %v", cfg.Features.EnableEvalAPI, tc.wantEvalAPI)
			}
		})
	}
}

func TestValidateRejectsInvalidPluginInStruct(t *testing.T) {
	cfg, err := Load(envMap(map[string]string{}))
	if err != nil {
		t.Fatalf("unexpected load error: %v", err)
	}
	cfg.Features.EnabledPlugins = []string{"nonexistent"}
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "EAIS_ENABLE_PLUGINS") {
		t.Fatalf("expected EAIS_ENABLE_PLUGINS validation error, got %v", err)
	}
}
