package documents

import (
	"context"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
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

var corpusStopwords = map[string]struct{}{
	"va": {}, "la": {}, "cua": {}, "cho": {}, "thi": {}, "co": {}, "khong": {},
	"cac": {}, "nhung": {}, "trong": {}, "khi": {}, "voi": {}, "vao": {}, "hay": {},
	"hoac": {}, "duoc": {}, "theo": {}, "tai": {}, "den": {}, "tu": {}, "ai": {},
	"gi": {}, "nao": {}, "the": {}, "and": {}, "for": {}, "with": {}, "from": {},
	"that": {}, "this": {}, "are": {}, "was": {}, "were": {}, "have": {}, "has": {},
}

func tokenizeCorpus(s string) []string {
	folded := strings.ToLower(normalization.Fold(s))
	var out []string
	var cur strings.Builder
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		tok := cur.String()
		cur.Reset()
		if len(tok) < 2 {
			return
		}
		if _, stop := corpusStopwords[tok]; stop {
			return
		}
		out = append(out, tok)
	}
	for _, r := range folded {
		if unicode.IsLetter(r) || unicode.IsDigit(r) {
			cur.WriteRune(r)
		} else {
			flush()
		}
	}
	flush()
	return out
}

type visibleDoc struct {
	doc        Document
	title      string
	body       string
	titleFreq  map[string]int
	bodyFreq   map[string]int
	bodyLength int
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

	seenIDs := make(map[string]bool, len(ix.docs))
	visible := make([]visibleDoc, 0, len(ix.docs))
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
		visible = append(visible, visibleDoc{doc: d, title: title, body: body})
	}
	if len(visible) == 0 {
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

	df := make(map[string]int, len(qTerms))
	totalLen := 0
	for i := range visible {
		tToks := tokenizeCorpus(visible[i].title)
		bToks := tokenizeCorpus(visible[i].body)
		visible[i].titleFreq = countTerms(tToks)
		visible[i].bodyFreq = countTerms(bToks)
		visible[i].bodyLength = len(bToks) + len(tToks)
		totalLen += visible[i].bodyLength
		for _, qt := range qTerms {
			if visible[i].titleFreq[qt] > 0 || visible[i].bodyFreq[qt] > 0 {
				df[qt]++
			}
		}
	}
	avgLen := float64(totalLen) / float64(len(visible))
	if avgLen < 1 {
		avgLen = 1
	}

	type scoredDoc struct {
		vd      visibleDoc
		score   float64
		matched int
	}
	nDocs := float64(len(visible))
	minMatches := 1
	if len(qTerms) >= 3 {
		minMatches = 2
	}
	scored := make([]scoredDoc, 0, len(visible))
	maxScore := 0.0
	for _, vd := range visible {
		score := 0.0
		matched := 0
		docLen := float64(vd.bodyLength)
		for _, qt := range qTerms {
			tf := float64(vd.bodyFreq[qt]) + 2.5*float64(vd.titleFreq[qt])
			if tf <= 0 {
				continue
			}
			matched++
			idf := math.Log(1.0 + (nDocs-float64(df[qt])+0.5)/(float64(df[qt])+0.5))
			const k1, b = 1.2, 0.75
			score += idf * ((tf * (k1 + 1.0)) / (tf + k1*(1.0-b+b*(docLen/avgLen))))
		}
		if matched < minMatches || score <= 0 {
			continue
		}
		if score > maxScore {
			maxScore = score
		}
		scored = append(scored, scoredDoc{vd: vd, score: score, matched: matched})
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].vd.doc.ID < scored[j].vd.doc.ID
	})
	if k > 0 && len(scored) > k {
		scored = scored[:k]
	}
	out := make([]contracts.Evidence, 0, len(scored))
	for _, sc := range scored {
		cov := float64(sc.matched) / float64(len(qTerms))
		rel := sc.score / maxScore
		conf := math.Min(1.0, math.Max(0.1, 0.5*cov+0.5*rel))
		out = append(out, buildDocEvidence(sc.vd, conf))
	}
	return out, nil
}

func uniqueCorpusTerms(query string) []string {
	toks := tokenizeCorpus(query)
	seen := make(map[string]struct{}, len(toks))
	out := make([]string, 0, len(toks))
	for _, t := range toks {
		if _, ok := seen[t]; !ok {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

func countTerms(toks []string) map[string]int {
	m := make(map[string]int, len(toks))
	for _, t := range toks {
		m[t]++
	}
	return m
}

func buildDocEvidence(vd visibleDoc, conf float64) contracts.Evidence {
	return contracts.Evidence{
		ID:         "doc:" + vd.doc.ID,
		Kind:       contracts.EvidencePassage,
		Source:     contracts.SourceRef{SourceType: "document", SourceID: vd.doc.ID, DocumentID: vd.doc.ID, DocumentVersion: vd.doc.Version, Name: vd.title},
		Text:       vd.body,
		Confidence: conf,
	}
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
