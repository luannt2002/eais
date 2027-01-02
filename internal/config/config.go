package config

import (
	"fmt"
	"os"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/module"
)

type HTTPConfig struct {
	ListenAddr             string
	OpsListenAddr          string
	HostGuard              bool
	InspectorEnabled       bool
	CORSOrigins            string
	TrustedProxies         string
	ReadHeaderTimeout      time.Duration
	ReadTimeout            time.Duration
	IdleTimeout            time.Duration
	AskTimeout             time.Duration
	ShutdownGrace          time.Duration
	MaxAskMediaConcurrency int
	MaxAskMediaBytes       int64
}

type PGConfig struct {
	DSN             string
	AdminDSN        string
	MaxConns        int32
	MinConns        int32
	ConnMaxLifetime time.Duration
	ConnMaxIdleTime time.Duration
}

type RateLimitConfig struct {
	AskRPM         int
	LoginRPM       int
	Distributed    bool
	CoalesceWindow time.Duration
}

const (
	PluginReconcile   = "reconcile"
	PluginDiscrepancy = "discrepancy"
)

type FeatureConfig struct {
	EnableWorkingBrief bool
	BriefHistoryTurns  int
	EnableTelemetry    bool
	QAControls         bool
	FlowLog            bool
	HedgeDelay         time.Duration
	EnabledPlugins     []string
	EnableEvalAPI      bool
	MultiPod           bool
	RequirePdftotext   bool
	QuotaFailClosed    bool
	QuickLogin         bool
	EnabledModules     []string
}

func (f FeatureConfig) PluginEnabled(name string) bool {
	target := strings.ToLower(strings.TrimSpace(name))
	for _, p := range f.EnabledPlugins {
		if strings.EqualFold(p, target) {
			return true
		}
	}
	return false
}

func (f FeatureConfig) ModuleEnabled(name string) bool {
	target := strings.ToLower(strings.TrimSpace(name))
	for _, m := range f.EnabledModules {
		if strings.EqualFold(m, target) {
			return true
		}
	}
	return false
}

type SecretConfig struct {
	ConfirmTokenSecret string
	BYOKKEK            string
	SSOSigningKey      string
}

type PathConfig struct {
	FailureFlywheelPath string
	JobsStatePath       string
	BlockMonitorPath    string
	TenantsDir          string
}

type Config struct {
	Env       string
	HTTP      HTTPConfig
	PG        PGConfig
	RateLimit RateLimitConfig
	Features  FeatureConfig
	Secrets   SecretConfig
	Paths     PathConfig
}

func Load(getenv func(string) string) (Config, error) {
	if getenv == nil {
		getenv = os.Getenv
	}
	var cfg Config
	var err error

	if cfg.Env, err = ParseEnum(getenv, "EAIS_ENV", "dev", "dev", "uat", "staging", "prod", "production", "test"); err != nil {
		return cfg, err
	}
	if err = loadHTTP(getenv, &cfg.HTTP); err != nil {
		return cfg, err
	}
	if err = loadPG(getenv, &cfg.PG); err != nil {
		return cfg, err
	}
	if err = loadRateLimit(getenv, &cfg.RateLimit); err != nil {
		return cfg, err
	}
	if err = loadFeatures(getenv, cfg.IsProd(), &cfg.Features); err != nil {
		return cfg, err
	}
	cfg.Secrets = SecretConfig{
		ConfirmTokenSecret: ParseString(getenv, "EAIS_CONFIRM_TOKEN_SECRET", ""),
		BYOKKEK:            ParseString(getenv, "EAIS_BYOK_KEK", ""),
		SSOSigningKey:      ParseString(getenv, "EAIS_SSO_SIGNING_KEY", ""),
	}
	cfg.Paths = PathConfig{
		FailureFlywheelPath: ParseString(getenv, "EAIS_FAILURE_FLYWHEEL_PATH", ""),
		JobsStatePath:       ParseString(getenv, "EAIS_JOBS_STATE_PATH", ""),
		BlockMonitorPath:    ParseString(getenv, "EAIS_BLOCK_MONITOR_PATH", ""),
		TenantsDir:          ParseString(getenv, "EAIS_TENANTS_DIR", ""),
	}
	if err = cfg.Validate(); err != nil {
		return cfg, fmt.Errorf("config validation: %w", err)
	}
	return cfg, nil
}

