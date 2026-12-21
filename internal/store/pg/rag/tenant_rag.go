package rag

import (
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
)

type TenantRAGConfig struct {
	Semantic      *rag.Semantic
	LexicalScorer rag.LexicalScorer
	Booster       *retrieve.BoostEngine
	Cache         *retrieve.RetrievalCache
}

func (s *RAGRepo) SetTenantSemantic(tenant contracts.TenantID, sem *rag.Semantic) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if tenant == "" {
		s.Semantic = sem
		return
	}
	if s.tenantRAG == nil {
		s.tenantRAG = map[contracts.TenantID]TenantRAGConfig{}
	}
	cfg := s.tenantRAG[tenant]
	cfg.Semantic = sem
	s.tenantRAG[tenant] = cfg
	delete(s.know, tenant)
}

func (s *RAGRepo) SetTenantKnowledge(tenant contracts.TenantID, scorer rag.LexicalScorer, cache *retrieve.RetrievalCache, booster *retrieve.BoostEngine) {
	if s == nil {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if tenant == "" {
		if scorer != nil {
			s.LexicalScorer = scorer
		}
		if cache != nil {
			s.Cache = cache
		}
		if booster != nil {
			s.Booster = booster
		}
		return
	}
	if s.tenantRAG == nil {
		s.tenantRAG = map[contracts.TenantID]TenantRAGConfig{}
	}
	cfg := s.tenantRAG[tenant]
	if scorer != nil {
		cfg.LexicalScorer = scorer
	}
	if cache != nil {
		cfg.Cache = cache
	}
	if booster != nil {
		cfg.Booster = booster
	}
	s.tenantRAG[tenant] = cfg
	delete(s.know, tenant)
}

func (s *RAGRepo) TenantRAG(tenant contracts.TenantID) TenantRAGConfig {
	return s.ragConfigFor(tenant)
}

func (s *RAGRepo) ragConfigFor(tenant contracts.TenantID) TenantRAGConfig {
	s.mu.Lock()
	cfg, ok := s.tenantRAG[tenant]
	s.mu.Unlock()
	if !ok {
		return TenantRAGConfig{
			Semantic:      s.Semantic,
			LexicalScorer: s.LexicalScorer,
			Booster:       s.Booster,
			Cache:         s.Cache,
		}
	}
	if cfg.Semantic == nil {
		cfg.Semantic = s.Semantic
	}
	if cfg.LexicalScorer == nil {
		cfg.LexicalScorer = s.LexicalScorer
	}
	if cfg.Booster == nil {
		cfg.Booster = s.Booster
	}
	if cfg.Cache == nil {
		cfg.Cache = s.Cache
	}
	return cfg
}
