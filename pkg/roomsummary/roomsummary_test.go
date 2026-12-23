package roomsummary

import (
	"fmt"
	"strings"
	"testing"
)

func TestFoldKeepsCustomerStatementsOnly(t *testing.T) {
	out := Fold("", []Message{
		{Role: "user", Text: "Mình muốn tư vấn gói trị mụn, ngân sách 5 triệu"},
		{Role: "assistant", Text: "Gói trị mụn giá 3.000.000đ"},
		{Role: "user", Text: "Da mình nhạy cảm"},
	}, 0)
	if !strings.Contains(out, "ngân sách 5 triệu") || !strings.Contains(out, "Da mình nhạy cảm") {
		t.Fatalf("expected customer statements, got %q", out)
	}
	if strings.Contains(out, "3.000.000") {
		t.Fatalf("assistant answers must not be summarized, got %q", out)
	}
}

func TestFoldMergesAndDeduplicates(t *testing.T) {
	first := Fold("", []Message{{Role: "user", Text: "Tôi quan tâm triệt lông nách"}}, 0)
	second := Fold(first, []Message{
		{Role: "user", Text: "tôi quan tâm triệt lông nách"},
		{Role: "user", Text: "Có làm cuối tuần không"},
	}, 0)
	if strings.Count(strings.ToLower(second), "triệt lông nách") != 1 {
		t.Fatalf("expected deduplicated merge, got %q", second)
	}
	if !strings.Contains(second, "cuối tuần") {
		t.Fatalf("expected new statement merged, got %q", second)
	}
}

func TestFoldBoundedDropsOldestFirst(t *testing.T) {
	var msgs []Message
	for i := 0; i < 200; i++ {
		msgs = append(msgs, Message{Role: "user", Text: fmt.Sprintf("Khách nói điều số %03d về nhu cầu riêng", i)})
	}
	out := Fold("", msgs, 400)
	if len([]rune(out)) > 450 {
		t.Fatalf("summary exceeded bound: %d runes", len([]rune(out)))
	}
	if strings.Contains(out, "số 000") || !strings.Contains(out, "số 199") {
		t.Fatalf("expected oldest dropped and newest kept, got %q", out)
	}
}

func TestFoldIgnoresTinyAndTruncatesLong(t *testing.T) {
	out := Fold("", []Message{
		{Role: "user", Text: "ok"},
		{Role: "user", Text: strings.Repeat("dài ", 200)},
	}, 0)
	if strings.Contains(out, "- ok") {
		t.Fatalf("tiny statements should be ignored, got %q", out)
	}
	if !strings.Contains(out, "…") {
		t.Fatalf("long statements should be truncated, got %q", out)
	}
}

func TestFoldAnchorsReferentialReplyWithoutLeakingPrices(t *testing.T) {
	out := Fold("", []Message{
		{Role: "user", Text: "Tư vấn cho mình gói chăm sóc da"},
		{Role: "assistant", Text: "Gói VIP Chăm Sóc Da Chuyên Sâu giá 5.000.000đ gồm 10 buổi."},
		{Role: "user", Text: "Lưu gói đó nhé", Timestamp: "2026-12-23T15:10:00Z"},
	}, 0)
	if !strings.Contains(out, "Lưu gói đó nhé") {
		t.Fatalf("expected user referential reply kept, got %q", out)
	}
	if !strings.Contains(out, "Gói VIP Chăm Sóc Da Chuyên Sâu") {
		t.Fatalf("expected safe topic anchor from assistant reply, got %q", out)
	}
	if strings.Contains(out, "5.000.000") || strings.Contains(out, "10 buổi") {
		t.Fatalf("prices/numbers from assistant must NEVER leak into summary, got %q", out)
	}
	if !strings.Contains(out, "[Chặng 23/12 15:10]") {
		t.Fatalf("expected epoch header preserved, got %q", out)
	}
}

func TestFoldFormatsEpochTimeRangeHeader(t *testing.T) {
	msgs := []Message{
		{
			Role:      "user",
			Text:      "Mình cần tìm sản phẩm phù hợp cho cửa hàng",
			Timestamp: "2026-12-20T09:00:00Z",
		},
		{
			Role:      "user",
			Text:      "Cho mình xem thêm chính sách giao hàng",
			Timestamp: "2026-12-23T15:00:00Z",
		},
	}
	out := Fold("", msgs, 500)
	if !strings.Contains(out, "[Chặng 20/12 09:00–23/12 15:00]") {
		t.Fatalf("expected epoch time range header, got %q", out)
	}
}
