package contracts

import (
	"fmt"
	"strings"
)

type AgentType string

const (
	AgentRAGChatbot AgentType = "rag_chatbot"
	AgentDBAnalyst  AgentType = "db_analyst"
)

var validAgentTypes = map[AgentType]struct{}{
	AgentRAGChatbot: {},
	AgentDBAnalyst:  {},
}

func ParseAgentType(raw string) (AgentType, bool) {
	t := AgentType(strings.ToLower(strings.TrimSpace(raw)))
	_, ok := validAgentTypes[t]
	return t, ok
}

type AgentStatus string

const (
	AgentStatusDraft    AgentStatus = "draft"
	AgentStatusActive   AgentStatus = "active"
	AgentStatusPaused   AgentStatus = "paused"
	AgentStatusArchived AgentStatus = "archived"
)

var validAgentStatuses = map[AgentStatus]struct{}{
	AgentStatusDraft:    {},
	AgentStatusActive:   {},
	AgentStatusPaused:   {},
	AgentStatusArchived: {},
}

func ParseAgentStatus(raw string) (AgentStatus, bool) {
	s := AgentStatus(strings.ToLower(strings.TrimSpace(raw)))
	_, ok := validAgentStatuses[s]
	return s, ok
}

type SourceType string

const (
	SourceFile     SourceType = "file"
	SourceURL      SourceType = "url"
	SourceDatabase SourceType = "database"
)

var validSourceTypes = map[SourceType]struct{}{
	SourceFile:     {},
	SourceURL:      {},
	SourceDatabase: {},
}

func ParseSourceType(raw string) (SourceType, bool) {
	t := SourceType(strings.ToLower(strings.TrimSpace(raw)))
	_, ok := validSourceTypes[t]
	return t, ok
}

var allowedSourcesByAgentType = map[AgentType]map[SourceType]struct{}{
	AgentRAGChatbot: {SourceFile: {}, SourceURL: {}},
	AgentDBAnalyst:  {SourceDatabase: {}},
}

func AgentAllowsSourceType(at AgentType, st SourceType) bool {
	allowed, ok := allowedSourcesByAgentType[at]
	if !ok {
		return false
	}
	_, match := allowed[st]
	return match
}

func CheckAgentReadiness(at AgentType, activeSources []SourceType) error {
	has := make(map[SourceType]bool, len(activeSources))
	for _, st := range activeSources {
		has[st] = true
	}
	switch at {
	case AgentRAGChatbot:
		if !has[SourceFile] && !has[SourceURL] {
			return fmt.Errorf("Bot loại rag_chatbot cần gắn ít nhất 1 nguồn Tài liệu (file) hoặc Đường dẫn (url) trước khi kích hoạt")
		}
	case AgentDBAnalyst:
		if !has[SourceDatabase] {
			return fmt.Errorf("Bot loại db_analyst cần gắn ít nhất 1 nguồn Database (trạng thái active) trước khi kích hoạt")
		}
	default:
		return fmt.Errorf("loại Bot không hợp lệ: %q (chỉ hỗ trợ rag_chatbot, db_analyst)", at)
	}
	return nil
}
