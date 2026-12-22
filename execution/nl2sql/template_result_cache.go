package nl2sql

import (
	"crypto/sha256"
	"encoding/hex"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	DefaultTemplateResultTTL = 60 * time.Second
	maxTemplateResultEntries = 2048
)

type TemplateResultKey struct {
	TenantID    string
	WorkspaceID string
	RowScope    map[string]string
	TemplateID  string
	Params      map[string]string
}

type cachedTemplateResult struct {
	answer    string
	expiresAt time.Time
}

type TemplateResultCache struct {
	mu    sync.RWMutex
	ttl   time.Duration
	items map[string]cachedTemplateResult
}

func NewTemplateResultCache(ttl time.Duration) *TemplateResultCache {
	if ttl <= 0 {
		ttl = DefaultTemplateResultTTL
	}
	return &TemplateResultCache{
		ttl:   ttl,
		items: make(map[string]cachedTemplateResult),
	}
}

func HashRowScope(rowScope map[string]string) string {
	return hashCanonicalMap(rowScope, false)
}

func NormalizeTemplateParams(params map[string]string) string {
	return hashCanonicalMap(params, true)
}

func hashCanonicalMap(m map[string]string, normalizeVal bool) string {
	if len(m) == 0 {
		sum := sha256.Sum256(nil)
		return hex.EncodeToString(sum[:])
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		nk := strings.ToLower(strings.TrimSpace(k))
		v := strings.TrimSpace(m[k])
		if normalizeVal {
			v = strings.Join(strings.Fields(strings.ToLower(v)), " ")
		}
		b.WriteString(strconv.Itoa(len(nk)))
		b.WriteByte(':')
		b.WriteString(nk)
		b.WriteByte('=')
		b.WriteString(strconv.Itoa(len(v)))
		b.WriteByte(':')
		b.WriteString(v)
		b.WriteByte(';')
	}
	sum := sha256.Sum256([]byte(b.String()))
	return hex.EncodeToString(sum[:])
}

func buildTemplateResultCacheKey(k TemplateResultKey) (string, bool) {
	tenant := strings.TrimSpace(k.TenantID)
	tplID := strings.TrimSpace(k.TemplateID)
	if tenant == "" || tplID == "" {
		return "", false
	}
	scope := ScopeKey(tenant, k.WorkspaceID)
	rowHash := HashRowScope(k.RowScope)
	paramHash := NormalizeTemplateParams(k.Params)
	return scope + "::" + rowHash + "::" + tplID + "::" + paramHash, true
}

func (c *TemplateResultCache) Get(key TemplateResultKey, now time.Time) (string, bool) {
	if c == nil {
		return "", false
	}
	rawKey, ok := buildTemplateResultCacheKey(key)
	if !ok {
		return "", false
	}
	c.mu.RLock()
	entry, found := c.items[rawKey]
	c.mu.RUnlock()
	if !found || now.After(entry.expiresAt) {
		return "", false
	}
	return entry.answer, true
}

func (c *TemplateResultCache) Set(key TemplateResultKey, answer string, now time.Time) {
	if c == nil || strings.TrimSpace(answer) == "" {
		return
	}
	rawKey, ok := buildTemplateResultCacheKey(key)
	if !ok {
		return
	}
	c.mu.Lock()
	if len(c.items) >= maxTemplateResultEntries {
		for k, v := range c.items {
			if now.After(v.expiresAt) {
				delete(c.items, k)
			}
		}
		if len(c.items) >= maxTemplateResultEntries {
			clear(c.items)
		}
	}
	c.items[rawKey] = cachedTemplateResult{
		answer:    answer,
		expiresAt: now.Add(c.ttl),
	}
	c.mu.Unlock()
}

func (c *TemplateResultCache) InvalidateScope(scope string) {
	if c == nil {
		return
	}
	prefix := strings.TrimSpace(scope) + "::"
	if prefix == "::" {
		return
	}
	c.mu.Lock()
	for k := range c.items {
		if strings.HasPrefix(k, prefix) {
			delete(c.items, k)
		}
	}
	c.mu.Unlock()
}

func (c *TemplateResultCache) InvalidateTenant(tenant string) {
	if c == nil {
		return
	}
	t := strings.TrimSpace(tenant)
	if t == "" {
		return
	}
	prefix := t + ":"
	c.mu.Lock()
	for k := range c.items {
		if strings.HasPrefix(k, prefix) {
			delete(c.items, k)
		}
	}
	c.mu.Unlock()
}
