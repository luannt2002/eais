package rewrite

import (
	"container/list"
	"context"
	"slices"
	"strings"
	"sync"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/normalization"
	"github.com/luannt2002/eais/intelligence/models"
)

type (
	Turn           = models.Turn
	RewriteRequest = models.RewriteRequest
	RewriteResult  = models.RewriteResult
)

type QueryRewriter interface {
	Rewrite(ctx context.Context, req RewriteRequest) (RewriteResult, error)
}

type ConversationHistory interface {
	Recent(ctx context.Context, tenant contracts.TenantID, principalID, conversationID string, n int) ([]Turn, error)
	Append(ctx context.Context, tenant contracts.TenantID, principalID, conversationID string, t Turn) error
}

const (
	MaxMemoryConversations = 10000
	MaxStoredRunes         = 1000
)

type MemoryHistory struct {
	mu       sync.Mutex
	maxTurns int
	maxConvs int
	lru      *list.List
	convs    map[historyKey]*list.Element
}

type historyKey struct {
	tenant                  contracts.TenantID
	principal, conversation string
}

type memoryConv struct {
	key   historyKey
	turns []Turn
}

func NewMemoryHistory(maxTurns int) *MemoryHistory {
	return &MemoryHistory{
		maxTurns: max(maxTurns, 1),
		maxConvs: MaxMemoryConversations,
		lru:      list.New(),
		convs:    map[historyKey]*list.Element{},
	}
}

func (h *MemoryHistory) SetMaxConversations(n int) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.maxConvs = max(n, 1)
	for len(h.convs) > h.maxConvs {
		back := h.lru.Back()
		if back == nil {
			break
		}
		old := back.Value.(*memoryConv)
		delete(h.convs, old.key)
		h.lru.Remove(back)
	}
}

func (h *MemoryHistory) Len() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	return len(h.convs)
}

func (h *MemoryHistory) Recent(_ context.Context, tenant contracts.TenantID, principalID, conversationID string, n int) ([]Turn, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	el := h.convs[historyKey{tenant, principalID, conversationID}]
	if el == nil || n <= 0 {
		return nil, nil
	}
	h.lru.MoveToFront(el)
	c := el.Value.(*memoryConv)
	return slices.Clone(c.turns[max(0, len(c.turns)-n):]), nil
}

func (h *MemoryHistory) Append(_ context.Context, tenant contracts.TenantID, principalID, conversationID string, t Turn) error {
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.maxTurns <= 0 {
		h.maxTurns = 1
	}
	if h.maxConvs <= 0 {
		h.maxConvs = MaxMemoryConversations
	}
	if h.lru == nil {
		h.lru = list.New()
	}
	if h.convs == nil {
		h.convs = map[historyKey]*list.Element{}
	}
	k := historyKey{tenant, principalID, conversationID}
	el := h.convs[k]
	var c *memoryConv
	if el == nil {
		for len(h.convs) >= h.maxConvs {
			back := h.lru.Back()
			if back == nil {
				break
			}
			old := back.Value.(*memoryConv)
			delete(h.convs, old.key)
			h.lru.Remove(back)
		}
		c = &memoryConv{key: k}
		el = h.lru.PushFront(c)
		h.convs[k] = el
	} else {
		h.lru.MoveToFront(el)
		c = el.Value.(*memoryConv)
	}
	c.turns = append(c.turns, Turn{Question: Clip(t.Question), Answer: Clip(t.Answer)})
	if len(c.turns) > h.maxTurns {
		c.turns = slices.Clone(c.turns[len(c.turns)-h.maxTurns:])
	}
	return nil
}

func Clip(s string) string {
	if r := []rune(s); len(r) > MaxStoredRunes {
		return string(r[:MaxStoredRunes])
	}
	return s
}

func MinusWords(words, vocab []string) []string {
	drop := map[string]bool{}
	for _, w := range normalization.ContentWords(strings.Join(vocab, " ")) {
		drop[w], drop[normalization.Fold(w)] = true, true
	}
	var out []string
	for _, w := range words {
		if !drop[w] {
			out = append(out, w)
		}
	}
	return out
}
