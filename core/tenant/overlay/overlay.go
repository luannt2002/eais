package overlay

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
)

var (
	ErrVersionConflict = errors.New("overlay: stale base version")
	ErrVersionNotFound = errors.New("overlay: version not found")
	ErrNoDraft         = errors.New("overlay: no active draft")
	ErrInvalidTenant   = errors.New("overlay: tenant_id is required")
	ErrInvalidBundle   = errors.New("overlay: invalid config bundle")
)

type ConfigBundle struct {
	Instructions              string                     `json:"instructions,omitempty"`
	Temperature               *float64                   `json:"temperature,omitempty"`
	MaxTokens                 int                        `json:"max_tokens,omitempty"`
	AnswerModel               *bool                      `json:"answer_model,omitempty"`
	DLPProfile                string                     `json:"dlp_profile,omitempty"`
	KnowledgeFallbackMinCover *float64                   `json:"knowledge_fallback_min_cover,omitempty"`
	Capabilities              *contracts.BotCapabilities `json:"capabilities,omitempty"`
	PackFiles                 map[string]string          `json:"pack_files,omitempty"`
	Extra                     map[string]any             `json:"extra,omitempty"`
}

func (b ConfigBundle) Clone() ConfigBundle {
	out := b
	if b.Temperature != nil {
		v := *b.Temperature
		out.Temperature = &v
	}
	if b.AnswerModel != nil {
		v := *b.AnswerModel
		out.AnswerModel = &v
	}
	if b.KnowledgeFallbackMinCover != nil {
		v := *b.KnowledgeFallbackMinCover
		out.KnowledgeFallbackMinCover = &v
	}
	if b.Capabilities != nil {
		v := *b.Capabilities
		out.Capabilities = &v
	}
	if b.PackFiles != nil {
		pf := make(map[string]string, len(b.PackFiles))
		for k, v := range b.PackFiles {
			pf[k] = v
		}
		out.PackFiles = pf
	}
	if b.Extra != nil {
		out.Extra = deepCloneMap(b.Extra)
	}
	return out
}

func (b ConfigBundle) Hash() string {
	raw, _ := json.Marshal(b)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:16])
}

func deepCloneMap(m map[string]any) map[string]any {
	out := make(map[string]any, len(m))
	for k, v := range m {
		out[k] = deepCloneAny(v)
	}
	return out
}

func deepCloneAny(v any) any {
	switch x := v.(type) {
	case map[string]any:
		return deepCloneMap(x)
	case []any:
		cp := make([]any, len(x))
		for i, item := range x {
			cp[i] = deepCloneAny(item)
		}
		return cp
	default:
		return v
	}
}

func (b ConfigBundle) Validate() error {
	if b.Temperature != nil {
		t := *b.Temperature
		if math.IsNaN(t) || math.IsInf(t, 0) || t < 0 {
			return ErrInvalidBundle
		}
	}
	if b.MaxTokens < 0 {
		return ErrInvalidBundle
	}
	if b.KnowledgeFallbackMinCover != nil {
		c := *b.KnowledgeFallbackMinCover
		if math.IsNaN(c) || math.IsInf(c, 0) || c < 0 || c > 1 {
			return ErrInvalidBundle
		}
	}
	switch strings.TrimSpace(b.DLPProfile) {
	case "", "vn_standard", "strict", "off":
	default:
		return ErrInvalidBundle
	}
	if b.Extra != nil {
		if _, err := json.Marshal(b.Extra); err != nil {
			return ErrInvalidBundle
		}
	}
	return nil
}

func (b ConfigBundle) Digest() string {
	raw, _ := json.Marshal(b)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])[:16]
}

type ContextOverlay struct {
	Bundle          ConfigBundle
	SkipSideEffects bool
	DraftBaseVer    int
}

type overlayCtxKey struct{}

func WithOverlay(ctx context.Context, ov ContextOverlay) context.Context {
	return context.WithValue(ctx, overlayCtxKey{}, ov)
}

func FromContext(ctx context.Context) (ContextOverlay, bool) {
	if ctx == nil {
		return ContextOverlay{}, false
	}
	ov, ok := ctx.Value(overlayCtxKey{}).(ContextOverlay)
	return ov, ok
}

func ShouldActivateDraftOverlay(headerMode string, allowDraftTest bool) bool {
	return headerMode == "draft" && allowDraftTest
}

