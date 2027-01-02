package documents

import (
	"math"
	"slices"
	"sort"
	"strings"
	"unicode"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
)

var corpusStopwords = map[string]struct{}{
	"va": {}, "la": {}, "cua": {}, "cho": {}, "thi": {}, "co": {}, "khong": {},
	"cac": {}, "nhung": {}, "trong": {}, "khi": {}, "voi": {}, "vao": {}, "hay": {},
	"hoac": {}, "duoc": {}, "theo": {}, "tai": {}, "den": {}, "tu": {}, "ai": {},
	"gi": {}, "nao": {}, "the": {}, "do": {}, "and": {}, "for": {}, "with": {},
	"from": {}, "that": {}, "this": {}, "are": {}, "was": {}, "were": {},
	"have": {}, "has": {},
}

var genericDocTerms = map[string]struct{}{
	"quy": {}, "trinh": {}, "thu": {}, "tuc": {}, "xin": {}, "lam": {},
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

type scoredDoc struct {
	vd      visibleDoc
	score   float64
	matched int
}

func scoreCandidates(candidates []visibleDoc, qTerms []string) []scoredDoc {
	df := make(map[string]int, len(qTerms))
	totalLen := 0
	for i := range candidates {
		tToks := tokenizeCorpus(candidates[i].title)
		bToks := tokenizeCorpus(candidates[i].body)
		candidates[i].titleFreq = countTerms(tToks)
		candidates[i].bodyFreq = countTerms(bToks)
		candidates[i].bodyLength = len(bToks) + len(tToks)
		totalLen += candidates[i].bodyLength
		for _, qt := range qTerms {
			if candidates[i].titleFreq[qt] > 0 || candidates[i].bodyFreq[qt] > 0 {
				df[qt]++
			}
		}
	}
	avgLen := float64(totalLen) / float64(len(candidates))
	if avgLen < 1 {
		avgLen = 1
	}
	nDocs := float64(len(candidates))
	minMatches := 1
	if len(qTerms) >= 3 {
		minMatches = 2
	}
	hasContentQueryTerm := false
	for _, qt := range qTerms {
		if _, g := genericDocTerms[qt]; !g {
			hasContentQueryTerm = true
			break
		}
	}
	scored := make([]scoredDoc, 0, len(candidates))
	for _, vd := range candidates {
		score := 0.0
		matched := 0
		contentMatched := 0
		titleContentMatched := 0
		docLen := float64(vd.bodyLength)
		for _, qt := range qTerms {
			tf := float64(vd.bodyFreq[qt]) + 2.5*float64(vd.titleFreq[qt])
			if tf <= 0 {
				continue
			}
			matched++
			if _, g := genericDocTerms[qt]; !g {
				contentMatched++
				if vd.titleFreq[qt] > 0 {
					titleContentMatched++
				}
			}
			idf := math.Log(1.0 + (nDocs-float64(df[qt])+0.5)/(float64(df[qt])+0.5))
			const k1, b = 1.2, 0.75
			score += idf * ((tf * (k1 + 1.0)) / (tf + k1*(1.0-b+b*(docLen/avgLen))))
		}
		if matched < minMatches || score <= 0 || (hasContentQueryTerm && contentMatched == 0) {
			continue
		}
		if len(qTerms) >= 6 && matched < 3 && titleContentMatched == 0 && float64(matched)/float64(len(qTerms)) < 0.30 {
			continue
		}
		scored = append(scored, scoredDoc{vd: vd, score: score, matched: matched})
	}
	sort.Slice(scored, func(i, j int) bool {
		if scored[i].score != scored[j].score {
			return scored[i].score > scored[j].score
		}
		return scored[i].vd.doc.ID < scored[j].vd.doc.ID
	})
	return scored
}

func sameEffectiveFromGroup(vers []Document) []Document {
	if len(vers) < 2 {
		return nil
	}
	topStart := vers[0].EffectiveFrom
	var group []Document
	for _, d := range vers {
		if d.EffectiveFrom == topStart {
			group = append(group, d)
		}
	}
	return group
}

func buildVersionNotice(kind contracts.KnowledgeNoticeKind, vd visibleDoc, vers []Document) *contracts.KnowledgeNotice {
	vs := make([]contracts.DocumentVersionInfo, 0, len(vers))
	for _, d := range vers {
		vs = append(vs, contracts.DocumentVersionInfo{
			Version:       d.Version,
			Status:        d.Status,
			EffectiveFrom: d.EffectiveFrom,
			EffectiveTo:   d.EffectiveTo,
			Hold:          d.Hold,
		})
	}
	sort.Slice(vs, func(i, j int) bool { return vs[i].Version < vs[j].Version })
	return &contracts.KnowledgeNotice{
		Kind:       kind,
		DocumentID: vd.doc.ID,
		Title:      vd.title,
		Versions:   vs,
	}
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
	if len(d.ACL) == 0 {
		return false
	}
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
	var docWS, docAgent string
	var entityScopes []string
	for _, sc := range d.Scope {
		switch {
		case strings.HasPrefix(sc, WorkspaceScopePrefix):
			docWS = strings.TrimSpace(strings.TrimPrefix(sc, WorkspaceScopePrefix))
		case strings.HasPrefix(sc, BotScopePrefix):
			docAgent = strings.TrimSpace(strings.TrimPrefix(sc, BotScopePrefix))
		case strings.HasPrefix(sc, URLScopePrefix), strings.HasPrefix(sc, FileScopePrefix):
		default:
			if t := strings.TrimSpace(sc); t != "" {
				entityScopes = append(entityScopes, t)
			}
		}
	}
	if wsFilter != "" && docWS != "" && docWS != wsFilter {
		return false
	}
	if agentFilter != "" && docAgent != "" && docAgent != agentFilter {
		return false
	}
	if len(entityScopes) > 0 {
		if rawScope := strings.TrimSpace(pr.Attributes["entity_scope"]); rawScope != "" {
			matched := false
			for _, part := range strings.Split(rawScope, ",") {
				if p := strings.TrimSpace(part); p != "" && slices.ContainsFunc(entityScopes, func(s string) bool {
					return strings.EqualFold(s, p)
				}) {
					matched = true
					break
				}
			}
			if !matched {
				return false
			}
		}
	}
	return true
}
