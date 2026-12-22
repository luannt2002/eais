package runtime

import (
	"context"
	"fmt"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/rag"
	ragparse "github.com/luannt2002/eais/intelligence/rag/parse"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/pkg/safenet"
)

type EnterpriseRAGConfig struct {
	LayoutParserURL     string
	LayoutParserKey     string
	RetrievalStrategy   rag.RetrievalStrategy
	FullContextMaxRune  int
	CRAGEnabled         bool
	CRAGConfidentHigh   float64
	CRAGConfidentLow    float64
	CRAGTimeout         time.Duration
	TopK                int
	MMRLambda           float64
	ChunkMaxRunes       int
	EgressSSRFGuard     bool
	ExcludeSheets       []string
	LayoutMaxBatchBytes int
}

func LoadEnterpriseRAGConfig(getenv func(string) string) (EnterpriseRAGConfig, error) {
	if getenv == nil {
		getenv = func(string) string { return "" }
	}
	cfg := EnterpriseRAGConfig{
		LayoutParserURL:    strings.TrimSpace(getenv("EAIS_LAYOUT_PARSER_URL")),
		LayoutParserKey:    strings.TrimSpace(getenv("EAIS_LAYOUT_PARSER_KEY")),
		RetrievalStrategy:  rag.StrategyRAG,
		FullContextMaxRune: 32000,
		CRAGConfidentHigh:  0.65,
		CRAGConfidentLow:   0.35,
		CRAGTimeout:        5 * time.Second,
		MMRLambda:          0.7,
		ChunkMaxRunes:      1200,
		EgressSSRFGuard:    ParseBoolEnvDefault(getenv("EAIS_EGRESS_SSRF_GUARD"), true),
	}
	if raw := strings.ToUpper(strings.TrimSpace(getenv("EAIS_RETRIEVAL_STRATEGY"))); raw != "" {
		st := rag.RetrievalStrategy(raw)
		if !st.Valid() {
			return cfg, fmt.Errorf("EAIS_RETRIEVAL_STRATEGY invalid %q (expected AUTO, RAG, or FULL_CONTEXT)", raw)
		}
		cfg.RetrievalStrategy = st
	}
	if raw := strings.TrimSpace(getenv("EAIS_FULL_CONTEXT_MAX_RUNES")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return cfg, fmt.Errorf("EAIS_FULL_CONTEXT_MAX_RUNES must be a positive integer, got %q", raw)
		}
		cfg.FullContextMaxRune = n
	}
	cfg.CRAGEnabled = ParseBoolEnv(getenv("EAIS_CRAG_ENABLED"))
	if raw := strings.TrimSpace(getenv("EAIS_CRAG_CONFIDENT_HIGH")); raw != "" {
		v, err := strconv.ParseFloat(raw, 64)
		if err != nil || v <= 0 || v > 1 {
			return cfg, fmt.Errorf("EAIS_CRAG_CONFIDENT_HIGH must be in (0, 1], got %q", raw)
		}
		cfg.CRAGConfidentHigh = v
	}
	if raw := strings.TrimSpace(getenv("EAIS_XLSX_EXCLUDE_SHEETS")); raw != "" {
		for _, part := range strings.Split(raw, ",") {
			if s := strings.TrimSpace(part); s != "" {
				cfg.ExcludeSheets = append(cfg.ExcludeSheets, s)
			}
		}
	}
	if raw := strings.TrimSpace(getenv("EAIS_LAYOUT_MAX_BATCH_BYTES")); raw != "" {
		n, err := strconv.Atoi(raw)
		if err != nil || n <= 0 {
			return cfg, fmt.Errorf("EAIS_LAYOUT_MAX_BATCH_BYTES must be a positive integer, got %q", raw)
		}
		cfg.LayoutMaxBatchBytes = n
	}
	return cfg, nil
}

