package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/execution/nl2sql"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/pkg/sqlguard"
	"golang.org/x/sync/singleflight"
)

const defaultSchemaIntrospectTTL = 5 * time.Minute

type cachedSchemaEntry struct {
	snap      nl2sql.SchemaSnapshot
	expiresAt time.Time
}

type schemaIntrospectCache struct {
	mu      sync.RWMutex
	entries map[string]cachedSchemaEntry
	sf      singleflight.Group
	ttl     time.Duration
	now     func() time.Time
}

func newSchemaIntrospectCache(ttl time.Duration) *schemaIntrospectCache {
	return &schemaIntrospectCache{
		entries: map[string]cachedSchemaEntry{},
		ttl:     ttl,
		now:     time.Now,
	}
}

func (c *schemaIntrospectCache) getOrLoad(key string, load func() (nl2sql.SchemaSnapshot, error)) (nl2sql.SchemaSnapshot, error) {
	now := c.now()
	c.mu.RLock()
	if ent, ok := c.entries[key]; ok && now.Before(ent.expiresAt) {
		c.mu.RUnlock()
		return ent.snap, nil
	}
	c.mu.RUnlock()

	v, err, _ := c.sf.Do(key, func() (any, error) {
		now := c.now()
		c.mu.RLock()
		if ent, ok := c.entries[key]; ok && now.Before(ent.expiresAt) {
			c.mu.RUnlock()
			return ent.snap, nil
		}
		c.mu.RUnlock()

		snap, err := load()
		if err != nil {
			return nl2sql.SchemaSnapshot{}, err
		}
		c.mu.Lock()
		if len(c.entries) >= 256 {
			for k, ent := range c.entries {
				if !now.Before(ent.expiresAt) {
					delete(c.entries, k)
				}
			}
		}
		c.entries[key] = cachedSchemaEntry{snap: snap, expiresAt: now.Add(c.ttl)}
		c.mu.Unlock()
		return snap, nil
	})
	if err != nil {
		return nl2sql.SchemaSnapshot{}, err
	}
	return v.(nl2sql.SchemaSnapshot), nil
}

func (c *schemaIntrospectCache) reset() {
	c.mu.Lock()
	c.entries = map[string]cachedSchemaEntry{}
	c.mu.Unlock()
}

func schemaIntrospectKey(prefix, id string, allowedTables []string) string {
	norm := make([]string, 0, len(allowedTables))
	for _, t := range allowedTables {
		if s := strings.ToLower(strings.TrimSpace(t)); s != "" {
			norm = append(norm, s)
		}
	}
	slices.Sort(norm)
	return prefix + ":" + id + "|" + strings.Join(norm, ",")
}

var (
	defaultSchemaCache    = newSchemaIntrospectCache(defaultSchemaIntrospectTTL)
	introspectFromEnvFunc = pgstore.IntrospectSchemaFromEnv
	introspectFromDSNFunc = pgstore.IntrospectSchemaFromDSN
)

func ResetSchemaIntrospectCache() {
	defaultSchemaCache.reset()
}

func SQLState(err error) string {
	return pgstore.SQLState(err)
}

func IntrospectSchemaFromDSN(ctx context.Context, dsn string, allowedTables []string) (nl2sql.SchemaSnapshot, error) {
	sum := sha256.Sum256([]byte(strings.TrimSpace(dsn)))
	key := schemaIntrospectKey("dsn", hex.EncodeToString(sum[:]), allowedTables)
	return defaultSchemaCache.getOrLoad(key, func() (nl2sql.SchemaSnapshot, error) {
		return introspectFromDSNFunc(ctx, dsn, allowedTables)
	})
}

func IntrospectSchemaFromEnv(ctx context.Context, envName string, allowedTables []string) (nl2sql.SchemaSnapshot, error) {
	key := schemaIntrospectKey("env", strings.TrimSpace(envName), allowedTables)
	return defaultSchemaCache.getOrLoad(key, func() (nl2sql.SchemaSnapshot, error) {
		return introspectFromEnvFunc(ctx, envName, allowedTables)
	})
}

func TestReadOnlyDSN(ctx context.Context, dsn string) (string, string, error) {
	return pgstore.TestReadOnlyDSN(ctx, dsn)
}

func ListTablesFromDSN(ctx context.Context, dsn string) (string, string, []string, error) {
	return pgstore.ListTablesFromDSN(ctx, dsn)
}

func ExecApprovedWriteSQL(ctx context.Context, envName, rawSQL string, allowedTables []string, args ...any) (int64, error) {
	return pgstore.ExecApprovedWriteSQL(ctx, envName, rawSQL, allowedTables, args...)
}

func ExecApprovedWriteSQLFromDSN(ctx context.Context, directDSN, rawSQL string, allowedTables []string, args ...any) (int64, error) {
	return pgstore.ExecApprovedWriteSQLFromDSN(ctx, directDSN, rawSQL, allowedTables, args...)
}

func NewReadOnlySQLRunnerFromDSN(directDSN string) sqlguard.ReadOnlyRunner {
	return pgstore.ReadOnlySQLRunner{DirectDSN: directDSN}
}

func NewReadOnlySQLRunnerFromEnv(dsnEnv string) sqlguard.ReadOnlyRunner {
	return pgstore.ReadOnlySQLRunner{DSNEnv: dsnEnv}
}
