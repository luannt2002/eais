package rag

import (
	"context"
	"fmt"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
)

func TestRAGHardeningCacheEpochDiversityTableCalcAndConcurrency(t *testing.T) {
	if d := retrieve.DigestPrompt("system prompt v1"); len(d) != 16 {
		t.Fatalf("expected 16-char prompt digest, got %q", d)
	}
	ep1 := retrieve.CacheEpoch{PromptDigest: retrieve.DigestPrompt("p1"), CorpusVersion: "c1", ModelID: "m1"}
	ep2 := retrieve.CacheEpoch{PromptDigest: retrieve.DigestPrompt("p2"), CorpusVersion: "c1", ModelID: "m1"}
	if ep1.Signature() == "" || !ep1.Changed(ep2) || ep1.Changed(ep1) {
		t.Fatalf("retrieve.CacheEpoch Signature/Changed mismatch: %q vs %q", ep1.Signature(), ep2.Signature())
	}
	ctx := retrieve.WithCacheEpoch(context.Background(), ep1)
	if got, ok := retrieve.CacheEpochFrom(ctx); !ok || got.Signature() != ep1.Signature() {
		t.Fatalf("retrieve.CacheEpochFrom = %+v, %v", got, ok)
	}
	if dir := retrieve.HistoryFenceDirective(ep1, ep2); dir == "" {
		t.Fatal("retrieve.HistoryFenceDirective must be non-empty when epoch changed")
	}
	if dir := retrieve.HistoryFenceDirective(ep1, ep1); dir != "" {
		t.Fatal("retrieve.HistoryFenceDirective must be empty when epoch unchanged")
	}

	chunks := []retrieve.RankedChunk{
		{ID: "c1", Content: "quy định an toàn lao động công trường xây dựng", Score: 0.9},
		{ID: "c2", Content: "quy định an toàn lao động công trường xây dựng bản sao", Score: 0.85},
		{ID: "c3", Content: "hướng dẫn thanh toán hợp đồng vật tư thiết bị", Score: 0.8},
	}
	filtered := retrieve.MMRFilter(chunks, 0.7, 0.75, 2, 1)
	if len(filtered) != 2 || filtered[0].ID != "c1" || filtered[1].ID != "c3" {
		t.Fatalf("retrieve.MMRFilter text-trigram dedup failed: %+v", filtered)
	}
	capped := retrieve.ApplyCharCapAndReorder(chunks, 60)
	if len(capped) == 0 {
		t.Fatal("retrieve.ApplyCharCapAndReorder should retain at least one chunk")
	}

	if s := idfScore(&chunk{terms: map[string]int{"=test": 1}}, []string{"=test"}, map[string]int{}, 10); math.IsInf(s, 0) || math.IsNaN(s) {
		t.Fatalf("idfScore must not return Inf/NaN when df[t]==0, got %v", s)
	}

	docs := []Document{{ID: "d1", Tenant: "t1", Title: "Safety", Body: "Quy định an toàn.", Status: "published"}}
	ix := NewMemoryIndex("t1", docs)
	docs[0].Title = "Mutated"
	if ix.docs[0].Title != "Safety" {
		t.Fatal("NewMemoryIndex must not alias caller docs slice")
	}
	pr := contracts.Principal{ID: "u1", TenantID: "t1", Kind: contracts.PrincipalUser, Roles: []string{"user"}}
	if ev, err := ix.Retrieve(context.Background(), pr, "an toàn", 0); err != nil || len(ev) != 0 {
		t.Fatalf("Retrieve with k<=0 must return empty slice without error, got %v, %v", ev, err)
	}

	cache := retrieve.NewRetrievalCache(time.Minute, 32)
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			q := fmt.Sprintf("query-%d", idx)
			k := retrieve.CacheKey(ctx, pr, q, 3)
			sc := retrieve.CacheScope(ctx, pr, 3)
			cache.PutWithVector("t1", k, sc, []float32{1, 0}, []contracts.Evidence{{ID: "e1"}}, contracts.RetrievalReport{})
			_, _, _ = cache.GetSemantic(sc, []float32{1, 0}, 0.95)
		}(i)
	}
	wg.Wait()
	cache.InvalidateTenant("t1")
}
