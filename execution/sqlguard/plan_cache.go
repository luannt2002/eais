package sqlguard

import (
	"strings"
	"sync"
	"time"
)

type cachedSQLPlan struct {
	plan      SQLWorkflowPlan
	expiresAt time.Time
}

type SQLPlanCache struct {
	mu    sync.RWMutex
	ttl   time.Duration
	items map[string]cachedSQLPlan
}

func NewSQLPlanCache(ttl time.Duration) *SQLPlanCache {
	if ttl <= 0 {
		ttl = 5 * time.Minute
	}
	return &SQLPlanCache{ttl: ttl, items: make(map[string]cachedSQLPlan)}
}

func (c *SQLPlanCache) Get(scope, question string, now time.Time) (SQLWorkflowPlan, bool) {
	if c == nil {
		return SQLWorkflowPlan{}, false
	}
	key := scope + "::" + strings.Join(strings.Fields(strings.ToLower(question)), " ")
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
	key := scope + "::" + strings.Join(strings.Fields(strings.ToLower(question)), " ")
	c.mu.Lock()
	c.items[key] = cachedSQLPlan{plan: plan, expiresAt: now.Add(c.ttl)}
	c.mu.Unlock()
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
