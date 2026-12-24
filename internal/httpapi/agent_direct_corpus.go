package httpapi

import (
	"context"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/execution/pipeline"
)

type cachedDirectCorpusEntry struct {
	evidence  []contracts.Evidence
	eligible  bool
	expiresAt time.Time
}

type directCorpusFlight struct {
	done     chan struct{}
	evidence []contracts.Evidence
}

var (
	directCorpusCacheMu   sync.RWMutex
	directCorpusCache     = map[string]cachedDirectCorpusEntry{}
	directCorpusFlightsMu sync.Mutex
	directCorpusFlights   = map[string]*directCorpusFlight{}
)

func invalidateDirectCorpusCacheForTenant(tenantID contracts.TenantID) {
	prefix := string(tenantID) + "|"
	directCorpusCacheMu.Lock()
	for k := range directCorpusCache {
		if strings.HasPrefix(k, prefix) {
			delete(directCorpusCache, k)
		}
	}
	directCorpusCacheMu.Unlock()
}

func (s *server) buildBotDirectCorpus(ctx context.Context, pr contracts.Principal) []contracts.Evidence {
	dl, okL := any(s.st).(documentLister)
	ins, okI := any(s.st).(documentInspectorStore)
	if !okL || !okI {
		return nil
	}
	wsFilter := strings.TrimSpace(string(pr.WorkspaceID))
	agentFilter := documents.AgentIDFrom(ctx)
	if wsFilter == "" && agentFilter == "" {
		return nil
	}
	tctx := contracts.WithTenant(ctx, pr.TenantID)
	full := s.fullAccess(pr)
	var dv string
	if a, okA := s.appFor(pr); okA {
		dv, _ = a.LoadedVersion(ctx, pr.TenantID)
	}
	cacheKey := ""
	if dv != "" {
		cacheKey = string(pr.TenantID) + "|" + wsFilter + "|" + agentFilter + "|" + principalCatalogACLKey(pr, full) + "|" + dv
		now := time.Now()
		directCorpusCacheMu.RLock()
		if ent, ok := directCorpusCache[cacheKey]; ok && now.Before(ent.expiresAt) {
			directCorpusCacheMu.RUnlock()
			if !ent.eligible {
				return nil
			}
			return ent.evidence
		}
		directCorpusCacheMu.RUnlock()

		directCorpusFlightsMu.Lock()
		if flight, inflight := directCorpusFlights[cacheKey]; inflight {
			directCorpusFlightsMu.Unlock()
			select {
			case <-flight.done:
				return flight.evidence
			case <-ctx.Done():
				return nil
			}
		}
		flight := &directCorpusFlight{done: make(chan struct{})}
		directCorpusFlights[cacheKey] = flight
		directCorpusFlightsMu.Unlock()
		defer func() {
			directCorpusFlightsMu.Lock()
			delete(directCorpusFlights, cacheKey)
			directCorpusFlightsMu.Unlock()
			close(flight.done)
		}()
		defer func() {
			if len(flight.evidence) == 0 {
				directCorpusCacheMu.RLock()
				if ent, ok := directCorpusCache[cacheKey]; ok && ent.eligible {
					flight.evidence = ent.evidence
				}
				directCorpusCacheMu.RUnlock()
			}
		}()
	}

	docs, err := dl.ListDocuments(tctx)
	if err != nil || len(docs) == 0 {
		return nil
	}
	type docEntry struct {
		id    string
		title string
		body  string
	}
	matched := make([]docEntry, 0, len(docs))
	for _, d := range docs {
		if st := strings.ToLower(strings.TrimSpace(d.Status)); st != "" && st != "active" {
			continue
		}
		if !canReadDocumentACL(pr, d.ACL, full) {
			continue
		}
		item := enrichDocumentItem(d)
		if !full && !s.canAccessDocumentWorkspace(ctx, pr, item.WorkspaceID) {
			continue
		}
		if !docMatchesScope(item, wsFilter, agentFilter) {
			continue
		}
		fullDoc, found, gerr := ins.GetDocument(tctx, d.ID)
		if gerr != nil || !found {
			continue
		}
		body := strings.TrimSpace(strings.ReplaceAll(fullDoc.Body, "\r\n", "\n"))
		if body == "" {
			continue
		}
		title := strings.TrimSpace(fullDoc.Title)
		if title == "" {
			title = d.ID
		}
		matched = append(matched, docEntry{id: d.ID, title: title, body: body})
	}

	var ev []contracts.Evidence
	eligible := len(matched) > 0
	if eligible {
		sort.Slice(matched, func(i, j int) bool {
			return matched[i].id < matched[j].id
		})
		ev = make([]contracts.Evidence, 0, len(matched))
		usedBytes := 0
		for _, m := range matched {
			body := m.body
			if usedBytes+len(body) > pipeline.DirectCorpusMaxBytes {
				rem := pipeline.DirectCorpusMaxBytes - usedBytes
				if rem <= 0 {
					break
				}
				body = truncateUTF8Bytes(body, rem)
				if body == "" {
					break
				}
			}
			usedBytes += len(body)
			ev = append(ev, contracts.Evidence{
				ID:         "doc:" + m.id,
				Source:     contracts.SourceRef{SourceType: "document", SourceID: m.id, Name: m.title},
				Text:       body,
				Confidence: 1.0,
			})
			if usedBytes >= pipeline.DirectCorpusMaxBytes {
				break
			}
		}
		eligible = len(ev) > 0
	}
	if cacheKey != "" {
		directCorpusCacheMu.Lock()
		if len(directCorpusCache) >= 256 {
			now := time.Now()
			for k, v := range directCorpusCache {
				if now.After(v.expiresAt) {
					delete(directCorpusCache, k)
				}
			}
		}
		directCorpusCache[cacheKey] = cachedDirectCorpusEntry{
			evidence:  ev,
			eligible:  eligible,
			expiresAt: time.Now().Add(5 * time.Minute),
		}
		directCorpusCacheMu.Unlock()
	}
	if !eligible {
		return nil
	}
	return ev
}

func truncateUTF8Bytes(s string, maxBytes int) string {
	if maxBytes <= 0 {
		return ""
	}
	if len(s) <= maxBytes {
		return s
	}
	cut := maxBytes
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return strings.TrimSpace(s[:cut])
}
