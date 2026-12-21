package traces

import (
	"math"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/pkg/guardrails"
)

type BlockVerdict string

const (
	VerdictUnreviewed BlockVerdict = "UNREVIEWED"
	VerdictTrueBlock  BlockVerdict = "TRUE_BLOCK"
	VerdictFalseBlock BlockVerdict = "FALSE_BLOCK"
)

type BlockHeuristic string

const (
	HeuristicLikelyTrue     BlockHeuristic = "LIKELY_TRUE_BLOCK"
	HeuristicSuspectedFalse BlockHeuristic = "SUSPECTED_FALSE_BLOCK"
	HeuristicNeedsReview    BlockHeuristic = "NEEDS_REVIEW"
)

type BlockEvent struct {
	TraceID         string             `json:"trace_id"`
	TenantID        contracts.TenantID `json:"tenant_id"`
	Timestamp       string             `json:"timestamp"`
	Question        string             `json:"question"`
	Outcome         string             `json:"outcome"`
	Route           string             `json:"route"`
	BlockLayer      string             `json:"block_layer"`
	Heuristic       BlockHeuristic     `json:"heuristic"`
	HeuristicReason string             `json:"heuristic_reason"`
	PreLLMSummary   string             `json:"pre_llm_summary,omitempty"`
	Verdict         BlockVerdict       `json:"verdict"`
	Note            string             `json:"note,omitempty"`
	ReviewedBy      string             `json:"reviewed_by,omitempty"`
	ReviewedAt      string             `json:"reviewed_at,omitempty"`
}

type BlockMonitorSnapshot struct {
	TenantID             string         `json:"tenant_id"`
	TotalBlocks          int            `json:"total_blocks"`
	TrueBlocks           int            `json:"true_blocks"`
	FalseBlocks          int            `json:"false_blocks"`
	Unreviewed           int            `json:"unreviewed"`
	SuspectedFalseBlocks int            `json:"suspected_false_blocks"`
	FalseBlockRatePct    float64        `json:"false_block_rate_pct"`
	ByLayer              map[string]int `json:"by_layer"`
	Events               []BlockEvent   `json:"events"`
}

func ClassifyBlockHeuristic(outcome, question, preLLMSummary string) (layer string, h BlockHeuristic, reason string) {
	out := strings.ToUpper(strings.TrimSpace(outcome))
	q := strings.TrimSpace(question)
	hasPreLLM := strings.TrimSpace(preLLMSummary) != ""

	switch out {
	case "DENIED", "FORBIDDEN":
		return "PRE_LLM_GATE", HeuristicLikelyTrue, "Chặn đúng quy tắc phân quyền RBAC/ACL tại cổng S1."
	case "OUT_OF_SCOPE":
		if guardrails.IsPromptInjection(q) {
			return "PRE_LLM_GATE", HeuristicLikelyTrue, "Phát hiện mẫu Prompt-Injection / đòi xem cấu hình nội bộ — chặn 0% LLM."
		}
		return "PRE_LLM_GATE", HeuristicNeedsReview, "Ngoài phạm vi ý định (S4/S5). Nếu thuộc nghiệp vụ bot, hãy bổ sung từ khóa intents."
	case "CLARIFICATION_REQUIRED":
		return "PRE_LLM_GATE", HeuristicSuspectedFalse, "S3 yêu cầu làm rõ thực thể. Nếu bot chạy chế độ Docs-Only, đây thường là chặn nhầm."
	case "SYSTEM_FAILURE":
		if hasPreLLM {
			return "POST_LLM_S9", HeuristicSuspectedFalse, "Pre-LLM đã nạp bằng chứng vào S8 nhưng S9 chặn do model LLM sinh số liệu không khớp."
		}
		return "LLM_GENERATION", HeuristicSuspectedFalse, "Lỗi hệ thống hoặc cổng LLM ở bước S8."
	case "INSUFFICIENT_EVIDENCE":
		if hasPreLLM {
			return "LLM_GENERATION", HeuristicSuspectedFalse, "Pre-LLM đã nạp bằng chứng vào S8 nhưng model LLM từ chối trả lời — cần kiểm tra model/prompt."
		}
		return "PRE_LLM_RETRIEVAL", HeuristicNeedsReview, "S6/S7 không tìm thấy chunk vượt ngưỡng — kiểm tra xem dữ liệu có trong kho hay ngưỡng Rerank quá cao."
	default:
		return "PRE_LLM_GATE", HeuristicNeedsReview, "Cần vận hành viên xác nhận chặn đúng hay chặn nhầm."
	}
}

