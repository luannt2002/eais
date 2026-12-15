package httpapi

import (
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

func TestVerifiedAnswerCacheHonorsS9AndIsolation(t *testing.T) {
	c := newVerifiedAnswerCache(16)
	now := time.Now()
	p1 := contracts.Principal{TenantID: "t1", Roles: []string{"admin"}}
	p2 := contracts.Principal{TenantID: "t2", Roles: []string{"admin"}}
	k1 := answerCacheKey(p1, "dv1", "pv1", "cfg1", "Cân treo HZ 3 tấn giá bao nhiêu?")
	k2 := answerCacheKey(p2, "dv1", "pv1", "cfg1", "Cân treo HZ 3 tấn giá bao nhiêu?")
	kNewDV := answerCacheKey(p1, "dv2", "pv1", "cfg1", "Cân treo HZ 3 tấn giá bao nhiêu?")
	kNewCfg := answerCacheKey(p1, "dv1", "pv1", "cfg2", "Cân treo HZ 3 tấn giá bao nhiêu?")

	good := contracts.AskResponse{
		Outcome: contracts.OutcomeResolved,
		Answer:  "3.350.000",
		Verdict: contracts.Verdict{Pass: true},
	}
	bad := contracts.AskResponse{
		Outcome: contracts.OutcomeInsufficientEvidence,
		Answer:  "no",
		Verdict: contracts.Verdict{Pass: true},
	}

	c.Put("t1", k1, good, time.Minute, now)
	c.Put("t2", k2, bad, time.Minute, now)
	c.Put("t2", answerCacheKey(p2, "dv1", "pv1", "cfg1", "Câu hỏi khác"), good, time.Minute, now)

	if got, ok := c.Get(k1, now.Add(10*time.Second)); !ok || got.Answer != "3.350.000" {
		t.Fatalf("expected cache hit for k1, got ok=%v ans=%q", ok, got.Answer)
	}
	if _, ok := c.Get(k2, now.Add(10*time.Second)); ok {
		t.Fatal("non-RESOLVED response must never be cached")
	}
	if _, ok := c.Get(kNewDV, now.Add(10*time.Second)); ok {
		t.Fatal("data_version change must invalidate cache key")
	}
	if _, ok := c.Get(kNewCfg, now.Add(10*time.Second)); ok {
		t.Fatal("config_hash change must invalidate cache key immediately")
	}
	if _, ok := c.Get(k1, now.Add(2*time.Minute)); ok {
		t.Fatal("expired entry must miss")
	}

	c.Put("t1", k1, good, time.Minute, now)
	k2Other := answerCacheKey(p2, "dv1", "pv1", "cfg1", "Câu hỏi khác")
	c.InvalidateTenant("t1")
	if _, ok := c.Get(k1, now.Add(10*time.Second)); ok {
		t.Fatal("InvalidateTenant(t1) must evict t1 entries")
	}
	if _, ok := c.Get(k2Other, now.Add(10*time.Second)); !ok {
		t.Fatal("InvalidateTenant(t1) must not evict t2 entries")
	}
}
