package brief

import (
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	MaxSlots      = 50
	MaxKeyRunes   = 64
	MaxValueRunes = 200
)

type Status string

const (
	Missing   Status = "missing"
	Inferred  Status = "inferred"
	Confirmed Status = "confirmed"
	Stale     Status = "stale"
)

type Source string

const (
	SrcUserExplicit Source = "user_explicit"
	SrcInferred     Source = "inferred_from_query"
	SrcDefault      Source = "default_policy"
)

type Slot struct {
	Key       string        `json:"key"`
	Value     string        `json:"value"`
	Status    Status        `json:"status"`
	Source    Source        `json:"source"`
	UpdatedAt time.Time     `json:"updated_at"`
	TTL       time.Duration `json:"ttl"`
}

type Conflict struct {
	Key      string `json:"key"`
	OldValue string `json:"old_value"`
	NewValue string `json:"new_value"`
}

type OutcomeKind string

const (
	OutSet         OutcomeKind = "set"
	OutRefreshed   OutcomeKind = "refreshed"
	OutConfirmed   OutcomeKind = "confirmed"
	OutConflict    OutcomeKind = "conflict"
	OutIgnored     OutcomeKind = "ignored"
	OutRejectedPII OutcomeKind = "rejected_pii"
)

type Outcome struct {
	Kind     OutcomeKind
	Conflict *Conflict
}

type PIIChecker func(text string) bool

type Brief struct {
	Slots     map[string]*Slot     `json:"slots"`
	Conflicts map[string]*Conflict `json:"conflicts"`

	LastResultRefs []string `json:"last_result_refs"`
}

func New() *Brief {
	return &Brief{Slots: map[string]*Slot{}, Conflicts: map[string]*Conflict{}}
}

func (b *Brief) Apply(key, value string, src Source, ttl time.Duration, now time.Time, pii PIIChecker) Outcome {
	key, value = strings.TrimSpace(key), strings.TrimSpace(value)
	if key == "" || value == "" || utf8.RuneCountInString(value) > MaxValueRunes || utf8.RuneCountInString(key) > MaxKeyRunes {
		return Outcome{Kind: OutIgnored}
	}
	if pii != nil && (pii(key) || pii(value)) {
		return Outcome{Kind: OutRejectedPII}
	}
	b.expire(now)
	explicit := src == SrcUserExplicit
	newStatus := Inferred
	if explicit {
		newStatus = Confirmed
	}
	cur, ok := b.Slots[key]
	if !ok && len(b.Slots) >= MaxSlots {
		return Outcome{Kind: OutIgnored}
	}
	set := func(kind OutcomeKind) Outcome {
		b.Slots[key] = &Slot{Key: key, Value: value, Status: newStatus, Source: src, UpdatedAt: now, TTL: ttl}
		delete(b.Conflicts, key)
		return Outcome{Kind: kind}
	}
	if !ok || cur.Status == Stale || cur.Status == Missing {
		return set(OutSet)
	}
	same := strings.EqualFold(cur.Value, value)
	switch cur.Status {
	case Inferred:
		if same && explicit {
			cur.Status, cur.Source, cur.UpdatedAt, cur.TTL = Confirmed, src, now, ttl
			return Outcome{Kind: OutConfirmed}
		}
		if same {
			cur.UpdatedAt = now
			return Outcome{Kind: OutRefreshed}
		}
		return set(OutSet)
	case Confirmed:
		if same {
			cur.UpdatedAt = now
			return Outcome{Kind: OutRefreshed}
		}
		if !explicit {
			return Outcome{Kind: OutIgnored}
		}
		if pending, has := b.Conflicts[key]; has && strings.EqualFold(pending.NewValue, value) {
			return set(OutSet)
		}
		c := &Conflict{Key: key, OldValue: cur.Value, NewValue: value}
		b.Conflicts[key] = c
		return Outcome{Kind: OutConflict, Conflict: c}
	}
	return Outcome{Kind: OutIgnored}
}

func (b *Brief) ResolveConflict(key string, useNew bool, now time.Time) bool {
	c, ok := b.Conflicts[key]
	if !ok {
		return false
	}
	if useNew {
		old := b.Slots[key]
		var ttl time.Duration
		if old != nil {
			ttl = old.TTL
		}
		b.Slots[key] = &Slot{Key: key, Value: c.NewValue, Status: Confirmed, Source: SrcUserExplicit, UpdatedAt: now, TTL: ttl}
	}
	delete(b.Conflicts, key)
	return true
}

