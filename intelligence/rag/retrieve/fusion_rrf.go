package retrieve

import (
	"slices"
	"strings"
)

type RankedChunk struct {
	ID        string
	ParentID  string
	Entity    string
	ChunkType string
	Content   string
	Score     float64
	Vector    []float32
}

const DefaultRRFK = 60

func RRFScore(rank, k int) float64 {
	if k <= 0 {
		k = DefaultRRFK
	}
	return 1.0 / float64(k+rank+1)
}

func sortRankedDesc(items []RankedChunk) {
	slices.SortStableFunc(items, func(a, b RankedChunk) int {
		if a.Score > b.Score {
			return -1
		}
		if a.Score < b.Score {
			return 1
		}
		return strings.Compare(a.ID, b.ID)
	})
}

func fuseRRFLists(lists [][]RankedChunk, rrfK int) []RankedChunk {
	fused := make(map[string]RankedChunk)
	for _, list := range lists {
		for rank, item := range list {
			if item.ID == "" {
				continue
			}
			cur, ok := fused[item.ID]
			if !ok {
				cur = item
				cur.Score = 0
			}
			cur.Score += RRFScore(rank, rrfK)
			fused[item.ID] = cur
		}
	}
	global := make([]RankedChunk, 0, len(fused))
	for _, item := range fused {
		global = append(global, item)
	}
	sortRankedDesc(global)
	return global
}

func roundRobinByEntity(global []RankedChunk, topK, perEntityQuota int) []RankedChunk {
	byEntity := make(map[string][]RankedChunk)
	var entities []string
	for _, item := range global {
		ent := strings.TrimSpace(item.Entity)
		if ent == "" {
			continue
		}
		if _, ok := byEntity[ent]; !ok {
			entities = append(entities, ent)
		}
		byEntity[ent] = append(byEntity[ent], item)
	}
	selected := make([]RankedChunk, 0, topK)
	picked := make(map[string]struct{}, topK)
	for round := 0; round < perEntityQuota && len(selected) < topK; round++ {
		for _, ent := range entities {
			if len(selected) >= topK {
				break
			}
			bucket := byEntity[ent]
			if round >= len(bucket) {
				continue
			}
			cand := bucket[round]
			if _, ok := picked[cand.ID]; ok {
				continue
			}
			picked[cand.ID] = struct{}{}
			selected = append(selected, cand)
		}
	}
	for _, cand := range global {
		if len(selected) >= topK {
			break
		}
		if _, ok := picked[cand.ID]; ok {
			continue
		}
		picked[cand.ID] = struct{}{}
		selected = append(selected, cand)
	}
	return selected
}

func RRFRoundRobin(lists [][]RankedChunk, rrfK, topK, perEntityQuota int) []RankedChunk {
	if rrfK <= 0 {
		rrfK = DefaultRRFK
	}
	if topK <= 0 {
		return nil
	}
	global := fuseRRFLists(lists, rrfK)
	if perEntityQuota <= 0 || len(global) <= topK {
		if len(global) > topK {
			return global[:topK]
		}
		return global
	}
	return roundRobinByEntity(global, topK, perEntityQuota)
}

func minMaxNormalize(items []RankedChunk) map[string]float64 {
	if len(items) == 0 {
		return nil
	}
	minS, maxS := items[0].Score, items[0].Score
	for _, it := range items[1:] {
		if it.Score < minS {
			minS = it.Score
		}
		if it.Score > maxS {
			maxS = it.Score
		}
	}
	span := maxS - minS
	out := make(map[string]float64, len(items))
	for _, it := range items {
		if it.ID == "" {
			continue
		}
		norm := 1.0
		if span > 0 {
			norm = (it.Score - minS) / span
		} else if maxS <= 0 {
			norm = 0
		}
		if prev, ok := out[it.ID]; !ok || norm > prev {
			out[it.ID] = norm
		}
	}
	return out
}

