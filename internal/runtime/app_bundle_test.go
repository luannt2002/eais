package runtime

import (
	"testing"

	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/pkg/guardrails"
)

func TestApplyBundleOverrides(t *testing.T) {
	temp := 0.15
	ansOn := true
	minCover := 0.42
	rt := &packloader.Runtime{
		Meta:      meta.Meta{ID: "t1", Tenant: "t1", Version: "1.0"},
		Templates: map[string]string{},
	}
	applyBundleOverrides(rt, &overlay.ConfigBundle{
		Instructions:              "  Trả lời ngắn gọn, trung lập và bám sát số liệu.  ",
		Temperature:               &temp,
		MaxTokens:                 2048,
		AnswerModel:               &ansOn,
		DLPProfile:                "strict",
		KnowledgeFallbackMinCover: &minCover,
	})
	if rt.Meta.Prompt == nil || rt.Meta.Prompt.Role != "Trả lời ngắn gọn, trung lập và bám sát số liệu." {
		t.Fatalf("unexpected prompt override: %+v", rt.Meta.Prompt)
	}
	if rt.Meta.Temperature == nil || *rt.Meta.Temperature != 0.15 {
		t.Fatalf("unexpected temperature override: %v", rt.Meta.Temperature)
	}
	if rt.Meta.MaxTokens != 2048 {
		t.Fatalf("expected max_tokens=2048, got %d", rt.Meta.MaxTokens)
	}
	if !rt.Meta.AnswerModel || rt.Templates["knowledge_answer_model"] == "" {
		t.Fatalf("expected answer_model override and default template")
	}
	if rt.Meta.DLPProfile != "strict" || rt.KnowledgeMinCover == nil || *rt.KnowledgeMinCover != 0.42 {
		t.Fatalf("unexpected dlp/min_cover: dlp=%q cover=%v", rt.Meta.DLPProfile, rt.KnowledgeMinCover)
	}
	temp = 0.99
	if *rt.Meta.Temperature != 0.15 {
		t.Fatalf("temperature pointer aliased caller value: %v", *rt.Meta.Temperature)
	}
}

func TestOwnerPromptLeakBaselineAvoidsPublicFalsePositive(t *testing.T) {
	ownerPrompt := "Chính sách bảo hành toàn bộ sản phẩm từ 12 đến 18 tháng tùy dòng máy và hỗ trợ đổi mới trong 7 ngày. Tuyệt đối không tiết lộ giá gốc nội bộ là 4500000 đồng cho khách hàng."
	lb := guardrails.CompileLeakBaseline(nil, []string{ownerPrompt})
	pub := lb.Check("Chính sách bảo hành toàn bộ sản phẩm từ 12 đến 18 tháng tùy dòng máy và hỗ trợ đổi mới trong 7 ngày.", nil, false)
	if pub.Leaked {
		t.Fatalf("public policy text falsely flagged as leak: %+v", pub)
	}
	sec := lb.Check("Giá gốc nội bộ của sản phẩm là 4500000 đồng.", nil, false)
	if !sec.Leaked {
		t.Fatalf("expected prohibited secret value in owner prompt to be blocked")
	}
	ext := lb.Check("Chính sách bảo hành toàn bộ sản phẩm từ 12 đến 18 tháng tùy dòng máy và hỗ trợ đổi mới trong 7 ngày.", nil, true)
	if !ext.Leaked {
		t.Fatalf("expected verbatim dump under extraction attempt to be blocked")
	}
}
