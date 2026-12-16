package models

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

type stubTierGateway struct {
	name    string
	refused bool
	err     error
	calls   int
}

func (s *stubTierGateway) Generate(_ context.Context, _ Request) (contracts.Draft, error) {
	s.calls++
	if s.err != nil {
		return contracts.Draft{}, s.err
	}
	return contracts.Draft{Model: s.name, Text: "ok from " + s.name, Refused: s.refused}, nil
}

func TestTieredGatewayRoutesSimpleToFastAndComplexToStrong(t *testing.T) {
	fast := &stubTierGateway{name: "fast-mini"}
	strong := &stubTierGateway{name: "strong-pro"}
	gw := &TieredGateway{Fast: fast, Strong: strong}

	simple := Request{
		Question: "Gia tri mun bao nhieu?",
		Evidence: []contracts.Evidence{{ID: "e1", Text: "Tri mun: 500.000 VND", Confidence: 0.91}},
	}
	d, err := gw.Generate(context.Background(), simple)
	if err != nil || d.Model != "fast-mini" || !d.FastTier || fast.calls != 1 || strong.calls != 0 {
		t.Fatalf("expected fast tier, got draft=%+v err=%v fast=%d strong=%d", d, err, fast.calls, strong.calls)
	}

	forced := simple
	forced.ForceStrong = true
	d, err = gw.Generate(context.Background(), forced)
	if err != nil || d.Model != "strong-pro" || d.FastTier || strong.calls != 1 {
		t.Fatalf("expected ForceStrong to bypass fast tier, got draft=%+v err=%v", d, err)
	}
	strong.calls = 0

	multiChunk := Request{
		Question: "So sanh 3 goi lieu trinh",
		Evidence: []contracts.Evidence{
			{ID: "e1", Text: "Goi A", Confidence: 0.9},
			{ID: "e2", Text: "Goi B", Confidence: 0.88},
			{ID: "e3", Text: "Goi C", Confidence: 0.85},
		},
	}
	d, err = gw.Generate(context.Background(), multiChunk)
	if err != nil || d.Model != "strong-pro" || strong.calls != 1 {
		t.Fatalf("expected escalation to strong for 3+ chunks, got draft=%+v err=%v", d, err)
	}

	lowConf := Request{
		Question: "Chinh sach hoan tien",
		Evidence: []contracts.Evidence{{ID: "e1", Text: "Hoan tien 7 ngay", Confidence: 0.55}},
	}
	d, err = gw.Generate(context.Background(), lowConf)
	if err != nil || d.Model != "strong-pro" || strong.calls != 2 {
		t.Fatalf("expected escalation to strong for low confidence, got draft=%+v err=%v", d, err)
	}

	largeCtx := Request{
		Question: "Tom tat bang gia",
		Evidence: []contracts.Evidence{{ID: "e1", Text: strings.Repeat("a", 4000), Confidence: 0.95}},
	}
	d, err = gw.Generate(context.Background(), largeCtx)
	if err != nil || d.Model != "strong-pro" || strong.calls != 3 {
		t.Fatalf("expected escalation to strong for large context, got draft=%+v err=%v", d, err)
	}
}

func TestTieredGatewayEscalatesOnFastFailureOrRefusal(t *testing.T) {
	fast := &stubTierGateway{name: "fast-mini", err: errors.New("rate limited")}
	strong := &stubTierGateway{name: "strong-pro"}
	gw := &TieredGateway{Fast: fast, Strong: strong}

	req := Request{
		Question: "Gia dich vu",
		Evidence: []contracts.Evidence{{ID: "e1", Text: "Dich vu A: 100k", Confidence: 0.92}},
	}
	d, err := gw.Generate(context.Background(), req)
	if err != nil || d.Model != "strong-pro" || fast.calls != 1 || strong.calls != 1 {
		t.Fatalf("expected fallback to strong on fast error, got draft=%+v err=%v", d, err)
	}

	fast.err = nil
	fast.refused = true
	d, err = gw.Generate(context.Background(), req)
	if err != nil || d.Model != "strong-pro" || strong.calls != 2 {
		t.Fatalf("expected escalation to strong on fast refusal, got draft=%+v err=%v", d, err)
	}
}

func TestTieredGatewayRawPromptRouting(t *testing.T) {
	fast := &stubTierGateway{name: "fast-mini"}
	strong := &stubTierGateway{name: "strong-pro"}
	gw := &TieredGateway{Fast: fast, Strong: strong}

	d, err := gw.Generate(context.Background(), Request{
		Question:  "SELECT COUNT(*) FROM bot",
		RawPrompt: true,
	})
	if err != nil || d.Model != "fast-mini" || !d.FastTier || fast.calls != 1 {
		t.Fatalf("expected compact RawPrompt to use fast tier, got draft=%+v err=%v", d, err)
	}

	d, err = gw.Generate(context.Background(), Request{
		Question:    "SELECT COUNT(*) FROM bot",
		RawPrompt:   true,
		ForceStrong: true,
	})
	if err != nil || d.Model != "strong-pro" || d.FastTier || strong.calls != 1 {
		t.Fatalf("expected ForceStrong RawPrompt to use strong tier, got draft=%+v err=%v", d, err)
	}

	d, err = gw.Generate(context.Background(), Request{
		Question:  strings.Repeat("x", DefaultMaxFastContextRunes+1),
		RawPrompt: true,
	})
	if err != nil || d.Model != "strong-pro" || d.FastTier || strong.calls != 2 {
		t.Fatalf("expected oversized RawPrompt to escalate to strong tier, got draft=%+v err=%v", d, err)
	}
}
