package models

import (
	"os"
	"strings"
	"sync"
)

const (
	CacheModePrefix   = "prefix"
	CacheModeExplicit = "explicit"

	ReasoningFormatStandard = "standard"
	ReasoningFormatNested   = "nested"

	RoutingFormatRaw       = "raw"
	RoutingFormatOrderList = "order_list"
)

type ProviderProfile struct {
	CacheMode       string
	CacheTTL        string
	ReasoningFormat string
	RoutingFormat   string
}

type ProfileOverrides struct {
	CacheMode       string
	CacheTTL        string
	ReasoningFormat string
	RoutingFormat   string
}

type providerAdapterRule struct {
	hostContains string
	profile      ProviderProfile
}

var (
	providerRegistryMu sync.RWMutex
	providerRegistry   = []providerAdapterRule{
		{
			hostContains: "openrouter.ai",
			profile: ProviderProfile{
				CacheMode:       CacheModeExplicit,
				ReasoningFormat: ReasoningFormatNested,
				RoutingFormat:   RoutingFormatOrderList,
			},
		},
	}
)

func RegisterProviderAdapter(hostContains string, profile ProviderProfile) {
	needle := strings.ToLower(strings.TrimSpace(hostContains))
	if needle == "" {
		return
	}
	providerRegistryMu.Lock()
	defer providerRegistryMu.Unlock()
	for i := range providerRegistry {
		if providerRegistry[i].hostContains == needle {
			providerRegistry[i].profile = profile
			return
		}
	}
	providerRegistry = append(providerRegistry, providerAdapterRule{
		hostContains: needle,
		profile:      profile,
	})
}

func defaultProfileForHost(baseURL string) ProviderProfile {
	bu := strings.ToLower(strings.TrimSpace(baseURL))
	out := ProviderProfile{
		CacheMode:       CacheModePrefix,
		ReasoningFormat: ReasoningFormatStandard,
		RoutingFormat:   RoutingFormatRaw,
	}
	providerRegistryMu.RLock()
	for _, rule := range providerRegistry {
		if rule.hostContains != "" && strings.Contains(bu, rule.hostContains) {
			if rule.profile.CacheMode != "" {
				out.CacheMode = rule.profile.CacheMode
			}
			if rule.profile.CacheTTL != "" {
				out.CacheTTL = rule.profile.CacheTTL
			}
			if rule.profile.ReasoningFormat != "" {
				out.ReasoningFormat = rule.profile.ReasoningFormat
			}
			if rule.profile.RoutingFormat != "" {
				out.RoutingFormat = rule.profile.RoutingFormat
			}
			break
		}
	}
	providerRegistryMu.RUnlock()
	return out
}

func ResolveProviderProfile(baseURL string, ov ProfileOverrides) ProviderProfile {
	p := defaultProfileForHost(baseURL)

	if envMode := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_PROMPT_CACHE_BREAKPOINT"))); envMode != "" {
		p.CacheMode = normalizeCacheMode(envMode)
	}
	if envTTL := strings.TrimSpace(os.Getenv("EAIS_PROMPT_CACHE_TTL")); envTTL != "" {
		p.CacheTTL = envTTL
	}
	if envRF := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_REASONING_FORMAT"))); envRF != "" {
		p.ReasoningFormat = envRF
	}

	if m := strings.ToLower(strings.TrimSpace(ov.CacheMode)); m != "" {
		p.CacheMode = normalizeCacheMode(m)
	}
	if ttl := strings.TrimSpace(ov.CacheTTL); ttl != "" {
		p.CacheTTL = ttl
	}
	if rf := strings.ToLower(strings.TrimSpace(ov.ReasoningFormat)); rf != "" {
		p.ReasoningFormat = rf
	}
	if rtf := strings.ToLower(strings.TrimSpace(ov.RoutingFormat)); rtf != "" {
		p.RoutingFormat = rtf
	}
	return p
}

func normalizeCacheMode(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case CacheModeExplicit, "ephemeral", "on", "true":
		return CacheModeExplicit
	default:
		return CacheModePrefix
	}
}
