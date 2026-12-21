package models

import (
	"context"
	"os"
	"testing"
	"time"
)

func benchHistory() []Turn {
	ans := "Theo số liệu đã đối soát, kỳ này được tổng hợp từ nhiều nguồn khác nhau gồm bảng chấm công, phiếu xuất kho và biên bản nghiệm thu. " +
		"Các khoản chênh lệch nhỏ hơn ngưỡng cho phép đã được bỏ qua, những khoản còn lại được liệt kê chi tiết theo từng hạng mục và từng đơn vị phụ trách để tiện theo dõi."
	return []Turn{
		{Question: "Cho tôi doanh thu tối đa 12 triệu mỗi khoản trong tuần này", Answer: ans},
		{Question: "Chi tiết khoản lớn nhất là gì", Answer: ans},
		{Question: "Ai phụ trách khoản đó", Answer: ans},
	}
}

func TestLivePromptTokensBriefVersusHistory(t *testing.T) {
	if os.Getenv("EAIS_LIVE_TOKEN_BENCH") != "1" {
		t.Skip("đặt EAIS_LIVE_TOKEN_BENCH=1 và EAIS_ANSWER_* để đo prompt_tokens thật")
	}
	cfg := ServiceFromEnv("ANSWER")
	rw, err := NewRewriter(cfg)
	if err != nil {
		t.Fatal(err)
	}
	q := "còn tháng trước thì sao?"
	cases := []struct {
		name string
		req  RewriteRequest
	}{
		{"baseline-3-turns", RewriteRequest{Question: q, History: benchHistory()}},
		{"brief+1-turn", RewriteRequest{Question: q, History: benchHistory()[2:], Brief: []string{"amount_vnd: 12000000", "time_range: 2026-12-21"}}},
		{"brief-only", RewriteRequest{Question: q, Brief: []string{"amount_vnd: 12000000", "time_range: 2026-12-21"}}},
		{"no-history-no-brief", RewriteRequest{Question: q}},
	}
	for _, c := range cases {
		total, n := 0, 0
		for i := 0; i < 3; i++ {
			ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
			_, u, err := rw.chat.completeWith(ctx, rewriteSystem, packRewrite(c.req), nil, 8)
			cancel()
			if u.InputTokens > 0 {
				total += u.InputTokens
				n++
			} else {
				t.Logf("%s run %d không có usage: %v", c.name, i+1, err)
			}
		}
		if n == 0 {
			t.Logf("%s: không đo được", c.name)
			continue
		}
		t.Logf("%s: prompt_tokens(provider)=%.1f (n=%d) prompt_chars=%d", c.name, float64(total)/float64(n), n, len([]rune(rewriteSystem+packRewrite(c.req))))
	}
}
