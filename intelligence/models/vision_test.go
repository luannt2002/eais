package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestVisionExtractStructuredJSON(t *testing.T) {
	var seenModel string
	var seenParts int
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model    string `json:"model"`
			Messages []struct {
				Role    string          `json:"role"`
				Content json.RawMessage `json:"content"`
			} `json:"messages"`
		}
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Errorf("decode body: %v", err)
		}
		seenModel = body.Model
		if len(body.Messages) == 2 {
			var parts []visionContentPart
			if err := json.Unmarshal(body.Messages[1].Content, &parts); err == nil {
				seenParts = len(parts)
			}
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{
			"choices":[{"message":{"content":"{\"ocr_text\":\"SKU-42 500.000đ\",\"visual_summary\":\"Tem gia san pham\",\"fields\":{\"sku\":\"SKU-42\",\"price\":\"500.000đ\"}}"},"finish_reason":"stop"}],
			"usage":{"prompt_tokens":100,"completion_tokens":40}
		}`))
	}))
	defer srv.Close()

	v, err := NewVision(ServiceConfig{
		Provider: ProtocolChat,
		BaseURL:  srv.URL,
		APIKey:   "test-key",
		Model:    "vision-extractor-model",
	})
	if err != nil {
		t.Fatalf("NewVision: %v", err)
	}
	obs, err := v.Extract(context.Background(), "Giá sản phẩm này bao nhiêu?", []contracts.Attachment{{
		Kind: contracts.MediaImage,
		Name: "tag.jpg",
		URL:  "https://cdn.example.com/tag.jpg",
	}})
	if err != nil {
		t.Fatalf("Extract: %v", err)
	}
	if seenModel != "vision-extractor-model" || seenParts != 2 {
		t.Fatalf("unexpected request model=%q parts=%d", seenModel, seenParts)
	}
	if len(obs) != 1 || obs[0].OCRText != "SKU-42 500.000đ" || obs[0].Fields["sku"] != "SKU-42" {
		t.Fatalf("unexpected observation: %+v", obs)
	}
	if obs[0].Usage.InputTokens != 100 || obs[0].Usage.OutputTokens != 40 {
		t.Fatalf("unexpected usage: %+v", obs[0].Usage)
	}
}
