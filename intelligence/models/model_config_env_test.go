package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestServiceFromEnvLoadsAndValidatesModelParams(t *testing.T) {
	t.Setenv("EAIS_VISION_PROVIDER", ProtocolChat)
	t.Setenv("EAIS_VISION_BASE_URL", "https://gateway.example.com/v1")
	t.Setenv("EAIS_VISION_API_KEY", "test-key")
	t.Setenv("EAIS_VISION_MODEL", "vision-test-v1")
	t.Setenv("EAIS_VISION_MAX_TOKENS", "3072")
	t.Setenv("EAIS_VISION_TEMPERATURE", "0.25")
	t.Setenv("EAIS_VISION_REASONING_EFFORT", "low")
	t.Setenv("EAIS_VISION_MAX_RETRIES", "3")

	cfg := ServiceFromEnv("VISION")
	if cfg.MaxTokens != 3072 || cfg.ReasoningEffort != "low" || cfg.MaxRetries != 3 {
		t.Fatalf("unexpected ServiceFromEnv config: %+v", cfg)
	}
	if cfg.Temperature == nil || *cfg.Temperature != 0.25 {
		t.Fatalf("unexpected temperature: %v", cfg.Temperature)
	}
	v, err := NewVision(cfg)
	if err != nil {
		t.Fatalf("NewVision valid env: %v", err)
	}
	if v.MaxTokens != 3072 || v.ReasoningEffort != "low" || v.Temperature == nil || *v.Temperature != 0.25 {
		t.Fatalf("NewVision did not apply ENV params: %+v", v)
	}
}

func TestServiceConfigFailClosedOnInvalidEnvParams(t *testing.T) {
	t.Setenv("EAIS_VISION_PROVIDER", ProtocolChat)
	t.Setenv("EAIS_VISION_BASE_URL", "https://gateway.example.com/v1")
	t.Setenv("EAIS_VISION_API_KEY", "test-key")
	t.Setenv("EAIS_VISION_MODEL", "vision-test-v1")

	t.Setenv("EAIS_VISION_MAX_TOKENS", "not-a-number")
	if _, err := NewVision(ServiceFromEnv("VISION")); err == nil {
		t.Fatalf("expected error on invalid MAX_TOKENS")
	}

	t.Setenv("EAIS_VISION_MAX_TOKENS", "2048")
	t.Setenv("EAIS_VISION_TEMPERATURE", "3.5")
	if _, err := NewVision(ServiceFromEnv("VISION")); err == nil {
		t.Fatalf("expected error on out-of-range TEMPERATURE")
	}

	t.Setenv("EAIS_VISION_TEMPERATURE", "0.1")
	t.Setenv("EAIS_VISION_MAX_RETRIES", "99")
	if _, err := NewVision(ServiceFromEnv("VISION")); err == nil {
		t.Fatalf("expected error on out-of-range MAX_RETRIES")
	}
}