type VersionSnapshot struct {
	Version        int          `json:"version"`
	Bundle         ConfigBundle `json:"bundle"`
	Source         string       `json:"source"`
	PublishedBy    string       `json:"published_by,omitempty"`
	Reason         string       `json:"reason,omitempty"`
	IdempotencyKey string       `json:"idempotency_key,omitempty"`
	CreatedAt      time.Time    `json:"created_at"`
}

type Draft struct {
	BaseVersion int          `json:"base_version"`
	Bundle      ConfigBundle `json:"bundle"`
	UpdatedAt   time.Time    `json:"updated_at"`
}

type VersionStore struct {
	mu          sync.RWMutex
	versions    map[string][]VersionSnapshot
	drafts      map[string]*Draft
	idempotency map[string]VersionSnapshot
}

func NewVersionStore() *VersionStore {
	return &VersionStore{
		versions:    make(map[string][]VersionSnapshot),
		drafts:      make(map[string]*Draft),
		idempotency: make(map[string]VersionSnapshot),
	}
}

func (s *VersionStore) SaveDraft(tenantID string, baseVersion int, bundle ConfigBundle) (Draft, error) {
	if strings.TrimSpace(tenantID) == "" {
		return Draft{}, ErrInvalidTenant
	}
	if err := bundle.Validate(); err != nil {
		return Draft{}, err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur := len(s.versions[tenantID])
	if baseVersion != cur {
		return Draft{}, ErrVersionConflict
	}
	d := Draft{BaseVersion: baseVersion, Bundle: bundle.Clone(), UpdatedAt: time.Now().UTC()}
	s.drafts[tenantID] = &d
	ret := d
	ret.Bundle = d.Bundle.Clone()
	return ret, nil
}

func (s *VersionStore) PublishDraft(tenantID string, expectedBase int) (VersionSnapshot, error) {
	return s.PublishDraftIdempotent(tenantID, expectedBase, "", "", "")
}

func (s *VersionStore) PublishDraftIdempotent(tenantID string, expectedBase int, idempotencyKey, publishedBy, reason string) (VersionSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	idemKey := strings.TrimSpace(idempotencyKey)
	if idemKey != "" {
		if existing, ok := s.idempotency[tenantID+"\x00"+idemKey]; ok {
			existing.Bundle = existing.Bundle.Clone()
			return existing, nil
		}
	}
	d, ok := s.drafts[tenantID]
	if !ok {
		return VersionSnapshot{}, ErrNoDraft
	}
	cur := len(s.versions[tenantID])
	if expectedBase != cur || d.BaseVersion != cur {
		return VersionSnapshot{}, ErrVersionConflict
	}
	snap := VersionSnapshot{
		Version:        cur + 1,
		Bundle:         d.Bundle.Clone(),
		Source:         "publish",
		PublishedBy:    strings.TrimSpace(publishedBy),
		Reason:         strings.TrimSpace(reason),
		IdempotencyKey: idemKey,
		CreatedAt:      time.Now().UTC(),
	}
	s.versions[tenantID] = append(s.versions[tenantID], snap)
	if idemKey != "" {
		s.idempotency[tenantID+"\x00"+idemKey] = snap
	}
	delete(s.drafts, tenantID)
	ret := snap
	ret.Bundle = snap.Bundle.Clone()
	return ret, nil
}

func (s *VersionStore) Rollback(tenantID string, targetVersion int) (VersionSnapshot, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	list := s.versions[tenantID]
	if targetVersion <= 0 || targetVersion > len(list) {
		return VersionSnapshot{}, ErrVersionNotFound
	}
	src := list[targetVersion-1]
	snap := VersionSnapshot{
		Version:   len(list) + 1,
		Bundle:    src.Bundle.Clone(),
		Source:    "rollback",
		CreatedAt: time.Now().UTC(),
	}
	s.versions[tenantID] = append(list, snap)
	ret := snap
	ret.Bundle = snap.Bundle.Clone()
	return ret, nil
}

func (s *VersionStore) Current(tenantID string) (VersionSnapshot, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	list := s.versions[tenantID]
	if len(list) == 0 {
		return VersionSnapshot{}, false
	}
	snap := list[len(list)-1]
	snap.Bundle = snap.Bundle.Clone()
	return snap, true
}
