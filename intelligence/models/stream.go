package models

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"github.com/luannt2002/eais/core/contracts"
)

type streamExtractState int

const (
	extractScanAnswerKey streamExtractState = iota
	extractScanColon
	extractScanOpenQuote
	extractInAnswerString
	extractDone
)

type jsonAnswerStreamExtractor struct {
	state      streamExtractState
	buf        strings.Builder
	escaped    bool
	inUnicode  bool
	unicodeHex [4]byte
	unicodeLen int
	pendingHi  rune
}

func (e *jsonAnswerStreamExtractor) Feed(chunk string) string {
	if e.state == extractDone || chunk == "" {
		return ""
	}
	var out strings.Builder
	for i := 0; i < len(chunk); i++ {
		ch := chunk[i]
		switch e.state {
		case extractScanAnswerKey:
			e.buf.WriteByte(ch)
			s := e.buf.String()
			if strings.HasSuffix(s, `"answer"`) {
				e.state = extractScanColon
				e.buf.Reset()
			} else if len(s) > 64 {
				tail := s[len(s)-16:]
				e.buf.Reset()
				e.buf.WriteString(tail)
			}
		case extractScanColon:
			if ch == ':' {
				e.state = extractScanOpenQuote
			} else if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' {
				e.state = extractScanAnswerKey
			}
		case extractScanOpenQuote:
			if ch == '"' {
				e.state = extractInAnswerString
			} else if ch != ' ' && ch != '\t' && ch != '\n' && ch != '\r' {
				e.state = extractDone
			}
		case extractInAnswerString:
			if e.inUnicode {
				e.unicodeHex[e.unicodeLen] = ch
				e.unicodeLen++
				if e.unicodeLen == 4 {
					v, err := strconv.ParseUint(string(e.unicodeHex[:]), 16, 16)
					e.inUnicode = false
					e.unicodeLen = 0
					if err == nil {
						r := rune(v)
						if e.pendingHi != 0 {
							out.WriteRune(utf16.DecodeRune(e.pendingHi, r))
							e.pendingHi = 0
						} else if utf16.IsSurrogate(r) {
							e.pendingHi = r
						} else {
							out.WriteRune(r)
						}
					}
				}
				continue
			}
			if e.escaped {
				e.escaped = false
				switch ch {
				case '"', '\\', '/':
					out.WriteByte(ch)
				case 'n':
					out.WriteByte('\n')
				case 'r':
					out.WriteByte('\r')
				case 't':
					out.WriteByte('\t')
				case 'u':
					e.inUnicode = true
					e.unicodeLen = 0
				}
				continue
			}
			if ch == '\\' {
				e.escaped = true
				continue
			}
			if ch == '"' {
				e.state = extractDone
				return out.String()
			}
			out.WriteByte(ch)
		}
	}
	return out.String()
}

