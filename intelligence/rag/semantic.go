package rag

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"github.com/luannt2002/eais/intelligence/rag/audit"
	ragchunk "github.com/luannt2002/eais/intelligence/rag/chunk"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"maps"
	"slices"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
)

type Embedder interface {
	Embed(ctx context.Context, texts []string, query bool) ([][]float32, error)
	Name() string
}

type Reranker interface {
	Rerank(ctx context.Context, query string, docs []string) ([]float64, error)
}

type VectorSearcher interface {
	SearchTopK(ctx context.Context, queryVec []float32, k int) (map[string]float64, error)
}

type Semantic struct {
	Embedder             Embedder
	Vectors              map[string][]float32
	Searcher             VectorSearcher
	Reranker             Reranker
	Calibrator           retrieve.ScoreCalibrator
	Pool                 int
	MinScore             float64
	ChunkFloor, MinRatio float64
}

func EmbedKey(text string) string {
	h := sha256.Sum256([]byte(text))
	return hex.EncodeToString(h[:])
}

func embedText(c *chunk) string {
	t := c.text
	if c.table {
		t = audit.CleanTabularForEmbedding(stripSyntheticPathLine(t, c.doc.Title), 120, 6)
	}
	if s := strings.TrimSpace(c.doc.Summary); s != "" {
		return c.doc.Title + " (" + s + "): " + t
	}
	return c.doc.Title + ": " + t
}

func stripSyntheticPathLine(text, title string) string {
	idx := strings.IndexByte(text, '\n')
	if idx < 0 {
		return text
	}
	first := strings.TrimSpace(text[:idx])
	if strings.EqualFold(first, strings.TrimSpace(title)) || ragchunk.SyntheticPartitionHeadingRe.MatchString(first) {
		return text[idx+1:]
	}
	return text
}

func releasable(d *Document) bool { return d.Status == "" || d.Status == StatusApproved }

func (ix *MemoryIndex) EmbedTexts() []string {
	seen := map[string]struct{}{}
	var out []string
	for i := range ix.chunks {
		if !releasable(ix.chunks[i].doc) {
			continue
		}
		t := embedText(&ix.chunks[i])
		if _, dup := seen[t]; !dup {
			seen[t] = struct{}{}
			out = append(out, t)
		}
	}
	return out
}

type hybridCand struct {
	c                   *chunk
	kw, cos, rrf, score float64
}

func candOrder(score func(*hybridCand) float64) func(a, b *hybridCand) int {
	return func(a, b *hybridCand) int {
		if sa, sb := score(a), score(b); sa != sb {
			if sa > sb {
				return -1
			}
			return 1
		}
		if c := strings.Compare(a.c.doc.ID, b.c.doc.ID); c != 0 {
			return c
		}
		if a.c.doc.Version != b.c.doc.Version {
			return a.c.doc.Version - b.c.doc.Version
		}
		return a.c.seq - b.c.seq
	}
}