func (b *Brief) expire(now time.Time) {
	for _, s := range b.Slots {
		if s.TTL > 0 && s.Status != Stale && now.Sub(s.UpdatedAt) > s.TTL {
			s.Status = Stale
		}
	}
}

func (b *Brief) Expire(now time.Time) { b.expire(now) }

func (b *Brief) Delete(key string) {
	delete(b.Slots, key)
	delete(b.Conflicts, key)
}

func (b *Brief) Snapshot() []Slot {
	out := make([]Slot, 0, len(b.Slots))
	for _, s := range b.Slots {
		if s.Status == Confirmed || s.Status == Inferred {
			out = append(out, *s)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

func (b *Brief) SetResultRefs(ids []string) { b.LastResultRefs = append([]string(nil), ids...) }

var (
	firstOrdinalMarkers = []string{"đầu tiên", "dau tien", "cái đầu", "cai dau", "mục đầu", "muc dau", "dòng đầu", "dong dau", "căn đầu", "can dau", "thứ nhất", "thu nhat"}
	lastOrdinalMarkers  = []string{"cuối cùng", "cuoi cung", "cái cuối", "cai cuoi", "mục cuối", "muc cuoi", "dòng cuối", "dong cuoi", "căn cuối", "can cuoi"}
)

func containsAnyMarker(s string, markers []string) bool {
	for _, m := range markers {
		if strings.Contains(s, m) {
			return true
		}
	}
	return false
}

func (b *Brief) ResolveOrdinal(text string) (string, bool) {
	t := strings.ToLower(text)
	n := len(b.LastResultRefs)
	if n == 0 {
		return "", false
	}
	if containsAnyMarker(t, firstOrdinalMarkers) {
		return b.LastResultRefs[0], true
	}
	if containsAnyMarker(t, lastOrdinalMarkers) {
		return b.LastResultRefs[n-1], true
	}
	for _, marker := range []string{"thứ ", "thu ", "số ", "so "} {
		if i := strings.Index(t, marker); i >= 0 {
			rest := t[i+len(marker):]
			k := 0
			for k < len(rest) && rest[k] >= '0' && rest[k] <= '9' && k < 3 {
				k++
			}
			if k > 0 {
				idx := 0
				for _, c := range rest[:k] {
					idx = idx*10 + int(c-'0')
				}
				if idx >= 1 && idx <= n {
					return b.LastResultRefs[idx-1], true
				}
				return "", false
			}
		}
	}
	return "", false
}

func (b *Brief) NewSession() { b.LastResultRefs = nil }
func (b *Brief) FullReset()  { *b = *New() }

type Key struct{ Tenant, Workspace, User string }

type Persistence interface {
	Update(ctx context.Context, k Key, fn func(*Brief) error) error
	View(ctx context.Context, k Key) (*Brief, error)
	Remove(ctx context.Context, k Key) error
}

func (k Key) valid() bool { return k.Tenant != "" && k.User != "" }

func (s *Store) Update(ctx context.Context, k Key, fn func(*Brief) error) error {
	if !k.valid() {
		return ErrBadKey
	}
	var err error
	s.With(k, func(b *Brief) { err = fn(b) })
	return err
}

func (s *Store) View(ctx context.Context, k Key) (*Brief, error) {
	if !k.valid() {
		return nil, ErrBadKey
	}
	var out *Brief
	s.With(k, func(b *Brief) { out = b.Clone() })
	return out, nil
}

func (s *Store) Remove(ctx context.Context, k Key) error {
	if !k.valid() {
		return ErrBadKey
	}
	s.mu.Lock()
	delete(s.m, k)
	s.mu.Unlock()
	return nil
}

func (b *Brief) Clone() *Brief {
	c := New()
	for k, v := range b.Slots {
		cp := *v
		c.Slots[k] = &cp
	}
	for k, v := range b.Conflicts {
		cp := *v
		c.Conflicts[k] = &cp
	}
	c.LastResultRefs = append([]string(nil), b.LastResultRefs...)
	return c
}

type Store struct {
	mu sync.Mutex
	m  map[Key]*Brief
}

func NewStore() *Store { return &Store{m: map[Key]*Brief{}} }

func (s *Store) With(k Key, fn func(*Brief)) bool {
	if k.Tenant == "" || k.User == "" {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, ok := s.m[k]
	if !ok {
		b = New()
		s.m[k] = b
	}
	fn(b)
	return true
}

var ErrBadKey = errors.New("brief: thiếu tenant hoặc user")
