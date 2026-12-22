package contracts

import "testing"

func TestAgentParsersAndReadiness(t *testing.T) {
	if got, ok := ParseAgentType("  RAG_CHATBOT "); !ok || got != AgentRAGChatbot {
		t.Fatalf("ParseAgentType rag_chatbot: got=%q ok=%v", got, ok)
	}
	if got, ok := ParseAgentType("db_analyst"); !ok || got != AgentDBAnalyst {
		t.Fatalf("ParseAgentType db_analyst: got=%q ok=%v", got, ok)
	}
	if _, ok := ParseAgentType("unknown"); ok {
		t.Fatal("unknown agent type must fail")
	}

	for _, s := range []string{"draft", "ACTIVE", " paused ", "archived"} {
		if _, ok := ParseAgentStatus(s); !ok {
			t.Errorf("ParseAgentStatus(%q) expected true", s)
		}
	}
	if _, ok := ParseAgentStatus("deleted"); ok {
		t.Fatal("unknown agent status must fail")
	}

	for _, st := range []string{"file", "URL", "database"} {
		if _, ok := ParseSourceType(st); !ok {
			t.Errorf("ParseSourceType(%q) expected true", st)
		}
	}
	if _, ok := ParseSourceType("ftp"); ok {
		t.Fatal("unknown source type must fail")
	}

	if !AgentAllowsSourceType(AgentRAGChatbot, SourceFile) || !AgentAllowsSourceType(AgentRAGChatbot, SourceURL) {
		t.Fatal("rag_chatbot must allow file and url")
	}
	if AgentAllowsSourceType(AgentRAGChatbot, SourceDatabase) {
		t.Fatal("rag_chatbot must not allow database")
	}
	if !AgentAllowsSourceType(AgentDBAnalyst, SourceDatabase) || AgentAllowsSourceType(AgentDBAnalyst, SourceFile) {
		t.Fatal("db_analyst must allow only database")
	}
	if AgentAllowsSourceType(AgentType("other"), SourceFile) {
		t.Fatal("unknown agent type must deny all sources")
	}

	if err := CheckAgentReadiness(AgentRAGChatbot, []SourceType{SourceFile}); err != nil {
		t.Fatalf("rag_chatbot with file should be ready: %v", err)
	}
	if err := CheckAgentReadiness(AgentRAGChatbot, []SourceType{SourceDatabase}); err == nil {
		t.Fatal("rag_chatbot without file/url must fail readiness")
	}
	if err := CheckAgentReadiness(AgentDBAnalyst, []SourceType{SourceDatabase}); err != nil {
		t.Fatalf("db_analyst with database should be ready: %v", err)
	}
	if err := CheckAgentReadiness(AgentDBAnalyst, []SourceType{SourceFile}); err == nil {
		t.Fatal("db_analyst without database must fail readiness")
	}
	if err := CheckAgentReadiness(AgentType("custom"), nil); err == nil {
		t.Fatal("unknown agent type must fail readiness")
	}
}
