package runtime

import (
	"context"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"golang.org/x/sync/singleflight"
)

const defaultSQLPackCacheTTL = 15 * time.Second

type sqlPackBundle struct {
	pack      nl2sql.SQLPack
	found     bool
	templates []nl2sql.SQLReportTemplate
	expiresAt time.Time
}

type sqlPackCache struct {
	mu      sync.RWMutex
	entries map[string]sqlPackBundle
	sf      singleflight.Group
	ttl     time.Duration
}

func newSQLPackCache(ttl time.Duration) *sqlPackCache {
	if ttl <= 0 {
		ttl = defaultSQLPackCacheTTL
	}
	return &sqlPackCache{
		entries: map[string]sqlPackBundle{},
		ttl:     ttl,
	}
}

func (c *sqlPackCache) load(
	ctx context.Context,
	st sqlPackReader,
	tenantID contracts.TenantID,
	ws contracts.WorkspaceID,
	now time.Time,
) (nl2sql.SQLPack, bool, []nl2sql.SQLReportTemplate, error) {
	if c == nil {
		return fetchSQLPackBundle(ctx, st, tenantID, ws)
	}
	key := nl2sql.ScopeKey(string(tenantID), string(ws))
	c.mu.RLock()
	if ent, ok := c.entries[key]; ok && now.Before(ent.expiresAt) {
		c.mu.RUnlock()
		return ent.pack, ent.found, ent.templates, nil
	}
	c.mu.RUnlock()

	v, err, _ := c.sf.Do(key, func() (any, error) {
		c.mu.RLock()
		if ent, ok := c.entries[key]; ok && now.Before(ent.expiresAt) {
			c.mu.RUnlock()
			return ent, nil
		}
		c.mu.RUnlock()

		pack, found, tpls, err := fetchSQLPackBundle(ctx, st, tenantID, ws)
		if err != nil {
			return sqlPackBundle{}, err
		}
		ent := sqlPackBundle{
			pack:      pack,
			found:     found,
			templates: tpls,
			expiresAt: now.Add(c.ttl),
		}
		c.mu.Lock()
		c.entries[key] = ent
		c.mu.Unlock()
		return ent, nil
	})
	if err != nil {
		return nl2sql.SQLPack{}, false, nil, err
	}
	ent := v.(sqlPackBundle)
	return ent.pack, ent.found, ent.templates, nil
}

func fetchSQLPackBundle(
	ctx context.Context,
	st sqlPackReader,
	tenantID contracts.TenantID,
	ws contracts.WorkspaceID,
) (nl2sql.SQLPack, bool, []nl2sql.SQLReportTemplate, error) {
	pack, ok, err := st.GetSQLPack(ctx, tenantID, ws)
	if err != nil || !ok {
		return nl2sql.SQLPack{}, false, nil, err
	}
	stored, err := st.ListSQLTemplates(ctx, tenantID, ws)
	if err != nil {
		return nl2sql.SQLPack{}, false, nil, err
	}
	merged := make([]nl2sql.SQLReportTemplate, 0, len(stored)+len(pack.SQLTemplates))
	merged = append(merged, stored...)
	merged = append(merged, pack.SQLTemplates...)
	return pack, true, merged, nil
}

func (c *sqlPackCache) invalidateTenant(tenantID string) {
	if c == nil {
		return
	}
	prefix := tenantID + "::"
	c.mu.Lock()
	for k := range c.entries {
		if len(k) >= len(prefix) && k[:len(prefix)] == prefix {
			delete(c.entries, k)
		}
	}
	c.mu.Unlock()
}

func (c *sqlPackCache) invalidateScope(scope string) {
	if c == nil {
		return
	}
	c.mu.Lock()
	delete(c.entries, scope)
	c.mu.Unlock()
}
