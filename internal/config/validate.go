package config

import (
	"fmt"
	"net"
	"strings"
)

const minSecretLength = 32

func (c Config) Validate() error {
	if c.PG.MinConns > c.PG.MaxConns {
		return fmt.Errorf("EAIS_PG_MIN_CONNS (%d) cannot exceed EAIS_PG_MAX_CONNS (%d)", c.PG.MinConns, c.PG.MaxConns)
	}
	if _, _, err := net.SplitHostPort(c.HTTP.ListenAddr); err != nil {
		return fmt.Errorf("EAIS_LISTEN (%q): invalid host:port: %w", c.HTTP.ListenAddr, err)
	}
	if c.HTTP.ReadHeaderTimeout > c.HTTP.ReadTimeout {
		return fmt.Errorf("EAIS_HTTP_READ_HEADER_TIMEOUT_SECONDS (%s) cannot exceed EAIS_HTTP_READ_TIMEOUT_SECONDS (%s)", c.HTTP.ReadHeaderTimeout, c.HTTP.ReadTimeout)
	}
	if c.HTTP.OpsListenAddr != "" {
		if _, _, err := net.SplitHostPort(c.HTTP.OpsListenAddr); err != nil {
			return fmt.Errorf("EAIS_OPS_LISTEN (%q): invalid host:port: %w", c.HTTP.OpsListenAddr, err)
		}
		if strings.EqualFold(c.HTTP.OpsListenAddr, c.HTTP.ListenAddr) {
			return fmt.Errorf("EAIS_OPS_LISTEN (%q) must differ from EAIS_LISTEN (%q)", c.HTTP.OpsListenAddr, c.HTTP.ListenAddr)
		}
	}
	if c.Secrets.ConfirmTokenSecret != "" && len(c.Secrets.ConfirmTokenSecret) < minSecretLength {
		return fmt.Errorf("EAIS_CONFIRM_TOKEN_SECRET must be at least %d bytes", minSecretLength)
	}
	if c.Secrets.BYOKKEK != "" && len(c.Secrets.BYOKKEK) < minSecretLength {
		return fmt.Errorf("EAIS_BYOK_KEK must be at least %d bytes", minSecretLength)
	}
	if c.Secrets.SSOSigningKey != "" && len(c.Secrets.SSOSigningKey) < minSecretLength {
		return fmt.Errorf("EAIS_SSO_SIGNING_KEY must be at least %d bytes", minSecretLength)
	}
	for _, p := range c.Features.EnabledPlugins {
		if p != PluginReconcile && p != PluginDiscrepancy {
			return fmt.Errorf("EAIS_ENABLE_PLUGINS: invalid plugin %q (allowed: reconcile, discrepancy, none)", p)
		}
	}
	return nil
}

func (c Config) IsProd() bool {
	return c.Env == "prod" || c.Env == "production"
}