func (ix *MemoryIndex) hybrid(ctx context.Context, pr contracts.Principal, query string, k int, today string,
	vis map[*Document]struct{}, serving map[string]int, live map[string]struct{}, df map[string]int, seen int, avgDocLen float64) ([]contracts.Evidence, error) {
	sem := ix.Semantic
	if ix.Cache != nil {
		rawKey := retrieve.CacheKey(ctx, pr, query, k)
		if cached, rep, ok := ix.Cache.Get(rawKey); ok {
			if dst := report(ctx); dst != nil {
				*dst = rep
			}
			return cached, nil
		}
	}
	q := slices.Sorted(maps.Keys(queryTerms(query)))

	var cs []*hybridCand
	for i := range ix.chunks {
		c := &ix.chunks[i]
		id := c.doc.ID
		_, isVis := vis[c.doc]
		_, isLive := live[id]
		if isVis && releasable(c.doc) && (serving[id] == 1 && servable(c.doc, today) || serving[id] != 1 && isLive) {
			cs = append(cs, &hybridCand{c: c, kw: ix.lexicalScore(c, q, df, seen, avgDocLen)})
		}
	}
	if len(cs) == 0 {
		report(ctx).Silence = "không đoạn nào làm căn cứ được trong tài liệu người hỏi thấy"
		return []contracts.Evidence{}, nil
	}

	if rq, changes, ok := ix.restoreDiacritics(query, vis); ok {
		query, report(ctx).Restored = rq, changes
	}
	qvec, err := scoreCosine(ctx, sem, query, cs)
	if err != nil {
		return nil, err
	}
	cacheKey := ""
	if ix.Cache != nil {
		cacheKey = retrieve.CacheKey(ctx, pr, query, k)
	}
	if ix.Cache != nil && cacheKey != "" && len(qvec) > 0 {
		if cached, rep, ok := ix.Cache.GetSemantic(retrieve.CacheScope(ctx, pr, k), qvec, 0.96); ok {
			if dst := report(ctx); dst != nil {
				*dst = rep
			}
			return cached, nil
		}
	}

	pool, gate, err := ix.fuseAndRerank(ctx, sem, query, cs)
	if err != nil {
		return nil, err
	}
	if gate < sem.MinScore {
		name := "cosine"
		if sem.Reranker != nil {
			name = "điểm xếp lại"
		}
		report(ctx).Silence = fmt.Sprintf("%s của đoạn đầu %.3f < ngưỡng %.3f", name, gate, sem.MinScore)
		return []contracts.Evidence{}, nil
	}
	if id := pool[0].c.doc.ID; serving[id] != 1 {
		if serving[id] > 1 {
			return nil, ix.notice(id, NoticeConflict, pr)
		}
		hasServable := false
		for _, cand := range pool {
			if serving[cand.c.doc.ID] == 1 && servable(cand.c.doc, today) {
				hasServable = true
				break
			}
		}
		if !hasServable {
			return nil, ix.notice(id, NoticeNoEffective, pr)
		}
	}
	out := ix.selectHybridResults(ctx, sem, query, k, today, gate, pool, vis, serving, df, seen)
	if ix.Cache != nil && cacheKey != "" && len(qvec) > 0 {
		var rep contracts.RetrievalReport
		if src := report(ctx); src != nil {
			rep = *src
		}
		ix.Cache.PutWithVector(pr.TenantID, cacheKey, retrieve.CacheScope(ctx, pr, k), qvec, out, rep)
	}
	return out, nil
}

func scoreCosine(ctx context.Context, sem *Semantic, query string, cs []*hybridCand) ([]float32, error) {
	if sem.Searcher != nil && len(sem.Vectors) == 0 {
		qv, err := sem.Embedder.Embed(ctx, []string{query}, true)
		if err != nil {
			return nil, err
		}
		if len(qv) != 1 {
			return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("embedder trả %d vector cho một câu hỏi", len(qv)))
		}
		topK := max(sem.Pool*2, 50)
		hits, err := sem.Searcher.SearchTopK(ctx, qv[0], topK)
		if err != nil {
			return nil, err
		}
		for _, x := range cs {
			if sc, ok := hits[x.c.key]; ok {
				x.cos = sc
			}
		}
		return qv[0], nil
	}
	missing := 0
	for _, x := range cs {
		if _, ok := sem.Vectors[x.c.key]; !ok {
			missing++
		}
	}
	if missing > 0 {
		return nil, contracts.Errorf(contracts.FaultData, fmt.Sprintf("chỉ mục thiếu vector của %d đoạn trong không gian %s — chạy nhúng lại kho", missing, sem.Embedder.Name()))
	}
	qv, err := sem.Embedder.Embed(ctx, []string{query}, true)
	if err != nil {
		return nil, err
	}
	if len(qv) != 1 {
		return nil, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("embedder trả %d vector cho một câu hỏi", len(qv)))
	}
	for _, x := range cs {
		v := sem.Vectors[x.c.key]
		if len(v) != len(qv[0]) {
			return nil, contracts.Errorf(contracts.FaultData, fmt.Sprintf("vector đã lưu %d chiều, câu hỏi %d chiều (không gian %s) — chạy nhúng lại kho", len(v), len(qv[0]), sem.Embedder.Name()))
		}
		x.cos = retrieve.CosineSim32(qv[0], v)
	}
	return qv[0], nil
}

