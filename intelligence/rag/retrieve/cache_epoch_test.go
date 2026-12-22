package retrieve

import (
	"context"
	"strings"
	"testing"
)

func TestCacheEpochDigestFenceAndContextBoundaries(t *testing.T) {
	if got := DigestPrompt("   "); got != "" {
		t.Fatalf("blank prompt must yield empty digest, got %q", got)
	}
	d1 := DigestPrompt("system prompt v1")
	d2 := DigestPrompt("  system prompt v1  ")
	d3 := DigestPrompt("system prompt v2")
	if len(d1) != 16 || d1 != d2 || d1 == d3 {
		t.Fatalf("unexpected digests: d1=%q d2=%q d3=%q", d1, d2, d3)
	}

	if _, ok := CacheEpochFrom(nil); ok {
		t.Fatal("nil context must not return CacheEpoch")
	}
	if _, ok := CacheEpochFrom(context.Background()); ok {
		t.Fatal("background context must not return CacheEpoch")
	}

	e1 := CacheEpoch{PromptDigest: d1, CorpusVersion: "v1", ModelID: "m1"}
	e2 := CacheEpoch{PromptDigest: d3, CorpusVersion: "v2", ModelID: "m1"}
	ctx := WithCacheEpoch(context.Background(), e1)
	got, ok := CacheEpochFrom(ctx)
	if !ok || got.Signature() != e1.Signature() {
		t.Fatalf("CacheEpochFrom mismatch: got=%+v ok=%v", got, ok)
	}

	if fence := HistoryFenceDirective(e1, e1); fence != "" {
		t.Fatalf("unchanged epoch must emit empty fence, got %q", fence)
	}
	fence := HistoryFenceDirective(e1, e2)
	if !strings.Contains(fence, "<generation_fence") || !strings.Contains(fence, e1.Signature()) || !strings.Contains(fence, e2.Signature()) {
		t.Fatalf("expected generation fence with prev and cur signatures, got %q", fence)
	}
}
