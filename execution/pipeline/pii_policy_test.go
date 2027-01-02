package pipeline

import (
	"context"
	"testing"
)

func TestMaskPIIPartialKeepsFirstThreeAndLastThreeDigits(t *testing.T) {
	in := "Gọi số 035 3988 280 hoặc +84 912.345.678, CCCD 079203001234 nhé"
	got := MaskPIIPartial(in)
	want := "Gọi số 035****280 hoặc +8491*****678, CCCD 079******234 nhé"
	if got != want {
		t.Fatalf("MaskPIIPartial:\n got: %q\nwant: %q", got, want)
	}
}

func TestApplyBotPIIMaskRespectsRuntimeMode(t *testing.T) {
	in := "SĐT 035 3988 280"
	fullScrub := func(s string) (string, bool) { return "SĐT [REDACTED]", true }

	if got, changed := ApplyBotPIIMask(WithPIIMaskMode(context.Background(), PIIMaskPartial), in, fullScrub); !changed || got != "SĐT 035****280" {
		t.Fatalf("partial mode failed: got=%q changed=%v", got, changed)
	}
	if got, changed := ApplyBotPIIMask(WithPIIMaskMode(context.Background(), PIIMaskFull), in, fullScrub); !changed || got != "SĐT [REDACTED]" {
		t.Fatalf("full mode failed: got=%q changed=%v", got, changed)
	}
	if got, changed := ApplyBotPIIMask(WithPIIMaskMode(context.Background(), "strict"), in, fullScrub); !changed || got != "SĐT [REDACTED]" {
		t.Fatalf("strict mode must invoke fullScrub, not downgrade to partial: got=%q changed=%v", got, changed)
	}
	if got, changed := ApplyBotPIIMask(WithPIIMaskMode(context.Background(), PIIMaskOff), in, fullScrub); changed || got != in {
		t.Fatalf("off mode failed: got=%q changed=%v", got, changed)
	}
	roomPartial := MaskRoomText("Zalo 035 3988 280 key sk-1234567890abcdef", PIIMaskPartial, func(s string) string { return "[FULL]" })
	if roomPartial != "Zalo 035****280 key [SECRET_REDACTED]" {
		t.Fatalf("MaskRoomText partial failed: got=%q", roomPartial)
	}
	roomOff := MaskRoomText("Zalo 035 3988 280 key sk-1234567890abcdef", PIIMaskOff, func(s string) string { return "[FULL]" })
	if roomOff != "Zalo 035 3988 280 key [SECRET_REDACTED]" {
		t.Fatalf("MaskRoomText off must keep phone but still redact secrets: got=%q", roomOff)
	}
}
