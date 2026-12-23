package traces

import (
	"context"
	"strings"
	"sync"
	"time"
)

type conversationIDCtxKey struct{}

func WithConversationID(ctx context.Context, conversationID string) context.Context {
	trimmed := strings.TrimSpace(conversationID)
	if trimmed == "" {
		return ctx
	}
	return context.WithValue(ctx, conversationIDCtxKey{}, trimmed)
}

func ConversationIDFrom(ctx context.Context) string {
	if ctx == nil {
		return ""
	}
	v, _ := ctx.Value(conversationIDCtxKey{}).(string)
	return v
}

type Span struct {
	Name      string `json:"name"`
	Ms        int64  `json:"ms"`
	StartMs   int64  `json:"start_ms,omitempty"`
	EndMs     int64  `json:"end_ms,omitempty"`
	StartedAt string `json:"started_at,omitempty"`
	EndedAt   string `json:"ended_at,omitempty"`
}

type Trace struct {
	mu    sync.Mutex
	spans []Span
	start time.Time
	now   func() time.Time
}

func New(now func() time.Time) *Trace {
	if now == nil {
		now = time.Now
	}
	return &Trace{start: now(), now: now}
}

func Measure[T any](t *Trace, name string, fn func() (T, error)) (T, error) {
	s := t.now()
	v, err := fn()
	t.addRange(name, s, t.now())
	return v, err
}

func Measure2[T any](t *Trace, name string, fn func() (T, bool)) (T, bool) {
	s := t.now()
	v, ok := fn()
	t.addRange(name, s, t.now())
	return v, ok
}

func (t *Trace) Do(name string, fn func() error) error {
	s := t.now()
	err := fn()
	t.addRange(name, s, t.now())
	return err
}

func (t *Trace) addRange(name string, s, e time.Time) {
	t.mu.Lock()
	t.spans = append(t.spans, Span{
		Name:      name,
		Ms:        e.Sub(s).Milliseconds(),
		StartMs:   s.Sub(t.start).Milliseconds(),
		EndMs:     e.Sub(t.start).Milliseconds(),
		StartedAt: s.UTC().Format(time.RFC3339Nano),
		EndedAt:   e.UTC().Format(time.RFC3339Nano),
	})
	t.mu.Unlock()
}

func (t *Trace) Spans() []Span {
	t.mu.Lock()
	defer t.mu.Unlock()
	return append([]Span(nil), t.spans...)
}

func (t *Trace) TotalMs() int64 { return t.now().Sub(t.start).Milliseconds() }

func (t *Trace) Unaccounted() int64 {
	var sum int64
	for _, s := range t.Spans() {
		sum += s.Ms
	}
	if u := t.TotalMs() - sum; u > 0 {
		return u
	}
	return 0
}