func ConvexFusion(lexical, dense []RankedChunk, alpha float64, topK int) []RankedChunk {
	if topK <= 0 || (len(lexical) == 0 && len(dense) == 0) {
		return nil
	}
	if alpha < 0 || alpha > 1 {
		alpha = 0.5
	}
	lexNorm := minMaxNormalize(lexical)
	denseNorm := minMaxNormalize(dense)
	byID := make(map[string]RankedChunk, len(lexical)+len(dense))
	for _, it := range lexical {
		if it.ID != "" {
			if _, ok := byID[it.ID]; !ok {
				byID[it.ID] = it
			}
		}
	}
	for _, it := range dense {
		if it.ID != "" {
			if _, ok := byID[it.ID]; !ok {
				byID[it.ID] = it
			}
		}
	}
	out := make([]RankedChunk, 0, len(byID))
	for id, it := range byID {
		it.Score = (1.0-alpha)*lexNorm[id] + alpha*denseNorm[id]
		out = append(out, it)
	}
	sortRankedDesc(out)
	if len(out) > topK {
		return out[:topK]
	}
	return out
}

func countParentSiblings(chunks []RankedChunk, parentContent map[string]string) (map[string]int, map[string]float64) {
	countByParent := make(map[string]int)
	maxScoreByParent := make(map[string]float64)
	for _, c := range chunks {
		if c.ParentID == "" {
			continue
		}
		if _, hasParent := parentContent[c.ParentID]; !hasParent {
			continue
		}
		countByParent[c.ParentID]++
		if c.Score > maxScoreByParent[c.ParentID] {
			maxScoreByParent[c.ParentID] = c.Score
		}
	}
	return countByParent, maxScoreByParent
}

func AutoMergeSiblings(chunks []RankedChunk, parentContent map[string]string, siblingThreshold, maxParents int) []RankedChunk {
	if siblingThreshold < 2 {
		siblingThreshold = 2
	}
	if maxParents <= 0 {
		maxParents = 4
	}
	countByParent, maxScoreByParent := countParentSiblings(chunks, parentContent)
	mergedParents := make(map[string]struct{})
	emittedParents := make(map[string]struct{})
	out := make([]RankedChunk, 0, len(chunks))
	for _, c := range chunks {
		if c.ParentID != "" && countByParent[c.ParentID] >= siblingThreshold {
			if _, ok := mergedParents[c.ParentID]; !ok && len(mergedParents) < maxParents {
				mergedParents[c.ParentID] = struct{}{}
			}
			if _, merged := mergedParents[c.ParentID]; merged {
				if _, emitted := emittedParents[c.ParentID]; !emitted {
					emittedParents[c.ParentID] = struct{}{}
					out = append(out, RankedChunk{
						ID:        c.ParentID,
						ParentID:  c.ParentID,
						Entity:    c.Entity,
						ChunkType: "parent",
						Content:   parentContent[c.ParentID],
						Score:     maxScoreByParent[c.ParentID],
					})
				}
				continue
			}
		}
		out = append(out, c)
	}
	return out
}

func ApplyModalityBoost(chunks []RankedChunk, intent string, boosts map[string]float64) []RankedChunk {
	out := slices.Clone(chunks)
	if len(boosts) == 0 || intent == "" {
		return out
	}
	for i := range out {
		key := intent + ":" + out[i].ChunkType
		if mult, ok := boosts[key]; ok && mult > 0 {
			out[i].Score *= mult
		}
	}
	sortRankedDesc(out)
	return out
}

func ApplyRerankSafetyNet(reranked, preRerank []RankedChunk, keepPreTopN int) []RankedChunk {
	if keepPreTopN <= 0 || len(preRerank) == 0 {
		return slices.Clone(reranked)
	}
	out := slices.Clone(reranked)
	seen := make(map[string]struct{}, len(out))
	floorScore := 0.0
	for i, c := range out {
		seen[c.ID] = struct{}{}
		if i == 0 || c.Score < floorScore {
			floorScore = c.Score
		}
	}
	limit := min(keepPreTopN, len(preRerank))
	for i := 0; i < limit; i++ {
		cand := preRerank[i]
		if _, ok := seen[cand.ID]; ok {
			continue
		}
		cand.Score = floorScore
		seen[cand.ID] = struct{}{}
		out = append(out, cand)
	}
	return out
}
