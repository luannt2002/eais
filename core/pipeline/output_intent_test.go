package pipeline

import (
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestInferRequestedOutput(t *testing.T) {
	cases := map[string]contracts.OutputKind{
		"Tạo cho tôi một video giới thiệu liệu trình triệt lông":    contracts.OutputVideo,
		"Tạo video clip quảng cáo dịch vụ trị mụn và xuất file MP4": contracts.OutputVideo,
		"tao anh poster khuyen mai":           contracts.OutputImage,
		"xuat bang gia ra file excel":         contracts.OutputFile,
		"video này giá bao nhiêu":             "",
		"tri mun gia bnhiu":                   "",
		"Spa mình có những nhóm dịch vụ nào?": "",
		"Anh muốn kiểm tra để biết kho xuất của EX-03 hôm nay là bao nhiêu?": "",
	}
	for text, want := range cases {
		if got := inferRequestedOutput(text); got != want {
			t.Errorf("%q: got %q want %q", text, got, want)
		}
	}
}

func TestRequestedOutputPrefersExplicitField(t *testing.T) {
	req := contracts.AskRequest{Text: "tao video", RequestedOutput: contracts.OutputImage}
	if got := requestedOutputOf(req); got != contracts.OutputImage {
		t.Fatalf("got %q", got)
	}
}