func ApplyTenantRAGOverrides(base EnterpriseRAGConfig, extra map[string]any) EnterpriseRAGConfig {
	if extra == nil {
		return base
	}
	raw, ok := extra["rag"].(map[string]any)
	if !ok {
		return base
	}
	out := base
	if v, ok := raw["crag_enabled"].(bool); ok {
		out.CRAGEnabled = v
	}
	if s, ok := raw["retrieval_strategy"].(string); ok {
		switch strings.ToLower(strings.TrimSpace(s)) {
		case "rag":
			out.RetrievalStrategy = rag.StrategyRAG
		case "auto", "adaptive":
			out.RetrievalStrategy = rag.StrategyAuto
		case "full_context":
			out.RetrievalStrategy = rag.StrategyFullContext
		}
	}
	if n, ok := ragInt(raw["top_k"]); ok && n >= 1 && n <= 20 {
		out.TopK = n
	}
	if v, ok := ragFloat(raw["mmr_lambda"]); ok && v >= 0.1 && v <= 1.0 {
		out.MMRLambda = v
	}
	if v, ok := ragFloat(raw["crag_confident_high"]); ok && v > 0 && v <= 1.0 {
		out.CRAGConfidentHigh = v
	}
	if v, ok := ragFloat(raw["crag_confident_low"]); ok && v >= 0 && v <= out.CRAGConfidentHigh {
		out.CRAGConfidentLow = v
	}
	if ms, ok := ragInt(raw["crag_timeout_ms"]); ok && ms >= 1000 && ms <= 15000 {
		out.CRAGTimeout = time.Duration(ms) * time.Millisecond
	}
	if n, ok := ragInt(raw["chunk_max_runes"]); ok && n >= 400 && n <= 4000 {
		out.ChunkMaxRunes = n
	}
	return out
}

func ragInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		return int(n), true
	case float64:
		return int(n), true
	default:
		return 0, false
	}
}

func ragFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

func BuildTieredParser(cfg EnterpriseRAGConfig, localPDF func(string) (string, error)) *rag.TieredParser {
	var sidecar ragparse.LayoutParser
	if cfg.LayoutParserURL != "" {
		client := &http.Client{Timeout: 30 * time.Second}
		if cfg.EgressSSRFGuard {
			client = safenet.NewClient(safenet.Options{Timeout: 30 * time.Second})
		}
		sidecar = &ragparse.BatchLayoutParser{
			Inner: &ragparse.HTTPLayoutParser{
				Endpoint: cfg.LayoutParserURL,
				APIKey:   cfg.LayoutParserKey,
				Client:   client,
			},
			MaxBatchBytes: cfg.LayoutMaxBatchBytes,
		}
	}
	return &rag.TieredParser{LocalPDF: localPDF, Sidecar: sidecar, ExcludeSheets: cfg.ExcludeSheets}
}

func BuildAutoContextualizer(summarizer rag.TextSummarizer) *rag.AutoContextualizer {
	return &rag.AutoContextualizer{Model: summarizer}
}

func WireKnowledgeRetriever(ix *rag.MemoryIndex, cfg EnterpriseRAGConfig, glossary *retrieve.WorkspaceGlossary, rewriter retrieve.QueryRewriter) pipeline.KnowledgeRetriever {
	if ix == nil {
		return nil
	}
	if glossary != nil {
		ix.Glossary = glossary
	}
	var base retrieve.Retriever = ix
	if cfg.RetrievalStrategy != rag.StrategyRAG {
		base = rag.NewAdaptiveRetriever(ix, cfg.RetrievalStrategy, cfg.FullContextMaxRune)
	}
	if cfg.CRAGEnabled && rewriter != nil {
		return &retrieve.CorrectiveRetriever{
			Base:          base,
			Rewriter:      rewriter,
			ConfidentHigh: cfg.CRAGConfidentHigh,
			ConfidentLow:  cfg.CRAGConfidentLow,
			Timeout:       cfg.CRAGTimeout,
		}
	}
	return base
}

func WrapDiverseRetriever(base pipeline.KnowledgeRetriever) pipeline.KnowledgeRetriever {
	return WrapDiverseRetrieverWithLambda(base, 0.7)
}

func WrapDiverseRetrieverWithLambda(base pipeline.KnowledgeRetriever, lambda float64) pipeline.KnowledgeRetriever {
	if base == nil {
		return nil
	}
	if lambda < 0.1 || lambda > 1.0 {
		lambda = 0.7
	}
	return &diverseRetriever{base: base, lambda: lambda}
}

type diverseRetriever struct {
	base   pipeline.KnowledgeRetriever
	lambda float64
}

