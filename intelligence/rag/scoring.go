package rag

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"maps"
	"math"
	"slices"
	"sort"
	"strings"
	"time"
)

func (ix *MemoryIndex) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	if string(pr.TenantID) != ix.tenant {
		return nil, contracts.Errorf(contracts.FaultPolicy, "principal không thuộc tenant của chỉ mục tri thức")
	}
	cacheKey := ""
	if ix.Cache != nil {
		cacheKey = retrieve.CacheKey(ctx, pr, query, k)
		if cached, rep, ok := ix.Cache.Get(cacheKey); ok {
			*report(ctx) = rep
			return cached, nil
		}
	}
	ev, err := ix.retrieveUncached(ctx, pr, query, k)
	if err == nil && ix.Cache != nil && cacheKey != "" {
		ix.Cache.Put(pr.TenantID, cacheKey, ev, *report(ctx))
	}
	return ev, err
}

func (ix *MemoryIndex) retrieveUncached(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {

	topic := ""
	epoch := ""
	if kq, ok := contracts.KnowledgeQueryFrom(ctx); ok {
		topic = kq.Topic
		epoch = kq.EpochSignature
		c := *ix
		if !kq.AsOf.IsZero() {
			c.Now = func() time.Time { return kq.AsOf }
		}
		if kq.InScope != nil {
			c.InScope = kq.InScope
		}
		ix = &c
	}
	if ix.Glossary != nil {
		if expanded, ok := ix.Glossary.Expand(pr, epoch, query); ok {
			query = expanded
		}
	}
	today := ix.today()
	serving := map[string]int{}
	live := map[string]struct{}{}
	vis := map[*Document]struct{}{}
	seen, totalLen := 0, 0
	for _, d := range ix.docs {
		if !ix.visibleForCtx(ctx, d, pr) {
			continue
		}
		vis[d] = struct{}{}
		seen += ix.docChunks[d]
		totalLen += ix.docLens[d]
		if servable(d, today) {
			serving[d.ID]++
		}
		if d.Status != StatusSuperseded {
			live[d.ID] = struct{}{}
		}
	}

	avgDocLen := 0.0
	if seen > 0 {
		avgDocLen = float64(totalLen) / float64(seen)
	}
	q := slices.Sorted(maps.Keys(queryTerms(query)))
	df := ix.queryDF(q, vis)
	rep := report(ctx)
	*rep = contracts.RetrievalReport{Path: "từ khoá", Chunks: seen}
	if ix.Semantic != nil {
		rep.Path = "lai, cosine"
		if ix.Semantic.Reranker != nil {
			rep.Path = "lai, xếp lại"
		}
	}
	for d := range vis {
		rep.Docs++
		if !servable(d, today) {
			rep.NotServable++
		}
	}
	if miss := ix.missingSections(query, vis); miss != "" {
		rep.Silence = "câu hỏi nhắc mục không có trong tài liệu người hỏi thấy: " + contracts.Quote(miss)
		return []contracts.Evidence{}, nil
	}
	if ix.Semantic != nil && ix.Semantic.MinScore > 0 {
		return ix.hybrid(ctx, pr, query, k, today, vis, serving, live, df, seen, avgDocLen)
	}

	if tq := queryTerms(topic); len(tq) > 0 {
		docs, in := map[string]struct{}{}, map[string]map[string]struct{}{}
		for i := range ix.chunks {
			c := &ix.chunks[i]
			if _, ok := vis[c.doc]; ok {
				docs[c.doc.ID] = struct{}{}
				for t := range tq {
					if c.terms[t] > 0 {
						if in[t] == nil {
							in[t] = map[string]struct{}{}
						}
						in[t][c.doc.ID] = struct{}{}
					}
				}
			}
		}
		unknown, common := 0, 0
		for t := range tq {
			switch n := len(in[t]); {
			case n == 0:
				unknown++
			case len(docs) >= commonMinDocs && n == len(docs):
				common++
			}
		}
		if n := len(tq) - common; n > 0 && 2*unknown >= n {
			rep.Silence = fmt.Sprintf("chủ đề ngoài kho: %d / %d từ của chủ đề không có trong đoạn nào người hỏi thấy", unknown, n)
			if common > 0 {
				rep.Silence += fmt.Sprintf(" (không tính %d từ chung có ở mọi tài liệu)", common)
			}
			return []contracts.Evidence{}, nil
		}
	}
	if ix.Semantic != nil {
		return ix.hybrid(ctx, pr, query, k, today, vis, serving, live, df, seen, avgDocLen)
	}
	type scored struct {
		c *chunk
		s float64
	}
	var hits []scored
	noticeID, noticeScore, noticeExpired := "", -1.0, false
	scoreChunk := func(c *chunk) {
		s := ix.lexicalScore(c, q, df, seen, avgDocLen)
		if ix.Booster != nil {
			if b := ix.Booster.Compute(query, embedText(c)); b > 0 {
				s = max(s, ix.MinScore+b)
			}
		}
		if s < ix.MinScore {
			return
		}
		switch id := c.doc.ID; {
		case serving[id] == 1 && servable(c.doc, today):
			hits = append(hits, scored{c, s})
		case serving[id] != 1:
			if _, isLive := live[id]; isLive && (s > noticeScore || s == noticeScore && id < noticeID) {
				noticeID, noticeScore = id, s
				noticeExpired = serving[id] == 0 && c.doc.Status == StatusApproved && c.doc.EffectiveTo != "" && c.doc.EffectiveTo <= today
			}
		}
	}
	if ix.Booster == nil && len(ix.postings) > 0 {
		candSeen := make(map[int]struct{})
		for _, t := range q {
			for _, pos := range ix.postings[t] {
				if _, dup := candSeen[pos]; dup {
					continue
				}
				candSeen[pos] = struct{}{}
				c := &ix.chunks[pos]
				if _, ok := vis[c.doc]; ok {
					scoreChunk(c)
				}
			}
		}
	} else {
		for i := range ix.chunks {
			c := &ix.chunks[i]
			if _, ok := vis[c.doc]; ok {
				scoreChunk(c)
			}
		}
	}
	sort.SliceStable(hits, func(i, j int) bool {
		if hits[i].s != hits[j].s {
			return hits[i].s > hits[j].s
		}
		if hits[i].c.doc.ID != hits[j].c.doc.ID {
			return hits[i].c.doc.ID < hits[j].c.doc.ID
		}
		return hits[i].c.seq < hits[j].c.seq
	})
	if noticeID != "" && (len(hits) == 0 || (!noticeExpired && noticeScore >= hits[0].s)) {
		kind := NoticeNoEffective
		if serving[noticeID] > 1 {
			kind = NoticeConflict
		}
		return nil, ix.notice(noticeID, kind, pr)
	}
	if len(hits) == 0 {
		rep.Silence = fmt.Sprintf("không đoạn nào đạt ngưỡng từ khoá %.3f", ix.MinScore)
	}
	dup, kept := dupText(), hits[:0]
	for _, h := range hits {
		if !dup(h.c) {
			kept = append(kept, h)
		}
	}
	hits = kept
	if k <= 0 {
		return []contracts.Evidence{}, nil
	}
	if len(hits) > k {
		rep.Beyond, hits = len(hits)-k, hits[:k]
	}
	out, cs := make([]contracts.Evidence, 0, len(hits)), make([]*chunk, 0, len(hits))
	for _, h := range hits {
		out, cs = append(out, evidenceOf(h.c, h.s)), append(cs, h.c)
	}
	cs, out = ix.extend(ctx, query, df, seen, func(c *chunk) bool {
		_, ok := vis[c.doc]
		return ok && serving[c.doc.ID] == 1 && servable(c.doc, today)
	}, cs, out)
	return widen(ctx, cs, out), nil
}

func report(ctx context.Context) *contracts.RetrievalReport {
	if kq, ok := contracts.KnowledgeQueryFrom(ctx); ok && kq.Report != nil {
		return kq.Report
	}
	return &contracts.RetrievalReport{}
}

func (ix *MemoryIndex) queryDF(q []string, vis map[*Document]struct{}) map[string]int {
	df := make(map[string]int, len(q))
	for _, t := range q {
		n := 0
		for _, pos := range ix.postings[t] {
			if _, ok := vis[ix.chunks[pos].doc]; ok {
				n++
			}
		}
		if n > 0 {
			df[t] = n
		}
	}
	return df
}

func (ix *MemoryIndex) lexicalScore(c *chunk, q []string, df map[string]int, seen int, avgDocLen float64) float64 {
	if ix.LexicalScorer != nil {
		return ix.LexicalScorer.Score(c, q, df, seen, avgDocLen)
	}
	return idfScore(c, q, df, seen)
}

func idfScore(c *chunk, q []string, df map[string]int, seen int) float64 {
	s := 0.0
	for _, t := range q {
		if c.terms[t] > 0 && df[t] > 0 {
			s += math.Log(1 + float64(seen)/float64(df[t]))
		}
	}
	return s
}

func dupText() func(*chunk) bool {
	seen := map[string]struct{}{}
	return func(c *chunk) bool {
		k := strings.ToLower(normalization.CollapseSpaces(normalization.NFC(c.text)))
		if _, dup := seen[k]; dup {
			return true
		}
		seen[k] = struct{}{}
		return false
	}
}

func evidenceOf(c *chunk, score float64) contracts.Evidence {
	return contracts.Evidence{
		ID: evidenceID(c.doc, c.seq), Kind: contracts.EvidencePassage, Text: c.text,
		Source: contracts.SourceRef{SourceType: "document", Name: c.doc.Title, DocumentID: c.doc.ID,
			DocumentVersion: c.doc.Version},
		Confidence: score,
	}
}

func evidenceID(d *Document, seq int) string {
	if d.Version > 0 {
		return fmt.Sprintf("%s@v%d#%d", d.ID, d.Version, seq)
	}
	return fmt.Sprintf("%s#%d", d.ID, seq)
}
