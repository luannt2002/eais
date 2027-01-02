package documents

import (
	"context"
	"math"
	"sort"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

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
		if filtered[i].EffectiveFrom != filtered[j].EffectiveFrom {
			return filtered[i].EffectiveFrom > filtered[j].EffectiveFrom
		}
		return filtered[i].Version > filtered[j].Version
	})
	return &CorpusIndex{tenant: tenant, docs: filtered}
}

type visibleDoc struct {
	doc        Document
	title      string
	body       string
	titleFreq  map[string]int
	bodyFreq   map[string]int
	bodyLength int
	conflicts  []Document
	inactive   []Document
}

func (ix *CorpusIndex) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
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

	activeByID := make(map[string][]Document, len(ix.docs))
	inactiveByID := make(map[string][]Document)
	orderIDs := make([]string, 0, len(ix.docs))
	seenOrder := make(map[string]bool, len(ix.docs))
	for _, d := range ix.docs {
		if !isVisible(d, pr, wsFilter, agentFilter) {
			continue
		}
		body := strings.TrimSpace(strings.ReplaceAll(d.Body, "\r\n", "\n"))
		if body == "" {
			continue
		}
		d.Body = body
		if !seenOrder[d.ID] {
			seenOrder[d.ID] = true
			orderIDs = append(orderIDs, d.ID)
		}
		if isServable(d, today) {
			activeByID[d.ID] = append(activeByID[d.ID], d)
		} else if d.Hold != "" {
			inactiveByID[d.ID] = append(inactiveByID[d.ID], d)
		}
	}
	visible := make([]visibleDoc, 0, len(orderIDs))
	heldOnly := make([]visibleDoc, 0)
	for _, id := range orderIDs {
		if vers := activeByID[id]; len(vers) > 0 {
			d := vers[0]
			title := strings.TrimSpace(d.Title)
			if title == "" {
				title = d.ID
			}
			vd := visibleDoc{doc: d, title: title, body: d.Body}
			if sameStart := sameEffectiveFromGroup(vers); len(sameStart) > 1 {
				vd.conflicts = sameStart
			}
			visible = append(visible, vd)
		} else if held := inactiveByID[id]; len(held) > 0 {
			d := held[0]
			title := strings.TrimSpace(d.Title)
			if title == "" {
				title = d.ID
			}
			heldOnly = append(heldOnly, visibleDoc{doc: d, title: title, body: d.Body, inactive: held})
		}
	}
	if len(visible) == 0 && len(heldOnly) == 0 {
		return nil, nil
	}

	qTerms := uniqueCorpusTerms(query)
	if len(qTerms) == 0 {
		limit := len(visible)
		if k > 0 && k < limit {
			limit = k
		}
		out := make([]contracts.Evidence, 0, limit)
		for _, vd := range visible[:limit] {
			out = append(out, buildDocEvidence(vd, 1.0))
		}
		return out, nil
	}

	candidates := append(visible, heldOnly...)
	scored := scoreCandidates(candidates, qTerms)
	if len(scored) == 0 {
		return nil, nil
	}
	if len(scored[0].vd.conflicts) > 1 {
		return nil, buildVersionNotice(contracts.NoticeVersionConflict, scored[0].vd, scored[0].vd.conflicts)
	}
	if len(scored[0].vd.inactive) > 0 {
		return nil, buildVersionNotice(contracts.NoticeNoEffectiveVersion, scored[0].vd, scored[0].vd.inactive)
	}
	maxScore := scored[0].score
	out := make([]contracts.Evidence, 0, len(scored))
	for _, sc := range scored {
		if len(sc.vd.conflicts) > 1 || len(sc.vd.inactive) > 0 {
			continue
		}
		cov := float64(sc.matched) / float64(len(qTerms))
		rel := sc.score / maxScore
		conf := math.Min(1.0, math.Max(0.1, 0.5*cov+0.5*rel))
		out = append(out, buildDocEvidence(sc.vd, conf))
		if k > 0 && len(out) >= k {
			break
		}
	}
	return out, nil
}
