package auth

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
)

const (
	defaultDelegationTTL = 1 * time.Hour
	maxDelegationTTL     = 8 * time.Hour
)

type DelegationRecord struct {
	ID        string
	TenantID  contracts.TenantID
	Subject   string
	AgentID   string
	Scopes    []string
	IssuedAt  time.Time
	ExpiresAt time.Time
	RevokedAt time.Time
}

func (r DelegationRecord) IsActive(now time.Time) bool {
	if r.ID == "" || !r.RevokedAt.IsZero() {
		return false
	}
	return now.Before(r.ExpiresAt)
}

type DelegationStore interface {
	SaveDelegation(ctx context.Context, rec DelegationRecord) error
	GetDelegation(ctx context.Context, delegationID string) (DelegationRecord, error)
	RevokeDelegation(ctx context.Context, tenantID contracts.TenantID, delegationID string) error
}

type AuditEvent struct {
	TenantID  contracts.TenantID
	ActorID   string
	ActorKind string
	Action    string
	Target    string
	Reason    string
}

type DelegateRequest struct {
	AgentID    string   `json:"agent_id"`
	Scopes     []string `json:"scopes"`
	TTLSeconds int      `json:"ttl_seconds,omitempty"`
}

type DelegateResponse struct {
	AccessToken   string                  `json:"access_token"`
	TokenType     string                  `json:"token_type"`
	ExpiresAt     time.Time               `json:"expires_at"`
	DelegationID  string                  `json:"delegation_id"`
	Principal     contracts.Principal     `json:"principal"`
	ExecutionMode contracts.ExecutionMode `json:"execution_mode"`
	AuditIdentity string                  `json:"audit_identity"`
}

type DelegationService struct {
	signer TokenCodec
	store  DelegationStore
	ttl    time.Duration
	now    func() time.Time
}

func NewDelegationService(signer TokenCodec, store DelegationStore, now func() time.Time) (*DelegationService, error) {
	if signer == nil {
		return nil, fmt.Errorf("delegation service: signer is required")
	}
	if store == nil {
		return nil, fmt.Errorf("delegation service: store is required")
	}
	if now == nil {
		now = time.Now
	}
	return &DelegationService{
		signer: signer,
		store:  store,
		ttl:    defaultDelegationTTL,
		now:    now,
	}, nil
}

func (s *DelegationService) DelegateToAgent(ctx context.Context, subject contracts.Principal, req DelegateRequest) (DelegateResponse, error) {
	agentID, cleanScopes, err := validateDelegation(subject, req)
	if err != nil {
		return DelegateResponse{}, err
	}
	ttl := s.ttl
	if req.TTLSeconds > 0 {
		ttl = min(time.Duration(req.TTLSeconds)*time.Second, maxDelegationTTL)
	}
	issuedAt := s.now().UTC()
	expiresAt := issuedAt.Add(ttl)
	did := uuid.NewString()

	rec := DelegationRecord{
		ID:        did,
		TenantID:  subject.TenantID,
		Subject:   subject.ID,
		AgentID:   agentID,
		Scopes:    cleanScopes,
		IssuedAt:  issuedAt,
		ExpiresAt: expiresAt,
	}
	if err := s.store.SaveDelegation(ctx, rec); err != nil {
		return DelegateResponse{}, contracts.Label(contracts.FaultCode, err)
	}
	tok, err := s.signer.Sign(TokenClaims{
		Subject:      subject.ID,
		TenantHint:   string(subject.TenantID),
		Roles:        slices.Clone(subject.Roles),
		DelegationID: did,
		AgentID:      agentID,
		Scopes:       cleanScopes,
		IssuedAt:     issuedAt.Unix(),
		ExpiresAt:    expiresAt.Unix(),
	})
	if err != nil {
		return DelegateResponse{}, contracts.Label(contracts.FaultCode, err)
	}
	delegated := subject.Clone()
	delegated.ActedBy = &contracts.Actor{
		ID:           agentID,
		Kind:         contracts.PrincipalAgent,
		DelegationID: did,
		Scopes:       slices.Clone(cleanScopes),
	}
	return DelegateResponse{
		AccessToken:   tok,
		TokenType:     "Bearer",
		ExpiresAt:     expiresAt,
		DelegationID:  did,
		Principal:     delegated,
		ExecutionMode: delegated.ExecutionMode(),
		AuditIdentity: delegated.AuditIdentity(),
	}, nil
}