func (ix *MemoryIndex) fuseAndRerank(ctx context.Context, sem *Semantic, query string, cs []*hybridCand) ([]*hybridCand, float64, error) {
	byKw := slices.DeleteFunc(slices.Clone(cs), func(x *hybridCand) bool { return x.kw == 0 || x.kw < ix.MinScore })
	slices.SortFunc(byKw, candOrder(func(x *hybridCand) float64 { return x.kw }))
	for r, x := range byKw {
		x.rrf += retrieve.RRFScore(r, retrieve.DefaultRRFK)
	}
	slices.SortFunc(cs, candOrder(func(x *hybridCand) float64 { return x.cos }))
	gate := cs[0].cos
	for r, x := range cs {
		x.rrf += retrieve.RRFScore(r, retrieve.DefaultRRFK)
		x.score = x.cos
	}
	slices.SortFunc(cs, candOrder(func(x *hybridCand) float64 { return x.rrf }))
	n := sem.Pool
	if n <= 0 {
		n = 30
	}
	pool := cs[:min(n, len(cs))]
	if sem.Reranker != nil {
		texts := make([]string, len(pool))
		for i, x := range pool {
			texts[i] = embedText(x.c)
		}
		scores, err := sem.Reranker.Rerank(ctx, query, texts)
		if err != nil {
			return nil, 0, err
		}
		if len(scores) != len(pool) {
			return nil, 0, contracts.Errorf(contracts.FaultCode, fmt.Sprintf("reranker trả %d điểm cho %d đoạn", len(scores), len(pool)))
		}
		if sem.Calibrator != nil {
			scores = sem.Calibrator.Calibrate(scores)
		}
		for i, x := range pool {
			x.score = scores[i]
		}
		if ix.Booster != nil {
			for _, x := range pool {
				if b := ix.Booster.Compute(query, embedText(x.c)); b > x.score {
					x.score = b
				}
			}
		}
		slices.SortFunc(pool, candOrder(func(x *hybridCand) float64 { return x.score }))
		gate = pool[0].score
	} else if ix.Booster != nil {
		for _, x := range pool {
			if b := ix.Booster.Compute(query, embedText(x.c)); b > x.score {
				x.score = b
			}
		}
		slices.SortFunc(pool, candOrder(func(x *hybridCand) float64 { return x.score }))
		gate = pool[0].score
	}
	return pool, gate, nil
}

func (ix *MemoryIndex) selectHybridResults(ctx context.Context, sem *Semantic, query string, k int, today string, gate float64,
	pool []*hybridCand, vis map[*Document]struct{}, serving map[string]int, df map[string]int, seen int) []contracts.Evidence {
	out, picked, rep, dup := []contracts.Evidence{}, []*chunk{}, report(ctx), dupText()
	kq, _ := contracts.KnowledgeQueryFrom(ctx)

	floor := kq.Answer && sem.ChunkFloor > 0
	var floored []string
	drop := map[*chunk]struct{}{}
	for _, x := range pool {
		below := floor && (x.score < sem.ChunkFloor || x.score < sem.MinRatio*gate)
		switch {
		case serving[x.c.doc.ID] != 1 || !servable(x.c.doc, today):
		case dup(x.c):
		case len(out)+len(floored) < k && below:
			floored = append(floored, fmt.Sprintf("%s %.3f", evidenceID(x.c.doc, x.c.seq), x.score))
			drop[x.c] = struct{}{}
		case len(out)+len(floored) < k:
			out, picked = append(out, evidenceOf(x.c, x.score)), append(picked, x.c)
		case x.score >= sem.MinScore && !below:
			rep.Beyond++
		}
	}
	if len(floored) > 0 {
		drops := ""
		if sem.MinRatio > 0 {
			drops = fmt.Sprintf(", tụt dưới %.2f × điểm đoạn đầu %.3f", sem.MinRatio, gate)
		}
		rep.Floored = fmt.Sprintf("sàn từng đoạn loại %d đoạn khỏi ngữ cảnh (sàn %.3f%s): %s", len(floored), sem.ChunkFloor, drops, strings.Join(floored, ", "))
	}
	picked, out = ix.extend(ctx, query, df, seen, func(c *chunk) bool {
		_, isVis := vis[c.doc]
		_, isDrop := drop[c]
		return isVis && releasable(c.doc) && serving[c.doc.ID] == 1 && servable(c.doc, today) && !isDrop
	}, picked, out)
	return widen(ctx, picked, out)
}
