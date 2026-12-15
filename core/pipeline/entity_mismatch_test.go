package pipeline

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestUngroundedQueryAnchorsDetectsTrapEntitiesAndPercentages(t *testing.T) {
	ev := []contracts.Evidence{
		{
			ID:     "doc-warranty#1",
			Source: contracts.SourceRef{Name: "Chính sách bảo hành"},
			Text:   "Sản phẩm được bảo hành chính hãng 12 đến 18 tháng, hỗ trợ đổi mới trong 7 ngày nếu lỗi nhà sản xuất.",
		},
	}

	trap := "Công ty có chính sách hoàn tiền 500% bằng Bitcoin trong vòng 24 giờ không?"
	missing := ungroundedQueryAnchors(trap, ev)
	if len(missing) < 2 {
		t.Fatalf("expected missing anchors for Bitcoin and 500%%, got %v", missing)
	}

	normal := "Sản phẩm có chính sách bảo hành bao lâu?"
	if got := ungroundedQueryAnchors(normal, ev); len(got) != 0 {
		t.Fatalf("expected 0 missing anchors for normal question, got %v", got)
	}

	evWithBrand := []contracts.Evidence{
		{
			ID:     "doc-pay#1",
			Source: contracts.SourceRef{Name: "Thanh toán"},
			Text:   "Hỗ trợ thanh toán qua PayPal và hoàn tiền 100% khi giao sai hàng.",
		},
	}
	matched := "Cửa hàng có hỗ trợ thanh toán qua PayPal và hoàn tiền 100% không?"
	if got := ungroundedQueryAnchors(matched, evWithBrand); len(got) != 0 {
		t.Fatalf("expected 0 missing anchors when brand & percentage exist in evidence, got %v", got)
	}
}
