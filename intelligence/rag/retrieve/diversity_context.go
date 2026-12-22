package retrieve

import (
	"math"
	"slices"
	"strings"
	"unicode/utf8"
)

func MMRFilter(chunks []RankedChunk, lambda, simThreshold float64, topK, minKeep int) []RankedChunk {
	if len(chunks) == 0 || topK <= 0 {
		return nil
	}
	if lambda <= 0 || lambda > 1 {
		lambda = 0.7
	}
	if simThreshold <= 0 || simThreshold > 1 {
		simThreshold = 0.85
	}
	if minKeep < 1 {
		minKeep = 1
	}
	limit := min(topK, len(chunks))
	selected := make([]RankedChunk, 0, limit)
	used := make([]bool, len(chunks))
	maxSim := make([]float64, len(chunks))
	trigrams := buildMissingTrigrams(chunks)

	selected = append(selected, chunks[0])
	used[0] = true
	lastIdx := 0

	for len(selected) < limit {
		updateMaxSim(chunks, trigrams, used, maxSim, lastIdx)
		bestIdx, fallbackIdx := pickNextMMR(chunks, used, maxSim, lambda, simThreshold)
		nextIdx := bestIdx
		if nextIdx < 0 && len(selected) < minKeep {
			nextIdx = fallbackIdx
		}
		if nextIdx < 0 {
			break
		}
		used[nextIdx] = true
		selected = append(selected, chunks[nextIdx])
		lastIdx = nextIdx
	}
	return selected
}

func buildMissingTrigrams(chunks []RankedChunk) []map[string]struct{} {
	trigrams := make([]map[string]struct{}, len(chunks))
	for i, c := range chunks {
		if len(c.Vector) == 0 {
			trigrams[i] = charTrigrams(c.Content)
		}
	}
	return trigrams
}

func updateMaxSim(chunks []RankedChunk, trigrams []map[string]struct{}, used []bool, maxSim []float64, lastIdx int) {
	last := chunks[lastIdx]
	lastTri := trigrams[lastIdx]
	for i := range chunks {
		if used[i] {
			continue
		}
		if sim := chunkSimilarity(chunks[i], last, trigrams[i], lastTri); sim > maxSim[i] {
			maxSim[i] = sim
		}
	}
}

func pickNextMMR(chunks []RankedChunk, used []bool, maxSim []float64, lambda, simThreshold float64) (bestIdx, fallbackIdx int) {
	bestIdx, fallbackIdx = -1, -1
	bestMMR, fallbackMMR := -math.MaxFloat64, -math.MaxFloat64
	for i := range chunks {
		if used[i] {
			continue
		}
		mmr := lambda*chunks[i].Score - (1.0-lambda)*maxSim[i]
		if mmr > fallbackMMR {
			fallbackMMR = mmr
			fallbackIdx = i
		}
		if maxSim[i] < simThreshold && mmr > bestMMR {
			bestMMR = mmr
			bestIdx = i
		}
	}
	return bestIdx, fallbackIdx
}

func CliffDetectFilter(chunks []RankedChunk, dropRatio float64, forceMinKeep int) []RankedChunk {
	if len(chunks) <= 1 {
		return slices.Clone(chunks)
	}
	if dropRatio <= 0 || dropRatio >= 1 {
		dropRatio = 0.5
	}
	if forceMinKeep < 1 {
		forceMinKeep = 1
	}
	keep := len(chunks)
	for i := 1; i < len(chunks); i++ {
		prev := chunks[i-1].Score
		if prev > 0 && chunks[i].Score/prev < dropRatio {
			keep = i
			break
		}
	}
	if keep < forceMinKeep {
		keep = min(forceMinKeep, len(chunks))
	}
	return slices.Clone(chunks[:keep])
}

func ApplyCharCapAndReorder(chunks []RankedChunk, maxChars int) []RankedChunk {
	if len(chunks) == 0 {
		return nil
	}
	capped := make([]RankedChunk, 0, len(chunks))
	total := 0
	for i, c := range chunks {
		n := utf8.RuneCountInString(c.Content)
		if maxChars > 0 && i > 0 && total+n > maxChars {
			break
		}
		capped = append(capped, c)
		total += n
	}
	return ReorderLostInMiddle(capped)
}

func ReorderLostInMiddle(chunks []RankedChunk) []RankedChunk {
	if len(chunks) <= 2 {
		return slices.Clone(chunks)
	}
	var left, right []RankedChunk
	for i, c := range chunks {
		if i%2 == 0 {
			left = append(left, c)
		} else {
			right = append(right, c)
		}
	}
	slices.Reverse(right)
	return append(left, right...)
}

type IndexWindow struct {
	DocID string
	Lo    int
	Hi    int
}

func PlanNeighborWindows(seeds []struct {
	DocID string
	Index int
}, radius int) []IndexWindow {
	if len(seeds) == 0 || radius <= 0 {
		return nil
	}
	byDoc := make(map[string][]IndexWindow)
	var docOrder []string
	for _, s := range seeds {
		if _, ok := byDoc[s.DocID]; !ok {
			docOrder = append(docOrder, s.DocID)
		}
		byDoc[s.DocID] = append(byDoc[s.DocID], IndexWindow{
			DocID: s.DocID,
			Lo:    max(0, s.Index-radius),
			Hi:    s.Index + radius,
		})
	}
	var merged []IndexWindow
	for _, docID := range docOrder {
		ws := byDoc[docID]
		slices.SortFunc(ws, func(a, b IndexWindow) int { return a.Lo - b.Lo })
		cur := ws[0]
		for _, w := range ws[1:] {
			if w.Lo <= cur.Hi+1 {
				if w.Hi > cur.Hi {
					cur.Hi = w.Hi
				}
			} else {
				merged = append(merged, cur)
				cur = w
			}
		}
		merged = append(merged, cur)
	}
	return merged
}

func chunkSimilarity(a, b RankedChunk, triA, triB map[string]struct{}) float64 {
	if len(a.Vector) > 0 && len(a.Vector) == len(b.Vector) {
		return CosineSim32(a.Vector, b.Vector)
	}
	if len(triA) == 0 || len(triB) == 0 {
		return 0
	}
	inter := 0
	for k := range triA {
		if _, ok := triB[k]; ok {
			inter++
		}
	}
	union := len(triA) + len(triB) - inter
	if union == 0 {
		return 0
	}
	return float64(inter) / float64(union)
}

func CosineSim32(a, b []float32) float64 {
	if len(a) == 0 || len(a) != len(b) {
		return 0
	}
	var dot, na, nb float64
	for i := range a {
		fa, fb := float64(a[i]), float64(b[i])
		dot += fa * fb
		na += fa * fa
		nb += fb * fb
	}
	if na == 0 || nb == 0 {
		return 0
	}
	res := dot / (math.Sqrt(na) * math.Sqrt(nb))
	if math.IsNaN(res) || math.IsInf(res, 0) {
		return 0
	}
	return res
}

func charTrigrams(s string) map[string]struct{} {
	r := []rune(strings.ToLower(strings.TrimSpace(s)))
	if len(r) < 3 {
		return nil
	}
	out := make(map[string]struct{}, len(r)-2)
	for i := 0; i <= len(r)-3; i++ {
		out[string(r[i:i+3])] = struct{}{}
	}
	return out
}