func TestVisionOmitsReasoningWhenEnvUnsetAndSendsWhenConfigured(t *testing.T) {
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenBody = nil
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"doc_type\":\"photo\",\"ocr_text\":\"OK\",\"visual_summary\":\"sample\",\"fields\":{},\"confidence\":\"high\"}"}}],"usage":{"prompt_tokens":10,"completion_tokens":10}}`))
	}))
	defer srv.Close()

	vUniversal, err := NewVision(ServiceConfig{
		Provider: ProtocolChat,
		BaseURL:  srv.URL,
		APIKey:   "k",
		Model:    "non-reasoning-vl",
	})
	if err != nil {
		t.Fatalf("NewVision universal: %v", err)
	}
	if _, err := vUniversal.Extract(context.Background(), "check", []contracts.Attachment{{
		Kind: contracts.MediaImage, Name: "a.png", URL: "https://cdn.example.com/a.png",
	}}); err != nil {
		t.Fatalf("Extract universal: %v", err)
	}
	if _, hasReasoning := seenBody["reasoning"]; hasReasoning {
		t.Fatalf("universal default MUST omit 'reasoning' field for non-reasoning models, got: %v", seenBody["reasoning"])
	}
	if seenBody["max_tokens"] != float64(2048) {
		t.Fatalf("expected universal fallback max_tokens=2048, got %v", seenBody["max_tokens"])
	}

	temp := 0.15
	vTuned, err := NewVision(ServiceConfig{
		Provider:        ProtocolChat,
		BaseURL:         srv.URL,
		APIKey:          "k",
		Model:           "reasoning-vl",
		MaxTokens:       3072,
		Temperature:     &temp,
		ReasoningEffort: "low",
	})
	if err != nil {
		t.Fatalf("NewVision tuned: %v", err)
	}
	if _, err := vTuned.Extract(context.Background(), "check", []contracts.Attachment{{
		Kind: contracts.MediaImage, Name: "a.png", URL: "https://cdn.example.com/a.png",
	}}); err != nil {
		t.Fatalf("Extract tuned: %v", err)
	}
	if seenBody["max_tokens"] != float64(3072) || seenBody["temperature"] != float64(0.15) {
		t.Fatalf("expected ENV-tuned max_tokens=3072 temperature=0.15, got %+v", seenBody)
	}
	if rm, ok := seenBody["reasoning"].(map[string]any); !ok || rm["effort"] != "low" {
		t.Fatalf("expected reasoning.effort=low when ENV configured, got %v", seenBody["reasoning"])
	}
}

func TestAudioAndRewriterForwardTemperatureAndReasoningEffort(t *testing.T) {
	var seenBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenBody = nil
		_ = json.NewDecoder(r.Body).Decode(&seenBody)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"transcript\":\"hello\",\"summary\":\"hi\",\"cau_hoi\":[\"hello\"]}"}}],"usage":{"prompt_tokens":5,"completion_tokens":5}}`))
	}))
	defer srv.Close()

	temp := 0.2
	aud, err := NewAudio(ServiceConfig{
		Provider:        ProtocolChat,
		BaseURL:         srv.URL,
		APIKey:          "k",
		Model:           "audio-model",
		MaxTokens:       1536,
		Temperature:     &temp,
		ReasoningEffort: "low",
	})
	if err != nil {
		t.Fatalf("NewAudio: %v", err)
	}
	if _, err := aud.Transcribe(context.Background(), contracts.Attachment{
		Kind: contracts.MediaAudio, Name: "a.mp3", DataURI: "data:audio/mp3;base64,SUQz",
	}); err != nil {
		t.Fatalf("Transcribe: %v", err)
	}
	if seenBody["max_tokens"] != float64(1536) || seenBody["temperature"] != float64(0.2) {
		t.Fatalf("expected audio max_tokens=1536 temperature=0.2, got %+v", seenBody)
	}
	if rm, ok := seenBody["reasoning"].(map[string]any); !ok || rm["effort"] != "low" {
		t.Fatalf("expected audio reasoning.effort=low, got %v", seenBody["reasoning"])
	}

	audUniversal, err := NewAudio(ServiceConfig{
		Provider: ProtocolChat,
		BaseURL:  srv.URL,
		APIKey:   "k",
		Model:    "audio-model",
	})
	if err != nil {
		t.Fatalf("NewAudio universal: %v", err)
	}
	if _, err := audUniversal.Transcribe(context.Background(), contracts.Attachment{
		Kind: contracts.MediaAudio, Name: "a.mp3", DataURI: "data:audio/mp3;base64,SUQz",
	}); err != nil {
		t.Fatalf("Transcribe universal: %v", err)
	}
	if _, hasReasoning := seenBody["reasoning"]; hasReasoning {
		t.Fatalf("universal audio MUST omit reasoning when unset, got %v", seenBody["reasoning"])
	}

	rw, err := NewRewriter(ServiceConfig{
		Provider:        ProtocolChat,
		BaseURL:         srv.URL,
		APIKey:          "k",
		Model:           "rewrite-model",
		MaxTokens:       768,
		Temperature:     &temp,
		ReasoningEffort: "low",
	})
	if err != nil {
		t.Fatalf("NewRewriter: %v", err)
	}
	if _, err := rw.Rewrite(context.Background(), RewriteRequest{Question: "hello"}); err != nil {
		t.Fatalf("Rewrite: %v", err)
	}
	if seenBody["max_tokens"] != float64(768) || seenBody["temperature"] != float64(0.2) {
		t.Fatalf("expected rewriter max_tokens=768 temperature=0.2, got %+v", seenBody)
	}
	if rm, ok := seenBody["reasoning"].(map[string]any); !ok || rm["effort"] != "low" {
		t.Fatalf("expected rewriter reasoning.effort=low, got %v", seenBody["reasoning"])
	}
}
