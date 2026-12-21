package nl2sql

import (
	"sync"

	"github.com/luannt2002/eais/pkg/sqlguard"
)

type SQLPack struct {
	Tenant           string               `json:"tenant"`
	DSNEnv           string               `json:"dsn_env,omitempty"`
	EncryptedDSN     string               `json:"encrypted_dsn,omitempty"`
	DBTarget         string               `json:"db_target,omitempty"`
	WritePolicy      sqlguard.WritePolicy `json:"write_policy,omitempty"`
	AllowedTables    []string             `json:"allowed_tables"`
	RequiredSlots    []string             `json:"required_slots,omitempty"`
	SlotSpecs        []SlotSpec           `json:"slot_specs,omitempty"`
	EntityLookups    []EntityLookupSpec   `json:"entity_lookups,omitempty"`
	RowScopeRules    []RowScopeRule       `json:"row_scope_rules,omitempty"`
	SensitiveColumns []string             `json:"sensitive_columns,omitempty"`
	TablesSemantic   []TableSchema        `json:"tables_semantic,omitempty"`
	Relationships    []JoinRelation       `json:"relationships,omitempty"`
	BusinessRules    []string             `json:"business_rules,omitempty"`
	VerifiedExamples []VerifiedSQLExample `json:"verified_examples,omitempty"`
	Breakdown        *BreakdownSpec       `json:"breakdown,omitempty"`
	SQLTemplates     []SQLReportTemplate  `json:"sql_templates,omitempty"`
}

func (p SQLPack) SchemaSnapshot() SchemaSnapshot {
	return SchemaSnapshot{
		Tables:           p.TablesSemantic,
		Relationships:    p.Relationships,
		BusinessRules:    p.BusinessRules,
		VerifiedExamples: p.VerifiedExamples,
	}
}

type SQLPackStore struct {
	mu    sync.RWMutex
	items map[string]SQLPack
}

func NewSQLPackStore() *SQLPackStore {
	return &SQLPackStore{items: make(map[string]SQLPack)}
}

func (s *SQLPackStore) Save(scope string, pack SQLPack) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.items[scope] = pack
}

func (s *SQLPackStore) Get(scope string) (SQLPack, bool) {
	if s == nil {
		return SQLPack{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	p, ok := s.items[scope]
	return p, ok
}
