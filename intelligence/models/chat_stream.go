package models

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/platform/safenet"
)

var sharedStreamClient = safenet.NewClient(safenet.Options{Timeout: 0, MaxRedirects: 0})

func (m *Chat) StreamGenerate(ctx context.Context, req Request, onToken func(delta string)) (contracts.Draft, error) {
	system, user := req.Role, req.Question
	if !req.RawPrompt {
		system, user = systemFor(chatSystem, chatTags, req), packEvidence(req)
	}
	var reasoning *chatReasoning
	if eff := strings.TrimSpace(m.ReasoningEffort); eff != "" {
		reasoning = &chatReasoning{Effort: eff}
	}
	temp := m.Temperature
	if req.Temperature != nil {
		v := *req.Temperature
		temp = &v
	}
	maxTokens := m.MaxTokens
	if req.MaxTokens > 0 {
		maxTokens = req.MaxTokens
	}
	msgs := buildChatMessages(system, user)
	payload := struct {
		Model       string         `json:"model"`
		Provider    any            `json:"provider,omitempty"`
		MaxTokens   int            `json:"max_tokens,omitempty"`
		Temperature *float64       `json:"temperature,omitempty"`
		Reasoning   *chatReasoning `json:"reasoning,omitempty"`
		Stream      bool           `json:"stream"`
		Messages    []chatMessage  `json:"messages"`
	}{
		Model:       m.Model,
		Provider:    gatewayProviderValue(m.BaseURL, m.GatewayProvider),
		MaxTokens:   maxTokens,
		Temperature: temp,
		Reasoning:   reasoning,
		Stream:      true,
		Messages:    msgs,
	}
	rawBody, err := json.Marshal(payload)
	if err != nil {
		return contracts.Draft{}, err
	}
	endpoint := strings.TrimRight(m.BaseURL, "/") + "/chat/completions"
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(rawBody))
	if err != nil {
		return contracts.Draft{}, err
	}
	httpReq.Header.Set("Content-Type", "application/json")
	httpReq.Header.Set("Accept", "text/event-stream")
	httpReq.Header.Set("Authorization", "Bearer "+m.key())

	client := m.Client
	if client == nil {
		client = sharedStreamClient
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return contracts.Draft{}, contracts.Label(contracts.ThirdParty(m.Provider, contracts.KindUnavailable), err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		snippet, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return contracts.Draft{}, contracts.Label(contracts.ThirdParty(m.Provider, contracts.KindBadResponse),
			fmt.Errorf("stream HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(snippet))))
	}

	var full strings.Builder
	var usage contracts.Usage
	scanner := bufio.NewScanner(resp.Body)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		data := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if data == "" || data == "[DONE]" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens     int `json:"prompt_tokens"`
				CompletionTokens int `json:"completion_tokens"`
			} `json:"usage"`
		}
		if err := json.Unmarshal([]byte(data), &chunk); err != nil {
			continue
		}
		if chunk.Usage != nil {
			usage.InputTokens = chunk.Usage.PromptTokens
			usage.OutputTokens = chunk.Usage.CompletionTokens
		}
		if len(chunk.Choices) > 0 && chunk.Choices[0].Delta.Content != "" {
			delta := chunk.Choices[0].Delta.Content
			full.WriteString(delta)
			if onToken != nil {
				onToken(delta)
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return contracts.Draft{}, contracts.Label(contracts.ThirdParty(m.Provider, contracts.KindUnavailable), err)
	}
	text := full.String()
	if strings.TrimSpace(text) == "" {
		return contracts.Draft{}, contracts.Label(contracts.ThirdParty(m.Provider, contracts.KindBadResponse),
			fmt.Errorf("stream ended with empty content"))
	}
	return contracts.Draft{
		Text:  text,
		Model: m.Model,
		Usage: usage,
	}, nil
}