type BlockMonitor struct {
	mu          sync.RWMutex
	maxSize     int
	persistPath string
	byTen       map[contracts.TenantID][]BlockEvent
}

func NewBlockMonitor(maxPerTenant int) *BlockMonitor {
	if maxPerTenant <= 0 {
		maxPerTenant = 500
	}
	return &BlockMonitor{
		maxSize: maxPerTenant,
		byTen:   make(map[contracts.TenantID][]BlockEvent),
	}
}

func (m *BlockMonitor) Record(tenantID contracts.TenantID, traceID, question, outcome, route, preLLMSummary string) {
	if m == nil || tenantID == "" || strings.EqualFold(outcome, "RESOLVED") {
		return
	}
	layer, heur, reason := ClassifyBlockHeuristic(outcome, question, preLLMSummary)
	safeQuestion := PrecutWhitespace(Sanitize(strings.TrimSpace(question)), 500)
	ev := BlockEvent{
		TraceID:         strings.TrimSpace(traceID),
		TenantID:        tenantID,
		Timestamp:       time.Now().UTC().Format(time.RFC3339),
		Question:        safeQuestion,
		Outcome:         strings.ToUpper(strings.TrimSpace(outcome)),
		Route:           strings.ToUpper(strings.TrimSpace(route)),
		BlockLayer:      layer,
		Heuristic:       heur,
		HeuristicReason: reason,
		PreLLMSummary:   strings.TrimSpace(preLLMSummary),
		Verdict:         VerdictUnreviewed,
	}
	m.mu.Lock()
	m.upsertInMemory(ev)
	m.mu.Unlock()
	m.appendToDisk(ev)
}

func (m *BlockMonitor) SetVerdict(tenantID contracts.TenantID, traceID string, verdict BlockVerdict, note, actor string) (BlockEvent, bool) {
	if m == nil || tenantID == "" || strings.TrimSpace(traceID) == "" {
		return BlockEvent{}, false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	list := m.byTen[tenantID]
	for i := range list {
		if list[i].TraceID == traceID {
			list[i].Verdict = verdict
			list[i].Note = strings.TrimSpace(note)
			list[i].ReviewedBy = strings.TrimSpace(actor)
			list[i].ReviewedAt = time.Now().UTC().Format(time.RFC3339)
			updated := list[i]
			m.appendToDisk(updated)
			return updated, true
		}
	}
	return BlockEvent{}, false
}

func (m *BlockMonitor) Snapshot(tenantID contracts.TenantID, filter string, limit int) BlockMonitorSnapshot {
	snap := BlockMonitorSnapshot{
		TenantID: string(tenantID),
		ByLayer:  make(map[string]int),
		Events:   make([]BlockEvent, 0),
	}
	if m == nil || tenantID == "" {
		return snap
	}
	if limit <= 0 || limit > 200 {
		limit = 100
	}
	f := strings.ToLower(strings.TrimSpace(filter))

	m.mu.RLock()
	defer m.mu.RUnlock()
	list := m.byTen[tenantID]
	snap.TotalBlocks = len(list)
	for _, ev := range list {
		snap.ByLayer[ev.BlockLayer]++
		if ev.Heuristic == HeuristicSuspectedFalse {
			snap.SuspectedFalseBlocks++
		}
		switch ev.Verdict {
		case VerdictTrueBlock:
			snap.TrueBlocks++
		case VerdictFalseBlock:
			snap.FalseBlocks++
		default:
			snap.Unreviewed++
		}
		if len(snap.Events) >= limit {
			continue
		}
		if matchesBlockFilter(ev, f) {
			snap.Events = append(snap.Events, ev)
		}
	}
	reviewed := snap.TrueBlocks + snap.FalseBlocks
	if reviewed > 0 {
		snap.FalseBlockRatePct = math.Round(float64(snap.FalseBlocks)*1000/float64(reviewed)) / 10
	}
	return snap
}

func matchesBlockFilter(ev BlockEvent, f string) bool {
	switch f {
	case "", "all":
		return true
	case "suspected":
		return ev.Heuristic == HeuristicSuspectedFalse
	case "false":
		return ev.Verdict == VerdictFalseBlock
	case "true":
		return ev.Verdict == VerdictTrueBlock
	case "unreviewed":
		return ev.Verdict == VerdictUnreviewed
	default:
		return true
	}
}