func (m *Chat) completeStream(ctx context.Context, system, user string, tempOverride *float64, maxTokensOverride int, onDelta contracts.TokenStreamFunc) (string, contracts.Usage, error) {
	profile := ResolveProviderProfile(m.BaseURL, m.Profile)
	rp := ReasoningStrategyFor(profile).Build(m.ReasoningEffort)
	var respFmt *chatResponseFormat
	if m.JSONMode {
		respFmt = &chatResponseFormat{Type: "json_object"}
	}
	temp := m.Temperature
	if tempOverride != nil {
		v := *tempOverride
		temp = &v
	}
	maxTokens := m.MaxTokens
	if maxTokensOverride > 0 {
		maxTokens = maxTokensOverride
	}
	msgs := buildChatMessagesFor(profile, system, user)
	in := struct {
		Model           string              `json:"model"`
		Provider        any                 `json:"provider,omitempty"`
		MaxTokens       int                 `json:"max_tokens,omitempty"`
		Temperature     *float64            `json:"temperature,omitempty"`
		Reasoning       *chatReasoning      `json:"reasoning,omitempty"`
		ReasoningEffort string              `json:"reasoning_effort,omitempty"`
		ResponseFormat  *chatResponseFormat `json:"response_format,omitempty"`
		Messages        []chatMessage       `json:"messages"`
		Stream          bool                `json:"stream"`
		StreamOptions   map[string]bool     `json:"stream_options,omitempty"`
	}{
		Model:           m.Model,
		Provider:        gatewayProviderValueFor(profile, m.GatewayProvider),
		MaxTokens:       maxTokens,
		Temperature:     temp,
		Reasoning:       rp.Reasoning,
		ReasoningEffort: rp.ReasoningEffort,
		ResponseFormat:  respFmt,
		Messages:        msgs,
		Stream:          true,
		StreamOptions:   map[string]bool{"include_usage": true},
	}
	bodyBytes, err := json.Marshal(in)
	if err != nil {
		return "", contracts.Usage{}, err
	}
	url := strings.TrimRight(m.BaseURL, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(bodyBytes))
	if err != nil {
		return "", contracts.Usage{}, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "text/event-stream")
	req.Header.Set("Authorization", "Bearer "+m.key())

	client := m.Client
	if client == nil {
		client = defaultEgressClient(maxProviderWait)
	}
	resp, err := client.Do(req)
	if err != nil {
		return m.completeWith(ctx, system, user, tempOverride, maxTokensOverride)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK || !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "text/event-stream") {
		rawErr, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
		if resp.StatusCode == http.StatusTooManyRequests || resp.StatusCode >= 500 {
			wait := backoffWithJitter(time.Second, 1)
			if s, perr := strconv.ParseFloat(resp.Header.Get("Retry-After"), 64); perr == nil && s > 0 {
				wait = max(wait, min(time.Duration(s*float64(time.Second)), maxProviderWait))
			} else if match := retryDelayRe.FindSubmatch(rawErr); match != nil {
				if s, perr := strconv.ParseFloat(string(match[1]), 64); perr == nil && s > 0 {
					wait = max(wait, min(time.Duration(s*float64(time.Second)), maxProviderWait))
				}
			}
			sleep := m.sleep
			if sleep == nil {
				sleep = sleepCtx
			}
			if serr := sleep(ctx, wait); serr != nil {
				return "", contracts.Usage{}, contracts.Label(contracts.ThirdParty(m.Provider, contracts.KindTimeout), serr)
			}
		}
		return m.completeWith(ctx, system, user, tempOverride, maxTokensOverride)
	}

	var full strings.Builder
	var usage contracts.Usage
	var finishReason string
	var extractor jsonAnswerStreamExtractor
	scanner := bufio.NewScanner(io.LimitReader(resp.Body, maxResponse))
	scanner.Buffer(make([]byte, 0, 64*1024), 2*1024*1024)

	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if !strings.HasPrefix(line, "data:") {
			continue
		}
		payload := strings.TrimSpace(strings.TrimPrefix(line, "data:"))
		if payload == "" || payload == "[DONE]" {
			continue
		}
		var chunk struct {
			Choices []struct {
				Delta struct {
					Content string `json:"content"`
				} `json:"delta"`
				FinishReason string `json:"finish_reason"`
			} `json:"choices"`
			Usage *struct {
				PromptTokens        int `json:"prompt_tokens"`
				CompletionTokens    int `json:"completion_tokens"`
				PromptTokensDetails struct {
					CachedTokens int `json:"cached_tokens"`
				} `json:"prompt_tokens_details"`
			} `json:"usage"`
		}
		if json.Unmarshal([]byte(payload), &chunk) != nil {
			continue
		}
		if chunk.Usage != nil && (chunk.Usage.PromptTokens > 0 || chunk.Usage.CompletionTokens > 0) {
			usage = contracts.Usage{
				InputTokens:  chunk.Usage.PromptTokens,
				OutputTokens: chunk.Usage.CompletionTokens,
				CacheRead:    chunk.Usage.PromptTokensDetails.CachedTokens,
				UsageSource:  "provider",
			}
		}
		if len(chunk.Choices) > 0 {
			if chunk.Choices[0].FinishReason != "" {
				finishReason = chunk.Choices[0].FinishReason
			}
			if c := chunk.Choices[0].Delta.Content; c != "" {
				full.WriteString(c)
				if delta := extractor.Feed(c); delta != "" && onDelta != nil {
					onDelta(delta)
				}
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "", usage, err
	}
	if usage.UsageSource == "" {
		usage.UsageSource = "estimated"
	}
	text := full.String()
	if text == "" || (finishReason != "" && finishReason != "stop") {
		return "", usage, contracts.Label(contracts.ThirdParty(m.Provider, contracts.KindBadResponse),
			fmt.Errorf("phản hồi stream không trọn vẹn của model (finish_reason %q)", finishReason))
	}
	return text, usage, nil
}
