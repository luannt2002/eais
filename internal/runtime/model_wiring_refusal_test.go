package runtime

import (
	"context"
	"testing"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/models"
)

type stubGateway struct {
	draft contracts.Draft
	err   error
}

func (s stubGateway) Generate(_ context.Context, _ models.Request) (contracts.Draft, error) {
	return s.draft, s.err
}

func TestAnswerFallback_UnboundNegativeRefusalReturnsRefused(t *testing.T) {
	fb := AnswerFallback{
		Model: stubGateway{
			draft: contracts.Draft{
				Model: "test-llm",
				Text:  "Tài liệu không có thông tin về hạng mục này.",
				Claims: []contracts.Claim{
					{Text: "Tài liệu không có thông tin về hạng mục này.", EvidenceIDs: nil},
				},
			},
		},
		Budget: 5 * time.Second,
	}
	ev := []contracts.Evidence{{ID: "doc#1", Text: "| Item | Price |\n| A | 100 |"}}
	got, err := fb.Generate(context.Background(), models.Request{Question: "Có hạng mục Z không?", Evidence: ev})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !got.Refused {
		t.Fatalf("expected Refused=true instead of raw extractive dump, got %+v", got)
	}
	if got.Text != "" {
		t.Fatalf("expected empty text on refusal, got %q", got.Text)
	}
}

func TestAnswerFallback_UnboundAffirmativeStillFallsBackToExtractive(t *testing.T) {
	fb := AnswerFallback{
		Model: stubGateway{
			draft: contracts.Draft{
				Model: "test-llm",
				Text:  "Lập biên bản trong 24 giờ.",
				Claims: []contracts.Claim{
					{Text: "Lập biên bản trong 24 giờ.", EvidenceIDs: nil},
				},
			},
		},
		Budget: 5 * time.Second,
	}
	ev := []contracts.Evidence{{ID: "doc#1", Text: "Quy trình chuẩn: lập biên bản trong 24 giờ."}}
	got, err := fb.Generate(context.Background(), models.Request{Question: "Quy trình thế nào?", Evidence: ev})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if got.Refused {
		t.Fatalf("affirmative unbound draft must NOT be treated as Refused, got %+v", got)
	}
}

func TestAnswerFallback_ClarifyAndHandoffPassThroughWithoutExtractiveDump(t *testing.T) {
	ev := []contracts.Evidence{{ID: "doc#1", Text: "| Item | Price |\n| A | 100 |"}}
	for _, action := range []string{contracts.DraftActionClarify, contracts.DraftActionHandoff} {
		fb := AnswerFallback{
			Model: stubGateway{
				draft: contracts.Draft{
					Model:  "test-llm",
					Action: action,
					Text:   "Dạ anh/chị cho em xin thêm thông tin hoặc SĐT/Zalo để hỗ trợ chính xác ạ.",
				},
			},
			Budget: 5 * time.Second,
		}
		got, err := fb.Generate(context.Background(), models.Request{Question: "Mình muốn đặt sỉ 150 cái", Evidence: ev})
		if err != nil {
			t.Fatalf("action=%s unexpected error: %v", action, err)
		}
		if got.Action != action || got.Refused || got.Verbatim {
			t.Fatalf("action=%s must pass through cleanly without extractive dump, got %+v", action, got)
		}
	}
}
