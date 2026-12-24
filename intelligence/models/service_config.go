package models

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync/atomic"

	"github.com/luannt2002/eais/core/contracts"
)

type ServiceConfig struct {
	Provider        string
	BaseURL         string
	APIKey          string
	Model           string
	MaxRetries      int
	GatewayProvider string
	ReasoningEffort string
	CacheMode       string
	CacheTTL        string
	ReasoningFormat string
	RoutingFormat   string
	MaxTokens       int
	Temperature     *float64
	badTemperature  bool
}

func ServiceFromEnv(role string) ServiceConfig {
	env := func(k string) string { return os.Getenv("EAIS_" + role + "_" + k) }
	num := func(k string, def int) int {
		v := env(k)
		if v == "" {
			return def
		}
		n, err := strconv.Atoi(v)
		if err != nil {
			return -1
		}
		return n
	}
	var temp *float64
	badTemp := false
	if tv := strings.TrimSpace(env("TEMPERATURE")); tv != "" {
		f, err := strconv.ParseFloat(tv, 64)
		if err != nil || f < 0 || f > 2 {
			badTemp = true
		} else {
			temp = &f
		}
	}
	return ServiceConfig{
		Provider:        env("PROVIDER"),
		BaseURL:         env("BASE_URL"),
		APIKey:          env("API_KEY"),
		Model:           env("MODEL"),
		MaxRetries:      num("MAX_RETRIES", 2),
		MaxTokens:       num("MAX_TOKENS", 0),
		Temperature:     temp,
		badTemperature:  badTemp,
		GatewayProvider: strings.TrimSpace(env("GATEWAY_PROVIDER")),
		ReasoningEffort: strings.TrimSpace(env("REASONING_EFFORT")),
		CacheMode:       strings.TrimSpace(env("CACHE_MODE")),
		CacheTTL:        strings.TrimSpace(env("CACHE_TTL")),
		ReasoningFormat: strings.TrimSpace(env("REASONING_FORMAT")),
		RoutingFormat:   strings.TrimSpace(env("ROUTING_FORMAT")),
	}
}

func (c ServiceConfig) effectiveMaxTokens(fallback int) int {
	if c.MaxTokens > 0 {
		return c.MaxTokens
	}
	return fallback
}

func (c ServiceConfig) check(role, protocol string) (string, error) {
	if c.Provider != protocol {
		return "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_PROVIDER %q chưa được hỗ trợ (có: %s)", role, c.Provider, protocol))
	}
	if c.Model == "" || c.APIKey == "" || c.BaseURL == "" {
		return "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_PROVIDER %s cần EAIS_%s_MODEL, EAIS_%s_API_KEY và EAIS_%s_BASE_URL", role, protocol, role, role, role))
	}
	if !secureEndpoint(c.BaseURL) {
		return "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_BASE_URL %q: khoá chỉ được gửi qua https, hoặc http tới loopback", role, EndpointForLog(c.BaseURL)))
	}
	if c.MaxRetries < 0 || c.MaxRetries > MaxRetriesLimit {
		return "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_MAX_RETRIES phải là số trong [0, %d]", role, MaxRetriesLimit))
	}
	if c.MaxTokens < 0 {
		return "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_MAX_TOKENS phải là số nguyên dương", role))
	}
	if c.badTemperature {
		return "", contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_TEMPERATURE phải là số trong [0, 2]", role))
	}
	return strings.TrimRight(c.BaseURL, "/"), nil
}

type keyRing struct {
	keys []string
	n    atomic.Uint32
}

func (k *keyRing) next() string { return k.keys[(k.n.Add(1)-1)%uint32(len(k.keys))] }

func (c ServiceConfig) ring(role string) (*keyRing, error) {
	r := &keyRing{}
	for _, k := range strings.Split(c.APIKey, ",") {
		if k = strings.TrimSpace(k); k == "" {
			return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("EAIS_%s_API_KEY: có khoá rỗng (nhiều khoá thì cách nhau đúng một dấu phẩy)", role))
		}
		r.keys = append(r.keys, k)
	}
	return r, nil
}