func loadHTTP(getenv func(string) string, h *HTTPConfig) error {
	var err error
	h.ListenAddr = ParseString(getenv, "EAIS_LISTEN", ":8080")
	h.OpsListenAddr = ParseString(getenv, "EAIS_OPS_LISTEN", "")
	h.CORSOrigins = ParseString(getenv, "EAIS_CORS_ORIGINS", "")
	h.TrustedProxies = ParseString(getenv, "EAIS_TRUSTED_PROXIES", "")
	if h.HostGuard, err = ParseBool(getenv, "EAIS_HOST_GUARD", false); err != nil {
		return err
	}
	if h.InspectorEnabled, err = ParseBool(getenv, "EAIS_INSPECTOR_ENABLED", false); err != nil {
		return err
	}
	if h.ReadHeaderTimeout, err = ParseDurationSeconds(getenv, "EAIS_HTTP_READ_HEADER_TIMEOUT_SECONDS", 5, 1, 60); err != nil {
		return err
	}
	if h.ReadTimeout, err = ParseDurationSeconds(getenv, "EAIS_HTTP_READ_TIMEOUT_SECONDS", 30, 1, 600); err != nil {
		return err
	}
	if h.IdleTimeout, err = ParseDurationSeconds(getenv, "EAIS_HTTP_IDLE_TIMEOUT_SECONDS", 60, 5, 600); err != nil {
		return err
	}
	if h.AskTimeout, err = ParseDurationSeconds(getenv, "EAIS_ASK_TIMEOUT_SECONDS", 660, 5, 3600); err != nil {
		return err
	}
	if h.ShutdownGrace, err = ParseDurationSeconds(getenv, "EAIS_SHUTDOWN_GRACE_SECONDS", 30, 1, 300); err != nil {
		return err
	}
	if h.MaxAskMediaConcurrency, err = ParseInt(getenv, "EAIS_MAX_ASK_MEDIA_CONCURRENCY", 4, 1, 64); err != nil {
		return err
	}
	maxMedia, err := ParseInt(getenv, "EAIS_MAX_ASK_MEDIA_BYTES", 16<<20, 64<<10, 64<<20)
	if err != nil {
		return err
	}
	h.MaxAskMediaBytes = int64(maxMedia)
	return nil
}

func loadPG(getenv func(string) string, p *PGConfig) error {
	var err error
	p.DSN = ParseString(getenv, "EAIS_PG_DSN", "")
	p.AdminDSN = ParseString(getenv, "EAIS_PG_ADMIN_DSN", "")
	maxC, err := ParseInt(getenv, "EAIS_PG_MAX_CONNS", 20, 1, 500)
	if err != nil {
		return err
	}
	minC, err := ParseInt(getenv, "EAIS_PG_MIN_CONNS", 2, 0, 500)
	if err != nil {
		return err
	}
	p.MaxConns = int32(maxC)
	p.MinConns = int32(minC)
	if p.ConnMaxLifetime, err = ParseDuration(getenv, "EAIS_PG_CONN_MAX_LIFETIME", 30*time.Minute, time.Minute, 24*time.Hour); err != nil {
		return err
	}
	if p.ConnMaxIdleTime, err = ParseDuration(getenv, "EAIS_PG_CONN_MAX_IDLE_TIME", 5*time.Minute, 10*time.Second, 24*time.Hour); err != nil {
		return err
	}
	return nil
}

func loadRateLimit(getenv func(string) string, r *RateLimitConfig) error {
	var err error
	if r.AskRPM, err = ParseInt(getenv, "EAIS_ASK_RPM", 120, 1, 100000); err != nil {
		return err
	}
	if r.LoginRPM, err = ParseInt(getenv, "EAIS_LOGIN_RPM", 20, 1, 100000); err != nil {
		return err
	}
	if r.Distributed, err = ParseBool(getenv, "EAIS_DISTRIBUTED_RATELIMIT", false); err != nil {
		return err
	}
	if r.CoalesceWindow, err = ParseDurationMS(getenv, "EAIS_COALESCE_WINDOW_MS", 0, 0, 30000); err != nil {
		return err
	}
	return nil
}

func loadFeatures(getenv func(string) string, isProd bool, f *FeatureConfig) error {
	var err error
	if f.EnableWorkingBrief, err = ParseBool(getenv, "EAIS_ENABLE_WORKING_BRIEF", false); err != nil {
		return err
	}
	if f.BriefHistoryTurns, err = ParseInt(getenv, "EAIS_BRIEF_HISTORY_TURNS", 0, 0, 100); err != nil {
		return err
	}
	if f.EnableTelemetry, err = ParseBool(getenv, "EAIS_ENABLE_TELEMETRY", false); err != nil {
		return err
	}
	if f.QAControls, err = ParseBool(getenv, "EAIS_QA_CONTROLS", false); err != nil {
		return err
	}
	if f.FlowLog, err = ParseBool(getenv, "EAIS_FLOW_LOG", false); err != nil {
		return err
	}
	if f.HedgeDelay, err = ParseDurationMS(getenv, "EAIS_HEDGE_DELAY_MS", 0, 0, 60000); err != nil {
		return err
	}
	if f.EnabledPlugins, err = ParsePluginList(getenv, "EAIS_ENABLE_PLUGINS", []string{PluginReconcile, PluginDiscrepancy}); err != nil {
		return err
	}
	if f.EnableEvalAPI, err = ParseBool(getenv, "EAIS_ENABLE_EVAL_API", !isProd); err != nil {
		return err
	}
	if f.MultiPod, err = ParseBool(getenv, "EAIS_MULTI_POD", false); err != nil {
		return err
	}
	if f.RequirePdftotext, err = ParseBool(getenv, "EAIS_REQUIRE_PDFTOTEXT", false); err != nil {
		return err
	}
	if f.QuotaFailClosed, err = ParseBool(getenv, "EAIS_QUOTA_FAIL_CLOSED", isProd); err != nil {
		return err
	}
	quickEAIS, err := ParseBool(getenv, "EAIS_QUICK_LOGIN", false)
	if err != nil {
		return err
	}
	quickSSO, err := ParseBool(getenv, "SSO_ENABLE_QUICK_LOGIN", false)
	if err != nil {
		return err
	}
	f.QuickLogin = quickEAIS || quickSSO
	if f.EnabledModules, err = module.ParseEnabledSpec(getenv("EAIS_MODULES"), module.AllKnownNames()); err != nil {
		return err
	}
	return nil
}
