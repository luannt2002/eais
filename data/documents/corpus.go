package documents

import (
	"context"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func KeepPublished(docs, prev []Document) {
	byID := make(map[string]Document, len(prev))
	for _, d := range prev {
		if d.Status == "" || d.Status == StatusApproved {
			if cur, ok := byID[d.ID]; !ok || d.Version > cur.Version {
				byID[d.ID] = d
			}
		}
	}
	for i := range docs {
		if docs[i].Hold == "" {
			continue
		}
		if old, ok := byID[docs[i].ID]; ok {
			docs[i].Title = old.Title
			docs[i].Body = old.Body
			docs[i].Version = old.Version
			docs[i].Status = old.Status
			docs[i].EffectiveFrom = old.EffectiveFrom
			docs[i].EffectiveTo = old.EffectiveTo
		}
	}
}

type CorpusIndex struct {
	tenant string
	docs   []Document
	Now    func() time.Time
}

func NewCorpusIndex(tenant string, docs []Document) *CorpusIndex {
	filtered := make([]Document, 0, len(docs))
	for _, d := range docs {
		if d.Tenant != tenant {
			continue
		}
		filtered = append(filtered, d)
	}
	sort.Slice(filtered, func(i, j int) bool {
		if filtered[i].ID != filtered[j].ID {
			return filtered[i].ID < filtered[j].ID
		}
		return filtered[i].Version > filtered[j].Version
	})
	return &CorpusIndex{tenant: tenant, docs: filtered}
}

func (ix *CorpusIndex) Retrieve(ctx context.Context, pr contracts.Principal, _ string, _ int) ([]contracts.Evidence, error) {
	if string(pr.TenantID) != ix.tenant {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không khớp tenant của chỉ mục tài liệu")
	}
	today := time.Now().Format(dateLayout)
	if ix.Now != nil {
		today = ix.Now().Format(dateLayout)
	}
	if q, ok := contracts.KnowledgeQueryFrom(ctx); ok && !q.AsOf.IsZero() {
		today = q.AsOf.Format(dateLayout)
	}
	agentFilter := AgentIDFrom(ctx)
	wsFilter := strings.TrimSpace(string(pr.WorkspaceID))

	seenIDs := make(map[string]bool, len(ix.docs))
	out := make([]contracts.Evidence, 0, len(ix.docs))
	for _, d := range ix.docs {
		if seenIDs[d.ID] {
			continue
		}
		if !isServable(d, today) || !isVisible(d, pr, wsFilter, agentFilter) {
			continue
		}
		body := strings.TrimSpace(strings.ReplaceAll(d.Body, "\r\n", "\n"))
		if body == "" {
			continue
		}
		seenIDs[d.ID] = true
		title := strings.TrimSpace(d.Title)
		if title == "" {
			title = d.ID
		}
		out = append(out, contracts.Evidence{
			ID:         "doc:" + d.ID,
			Kind:       contracts.EvidencePassage,
			Source:     contracts.SourceRef{SourceType: "document", SourceID: d.ID, DocumentID: d.ID, DocumentVersion: d.Version, Name: title},
			Text:       body,
			Confidence: 1.0,
		})
	}
	return out, nil
}

func isServable(d Document, today string) bool {
	st := strings.ToLower(strings.TrimSpace(d.Status))
	if st != "" && st != StatusApproved && st != "active" {
		return false
	}
	if d.EffectiveFrom != "" && today < d.EffectiveFrom {
		return false
	}
	if d.EffectiveTo != "" && today >= d.EffectiveTo {
		return false
	}
	return true
}

func isVisible(d Document, pr contracts.Principal, wsFilter, agentFilter string) bool {
	if len(d.ACL) > 0 {
		allowed := false
		for _, a := range d.ACL {
			if a == "*" || slices.Contains(pr.Roles, a) {
				allowed = true
				break
			}
		}
		if !allowed {
			return false
		}
	}
	var docWS, docAgent string
	for _, sc := range d.Scope {
		if ws, ok := strings.CutPrefix(sc, WorkspaceScopePrefix); ok {
			docWS = strings.TrimSpace(ws)
		} else if ag, ok := strings.CutPrefix(sc, BotScopePrefix); ok {
			docAgent = strings.TrimSpace(ag)
		}
	}
	if wsFilter != "" && docWS != "" && docWS != wsFilter {
		return false
	}
	if agentFilter != "" && docAgent != "" && docAgent != agentFilter {
		return false
	}
	return true
}
