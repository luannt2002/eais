package models

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestAudioTranscribeParsesJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"{\"transcript\":\"Báo giá gói Pro 2.500.000đ\",\"summary\":\"Khách hỏi báo giá gói Pro\"}"}}],
			"usage":{"prompt_tokens":120,"completion_tokens":30}
		}`))
	}))
	defer srv.Close()

	a, err := NewAudio(ServiceConfig{
		Provider: ProtocolChat,
		BaseURL:  srv.URL,
		APIKey:   "test-key",
		Model:    "omni-audio",
	})
	if err != nil {
		t.Fatalf("NewAudio: %v", err)
	}
	obs, err := a.Transcribe(context.Background(), contracts.Attachment{
		Kind:     contracts.MediaAudio,
		Name:     "voice.wav",
		MIMEType: "audio/wav",
		DataURI:  "data:audio/wav;base64,UklGRg==",
	})
	if err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if obs.Kind != contracts.MediaAudio || obs.OCRText != "Báo giá gói Pro 2.500.000đ" || obs.VisualSummary != "Khách hỏi báo giá gói Pro" {
		t.Fatalf("unexpected observation: %+v", obs)
	}
	if obs.Usage.InputTokens != 120 || obs.Usage.OutputTokens != 30 {
		t.Fatalf("unexpected usage: %+v", obs.Usage)
	}
}
