package ingestion

import (
	"context"
	"encoding/base64"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestAttachmentExtractorDataURIAndSSRFGuard(t *testing.T) {
	ext := NewAttachmentExtractor()

	rawText := "Bảng giá sản phẩm SP-900: 899.000đ"
	obs, err := ext.ExtractFile(context.Background(), contracts.Attachment{
		Kind:     contracts.MediaFile,
		Name:     "bang_gia.txt",
		MIMEType: "text/plain",
		DataURI:  "data:text/plain;base64," + base64.StdEncoding.EncodeToString([]byte(rawText)),
	})
	if err != nil {
		t.Fatalf("ExtractFile txt: %v", err)
	}
	if obs.Model != "plain_text" || obs.OCRText != rawText {
		t.Fatalf("unexpected obs: %+v", obs)
	}

	_, err = ext.ExtractFile(context.Background(), contracts.Attachment{
		Kind: contracts.MediaFile,
		Name: "secret.txt",
		URL:  "https://127.0.0.1/internal",
	})
	if err == nil || !strings.Contains(err.Error(), "tường lửa egress") {
		t.Fatalf("expected SSRF egress block, got: %v", err)
	}
}