func (s *DelegationService) RevokeDelegation(ctx context.Context, actor contracts.Principal, delegationID string) error {
	if err := actor.Validate(); err != nil {
		return err
	}
	if actor.ExecutionMode() == contracts.ModeAgentOnBehalfOfHuman {
		return contracts.Errorf(contracts.FaultPolicy, "delegated agents may not revoke delegations")
	}
	delegationID = strings.TrimSpace(delegationID)
	if delegationID == "" {
		return contracts.Errorf(contracts.FaultInput, "delegation_id is required")
	}
	tenantCtx := contracts.WithTenant(ctx, actor.TenantID)
	rec, err := s.store.GetDelegation(tenantCtx, delegationID)
	if err != nil {
		if err == ErrUnauthenticated {
			return nil
		}
		return contracts.Label(contracts.FaultCode, err)
	}
	if rec.TenantID != actor.TenantID {
		return nil
	}
	if rec.Subject != actor.ID && !actor.HasRole("admin") {
		return contracts.Errorf(contracts.FaultPolicy, "only the delegating user or an admin may revoke this delegation")
	}
	if err := s.store.RevokeDelegation(tenantCtx, actor.TenantID, delegationID); err != nil {
		return contracts.Label(contracts.FaultCode, err)
	}
	return nil
}

func validateDelegation(subject contracts.Principal, req DelegateRequest) (string, []string, error) {
	if err := subject.Validate(); err != nil {
		return "", nil, err
	}
	if subject.ExecutionMode() != contracts.ModeHumanDirect {
		return "", nil, contracts.Errorf(contracts.FaultPolicy, "only direct human users may delegate to an AI agent")
	}
	agentID := strings.TrimSpace(req.AgentID)
	if agentID == "" {
		return "", nil, contracts.Errorf(contracts.FaultInput, "agent_id is required")
	}
	if agentID == subject.ID {
		return "", nil, contracts.Errorf(contracts.FaultPolicy, "agent_id must differ from subject id")
	}
	if req.TTLSeconds < 0 {
		return "", nil, contracts.Errorf(contracts.FaultInput, "ttl_seconds must not be negative")
	}
	if len(req.Scopes) == 0 {
		return "", nil, contracts.Errorf(contracts.FaultInput, "explicit scopes are required for delegation")
	}
	clean := make([]string, 0, len(req.Scopes))
	for _, raw := range req.Scopes {
		sc := strings.TrimSpace(raw)
		if sc == "" {
			return "", nil, contracts.Errorf(contracts.FaultInput, "delegation scopes must not contain empty items")
		}
		if sc == contracts.ScopeInheritAll {
			return "", nil, contracts.Errorf(contracts.FaultPolicy, "wildcard scope '*' is forbidden for agent delegation")
		}
		if !slices.Contains(clean, sc) {
			clean = append(clean, sc)
		}
	}
	return agentID, clean, nil
}

type MemoryDelegationStore struct {
	mu      sync.RWMutex
	records map[string]DelegationRecord
	now     func() time.Time
}

func NewMemoryDelegationStore(now func() time.Time) *MemoryDelegationStore {
	if now == nil {
		now = time.Now
	}
	return &MemoryDelegationStore{records: map[string]DelegationRecord{}, now: now}
}

func (m *MemoryDelegationStore) SaveDelegation(_ context.Context, rec DelegationRecord) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec.Scopes = slices.Clone(rec.Scopes)
	m.records[rec.ID] = rec
	return nil
}

func (m *MemoryDelegationStore) GetDelegation(_ context.Context, delegationID string) (DelegationRecord, error) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	rec, ok := m.records[delegationID]
	if !ok {
		return DelegationRecord{}, ErrUnauthenticated
	}
	rec.Scopes = slices.Clone(rec.Scopes)
	return rec, nil
}

func (m *MemoryDelegationStore) RevokeDelegation(_ context.Context, tenantID contracts.TenantID, delegationID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	rec, ok := m.records[delegationID]
	if !ok || rec.TenantID != tenantID {
		return nil
	}
	rec.RevokedAt = m.now().UTC()
	m.records[delegationID] = rec
	return nil
}