func (d *diverseRetriever) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	ev, err := d.base.Retrieve(ctx, pr, query, k)
	if err != nil || len(ev) <= 2 {
		return ev, err
	}
	ranked := make([]retrieve.RankedChunk, len(ev))
	byID := make(map[string]contracts.Evidence, len(ev))
	for i, e := range ev {
		ranked[i] = retrieve.RankedChunk{ID: e.ID, Content: e.Text, Score: e.Confidence}
		byID[e.ID] = e
	}
	lambda := d.lambda
	if lambda < 0.1 || lambda > 1.0 {
		lambda = 0.7
	}
	filtered := retrieve.MMRFilter(ranked, lambda, 0.88, len(ev), 2)
	ordered := retrieve.ReorderLostInMiddle(filtered)
	out := make([]contracts.Evidence, 0, len(ordered))
	for _, r := range ordered {
		if e, ok := byID[r.ID]; ok {
			out = append(out, e)
		}
	}
	return out, nil
}

type glossaryRetriever struct {
	base     pipeline.KnowledgeRetriever
	glossary *retrieve.WorkspaceGlossary
}

func (g *glossaryRetriever) Retrieve(ctx context.Context, pr contracts.Principal, query string, k int) ([]contracts.Evidence, error) {
	epoch := ""
	if kq, ok := contracts.KnowledgeQueryFrom(ctx); ok {
		epoch = kq.EpochSignature
	}
	if expanded, ok := g.glossary.Expand(pr, epoch, query); ok {
		query = expanded
	}
	return g.base.Retrieve(ctx, pr, query, k)
}

func WrapKnowledgeWithGlossary(base pipeline.KnowledgeRetriever, tenantID contracts.TenantID, epoch string, terms map[string]string) pipeline.KnowledgeRetriever {
	if base == nil || len(terms) == 0 {
		return base
	}
	return &glossaryRetriever{
		base:     base,
		glossary: retrieve.NewWorkspaceGlossary(tenantID, "", epoch, terms),
	}
}

type pipelineToRAGRewriter struct {
	inner pipeline.QueryRewriter
}

func (p pipelineToRAGRewriter) Rewrite(ctx context.Context, query string, maxQueries int) ([]string, error) {
	if p.inner == nil || strings.TrimSpace(query) == "" {
		return nil, nil
	}
	res, err := p.inner.Rewrite(ctx, pipeline.RewriteRequest{Question: query})
	if err != nil {
		return nil, err
	}
	out := make([]string, 0, len(res.Questions))
	for _, q := range res.Questions {
		if trimmed := strings.TrimSpace(q); trimmed != "" {
			out = append(out, trimmed)
			if maxQueries > 0 && len(out) >= maxQueries {
				break
			}
		}
	}
	return out, nil
}

func WrapKnowledgeWithCRAG(base pipeline.KnowledgeRetriever, cfg EnterpriseRAGConfig, rewriter pipeline.QueryRewriter) pipeline.KnowledgeRetriever {
	if base == nil || !cfg.CRAGEnabled || rewriter == nil {
		return base
	}
	return &retrieve.CorrectiveRetriever{
		Base:          base,
		Rewriter:      pipelineToRAGRewriter{inner: rewriter},
		Sanitizer:     traces.Sanitize,
		ConfidentHigh: cfg.CRAGConfidentHigh,
	}
}

func OpenFailureRecorderFromEnv(path string, dlp *guardrails.DLPGuard) (*traces.FailureRecorder, io.Closer, error) {
	p := strings.TrimSpace(path)
	if p == "" {
		return nil, nil, nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o750); err != nil {
		return nil, nil, fmt.Errorf("failure flywheel mkdir: %w", err)
	}
	f, err := os.OpenFile(p, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return nil, nil, fmt.Errorf("failure flywheel open: %w", err)
	}
	var scrub func(string) (string, bool)
	if dlp != nil {
		scrub = dlp.Scrub
	}
	return traces.NewFailureRecorder(f, scrub), f, nil
}

func ParseBoolEnv(v string) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	return s == "1" || s == "true" || s == "yes"
}

func ParseBoolEnvDefault(v string, fallback bool) bool {
	s := strings.ToLower(strings.TrimSpace(v))
	if s == "" {
		return fallback
	}
	return s == "1" || s == "true" || s == "yes"
}
