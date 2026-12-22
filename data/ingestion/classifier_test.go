package ingestion

import (
	"context"
	"testing"
	"time"

	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/internal/packloader"
)

func TestMessageClassifierNegationAwareAndDI(t *testing.T) {
	sm := SourceMap{ResendWindowMinutes: 15}
	if got := sm.EffectiveResendWindow(); got != 15*time.Minute {
		t.Fatalf("expected 15m, got %v", got)
	}

	rt, err := packloader.Load("../../internal/testkit/pack")
	if err != nil {
		t.Fatalf("load pack: %v", err)
	}
	cls := NewRuleMessageClassifier([]string{"dự kiến", "kế hoạch"}, []string{"đính chính", "sửa lại"})
	c := &conformer{
		ctx:        context.Background(),
		rt:         rt,
		classifier: cls,
		dedup:      NewDeduplicator(15 * time.Minute),
	}
	day := time.Date(2026, 10, 10, 0, 0, 0, 0, rt.Location)

	if _, _, _, reason, _ := c.freeText("Dự kiến ngày mai cấp máy 03 500 L", "an", day); reason != ReasonPlanMessage {
		t.Fatalf("expected %s, got %q", ReasonPlanMessage, reason)
	}
	if _, _, _, reason, _ := c.freeText("Đính chính máy 03 hôm nay 450 L", "an", day); reason != ReasonCorrectionMessage {
		t.Fatalf("expected %s, got %q", ReasonCorrectionMessage, reason)
	}

	normNeg := rt.Normalizer.Normalize("Hôm nay không phải dự kiến mà đã cấp thật 500 L", normalization.Options{Now: day})
	if got := cls.Classify(normNeg); got.Kind != KindOccurred {
		t.Fatalf("negated plan phrase must be KindOccurred, got %+v", got)
	}
}
