package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

const defaultAnswerCacheTTL = 5 * time.Minute

type cachedAnswerEntry struct {
	tenant    contracts.TenantID
	resp      contracts.AskResponse
	expiresAt time.Time
}

type verifiedAnswerCache struct {
	mu      sync.RWMutex
	maxSize int
	entries map[string]cachedAnswerEntry
}

func newVerifiedAnswerCache(maxSize int) *verifiedAnswerCache {
	if maxSize <= 0 {
		maxSize = 1024
	}
	return &verifiedAnswerCache{
		maxSize: maxSize,
		entries: make(map[string]cachedAnswerEntry, 64),
	}
}

func answerCacheKey(pr contracts.Principal, dataVersion, packVersion, configHash, question string) string {
	return answerCacheKeyForAgent(pr, "", dataVersion, packVersion, configHash, question)
}

func answerCacheKeyForAgent(pr contracts.Principal, agentID, dataVersion, packVersion, configHash, question string) string {
	return answerCacheKeyForAgentConfig(pr, agentID, "", dataVersion, packVersion, configHash, question)
}

func answerCacheKeyForAgentConfig(pr contracts.Principal, agentID, agentConfigHash, dataVersion, packVersion, configHash, question string) string {
	sortedRoles := slices.Clone(pr.Roles)
	slices.Sort(sortedRoles)
	attrPairs := make([]string, 0, len(pr.Attributes))
	for k, v := range pr.Attributes {
		attrPairs = append(attrPairs, k+"="+v)
	}
	slices.Sort(attrPairs)
	var scopePart string
	if pr.IsDelegated() && pr.ActedBy != nil {
		sc := slices.Clone(pr.ActedBy.Scopes)
		slices.Sort(sc)
		scopePart = "delegated:" + strings.Join(sc, ",")
	}
	normQ := strings.ToLower(strings.Join(strings.Fields(strings.TrimSpace(question)), " "))
	raw := string(pr.TenantID) + "\x00" + string(pr.WorkspaceID) + "\x00" + strings.ToLower(strings.TrimSpace(agentID)) + "\x00" + agentConfigHash + "\x00" + dataVersion + "\x00" + packVersion + "\x00" + configHash + "\x00" + strings.Join(sortedRoles, ",") + "\x00" + strings.Join(attrPairs, ",") + "\x00" + scopePart + "\x00" + normQ
	sum := sha256.Sum256([]byte(raw))
	return hex.EncodeToString(sum[:])
}

func (c *verifiedAnswerCache) Get(key string, now time.Time) (contracts.AskResponse, bool) {
	if c == nil || key == "" {
		return contracts.AskResponse{}, false
	}
	c.mu.RLock()
	entry, ok := c.entries[key]
	c.mu.RUnlock()
	if !ok || now.After(entry.expiresAt) {
		if ok {
			c.mu.Lock()
			delete(c.entries, key)
			c.mu.Unlock()
		}
		return contracts.AskResponse{}, false
	}
	return entry.resp, true
}

func (c *verifiedAnswerCache) Put(tenant contracts.TenantID, key string, resp contracts.AskResponse, ttl time.Duration, now time.Time) {
	if c == nil || key == "" || ttl <= 0 {
		return
	}
	if resp.Outcome != contracts.OutcomeResolved || !resp.Verdict.Pass || len(resp.Verdict.Violations) > 0 {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if len(c.entries) >= c.maxSize {
		for k, v := range c.entries {
			if now.After(v.expiresAt) {
				delete(c.entries, k)
			}
		}
		if len(c.entries) >= c.maxSize {
			clear(c.entries)
		}
	}
	c.entries[key] = cachedAnswerEntry{
		tenant:    tenant,
		resp:      resp,
		expiresAt: now.Add(ttl),
	}
}

func (c *verifiedAnswerCache) InvalidateTenant(tenant contracts.TenantID) {
	if c == nil || tenant == "" {
		return
	}
	c.mu.Lock()
	for k, v := range c.entries {
		if v.tenant == tenant {
			delete(c.entries, k)
		}
	}
	c.mu.Unlock()
}
