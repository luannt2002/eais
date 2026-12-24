package nl2sql

import (
	"strings"
	"sync"
	"time"
)

const maxSQLPlanCacheEntries = 512

type cachedSQLPlan struct {
	plan      SQLWorkflowPlan
	expiresAt time.Time
}

type SQLPlanCache struct {
	mu         sync.RWMutex
	ttl        time.Duration
	maxEntries int
	items      map[string]cachedSQLPlan
}

func NewSQLPlanCache(ttl time.Duration) *SQLPlanCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &SQLPlanCache{ttl: ttl, maxEntries: maxSQLPlanCacheEntries, items: make(map[string]cachedSQLPlan)}
}

func planCacheKey(scope, question string, now time.Time) string {
	day := now.In(defaultTZ).Format("2006-01-02")
	return scope + "::" + day + "::" + strings.Join(strings.Fields(strings.ToLower(question)), " ")
}

func (c *SQLPlanCache) Get(scope, question string, now time.Time) (SQLWorkflowPlan, bool) {
	if c == nil {
		return SQLWorkflowPlan{}, false
	}
	key := planCacheKey(scope, question, now)
	c.mu.RLock()
	entry, ok := c.items[key]
	c.mu.RUnlock()
	if !ok || now.After(entry.expiresAt) {
		return SQLWorkflowPlan{}, false
	}
	return entry.plan, true
}

func (c *SQLPlanCache) Set(scope, question string, plan SQLWorkflowPlan, now time.Time) {
	if c == nil || (plan.Status != "ready" && plan.Status != "executed") || strings.TrimSpace(plan.SQL) == "" {
		return
	}
	key := planCacheKey(scope, question, now)
	c.mu.Lock()
	if capLimit := c.maxEntries; capLimit > 0 && len(c.items) >= capLimit {
		if _, exists := c.items[key]; !exists {
			c.evictOneLocked(now)
		}
	}
	c.items[key] = cachedSQLPlan{plan: plan, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()
}

func (c *SQLPlanCache) evictOneLocked(now time.Time) {
	var oldestKey string
	var oldestExp time.Time
	for k, v := range c.items {
		if now.After(v.expiresAt) {
			delete(c.items, k)
			return
		}
		if oldestKey == "" || v.expiresAt.Before(oldestExp) {
			oldestKey = k
			oldestExp = v.expiresAt
		}
	}
	if oldestKey != "" {
		delete(c.items, oldestKey)
	}
}

func (c *SQLPlanCache) InvalidateScope(scope string) {
	if c == nil {
		return
	}
	prefix := strings.TrimSpace(scope) + "::"
	c.mu.Lock()
	for k := range c.items {
		if strings.HasPrefix(k, prefix) {
			delete(c.items, k)
		}
	}
	c.mu.Unlock()
}

func (c *SQLPlanCache) InvalidateTenant(tenant string) {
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
