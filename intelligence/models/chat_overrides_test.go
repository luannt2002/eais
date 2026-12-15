package models

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/luannt2002/eais/core/contracts"
)

func TestChatGeneratePerRequestOverrides(t *testing.T) {
	var got struct {
		MaxTokens   int           `json:"max_tokens"`
		Temperature *float64      `json:"temperature"`
		Messages    []chatMessage `json:"messages"`
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode request: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"answer\":\"OK\",\"evidence_ids\":[\"e1\"]}"},"finish_reason":"stop"}]}`))
	}))
	defer srv.Close()

	defaultTemp := 0.7
	reqTemp := 0.12
	chat := &Chat{
		BaseURL:     srv.URL,
		APIKey:      "test-key",
		Model:       "test-model",
		MaxTokens:   4096,
		Temperature: &defaultTemp,
	}
	_, err := chat.Generate(context.Background(), Request{
		Question:    "Chính sách bảo hành?",
		Evidence:    []contracts.Evidence{{ID: "e1", Text: "Bảo hành 12 tháng"}},
		Role:        "Giọng điệu tư vấn doanh nghiệp chuyên nghiệp.",
		Temperature: &reqTemp,
		MaxTokens:   1024,
	})
	if err != nil {
		t.Fatalf("Generate failed: %v", err)
	}
	if got.Temperature == nil || *got.Temperature != 0.12 {
		t.Fatalf("expected temperature=0.12, got %v", got.Temperature)
	}
	if got.MaxTokens != 1024 {
		t.Fatalf("expected max_tokens=1024, got %d", got.MaxTokens)
	}
	if len(got.Messages) == 0 || !strings.Contains(got.Messages[0].Content, "Giọng điệu tư vấn doanh nghiệp chuyên nghiệp.") {
		t.Fatalf("expected tenant role instructions in system prompt, got %+v", got.Messages)
	}
}
