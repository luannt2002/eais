package runtime

import (
	"context"
	"errors"
	"fmt"
	"github.com/luannt2002/eais/intelligence/rag/retrieve"
	"github.com/luannt2002/eais/observability/telemetry"
	"log/slog"
	"math"
	"os"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/meta"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/intelligence/models"
	"github.com/luannt2002/eais/intelligence/rag"
	"github.com/luannt2002/eais/internal/packloader"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/plugins/discrepancy"
)

type Store interface {
	entityresolution.Directory
	sourceoftruth.Store
	pipeline.KnowledgeRetriever
	SaveDecision(ctx context.Context, rec traces.Record) (bool, error)
	Decision(ctx context.Context, traceID string) (traces.Record, error)
	SaveUsage(ctx context.Context, u pgstore.UsageRecord) (bool, error)
	Usage(ctx context.Context, traceID string) ([]pgstore.UsageRecord, error)
	SaveQuarantine(ctx context.Context, loadID string, recs []pgstore.QuarantineRecord) (int, error)
	Quarantine(ctx context.Context, loadID string) ([]pgstore.QuarantineRecord, error)
	Load(ctx context.Context, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []rag.Document) error
	Ping(ctx context.Context) error
	Ready(ctx context.Context) error
}

var _ Store = (*pgstore.Store)(nil)

type loadLedger interface {
	LoadWithVersion(ctx context.Context, info pgstore.LoadInfo, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []rag.Document) error
	LatestLoad(ctx context.Context) (pgstore.LoadRecord, error)
}

var _ loadLedger = (*pgstore.Store)(nil)

func ledgerOf(st Store) loadLedger {
	l, _ := any(st).(loadLedger)
	return l
}

const DataVersionNone = "(chưa ghi nhận lần nạp)"

type Config struct {
	Pack   string
	Data   string
	World  string
	Now    string
	Answer bool
}

type App struct {
	RT           *packloader.Runtime
	ConfigHash   string
	RAGOverrides map[string]any
	sm           ingestion.SourceMap
	DocsOnly     bool
	Store        Store
	DataRoot     string
	Clock        func() time.Time
	Model        *MeteredModel
	Telemetry    *telemetry.Recorder
	Vision       pipeline.VisionExtractor
	Audio        pipeline.AudioTranscriber

	Rewriter pipeline.QueryRewriter
	History  pipeline.ConversationHistory
	DLP      *guardrails.DLPGuard
	Log      *slog.Logger

	AfterRead func()

	ask atomic.Pointer[pipeline.Ask]

	Tools *discrepancy.Tools
	Cmds  map[string]*discrepancy.Pipeline
}

func NewApp(cfg Config, st Store, log *slog.Logger) (*App, error) {
	return newAppFromFS(cfg, os.DirFS(cfg.Pack), nil, cfg.Pack, st, log)
}

func (a *App) EnableHybrid() error {
	th, err := HybridThresholds(a.RT.Meta.RerankThresholds)
	if err != nil {
		return err
	}
	ps, ok := a.Store.(*pgstore.Store)
	if !ok {
		return errors.New("truy hồi lai cần kho PG (vector lưu ở bảng document_vectors)")
	}
	e, err := models.NewEmbedder(models.ServiceFromEnv("EMBED"))
	if err != nil {
		return err
	}
	sem := &rag.Semantic{
		Embedder:   e,
		Searcher:   ps.NewVectorSearcher(contracts.TenantID(a.RT.Meta.Tenant), e.Name()),
		Calibrator: buildCalibrator(th),
		MinScore:   th.MinScore,
		ChunkFloor: th.ChunkFloor,
		MinRatio:   th.MinRatio,
	}
	if os.Getenv("EAIS_RERANK_PROVIDER") != "" {
		r, err := models.NewReranker(models.ServiceFromEnv("RERANK"))
		if err != nil {
			return err
		}
		sem.Reranker = r
	}
	if v := os.Getenv("EAIS_RAG_POOL"); v != "" {
		if sem.Pool, err = strconv.Atoi(v); err != nil || sem.Pool <= 0 {
			return fmt.Errorf("EAIS_RAG_POOL %q phải là số nguyên dương", v)
		}
	}
	ps.SetTenantSemantic(contracts.TenantID(a.RT.Meta.Tenant), sem)
	a.Log.Warn("BẬT truy hồi lai: chữ đoạn tài liệu của tenant + câu hỏi gửi ra dịch vụ nhúng; câu hỏi + đoạn ứng viên gửi ra dịch vụ xếp lại (nếu bật)",
		"không_gian", e.Name(), "xếp_lại", sem.Reranker != nil, "min_score", sem.MinScore, "ngưỡng_của_model", th.Model, "chunk_floor", sem.ChunkFloor,
		"min_ratio", sem.MinRatio)
	return nil
}

func HybridThresholds(t *meta.RerankThresholds) (meta.RerankThresholds, error) {
	v := os.Getenv("EAIS_RAG_MIN_SCORE")
	if t == nil {
		var th meta.RerankThresholds
		if v != "" {
			var err error
			if th.MinScore, err = strconv.ParseFloat(v, 64); err != nil || !(th.MinScore >= 0) || math.IsInf(th.MinScore, 0) {
				return th, fmt.Errorf("EAIS_RAG_MIN_SCORE %q phải là số ≥ 0", v)
			}
		}
		return th, nil
	}
	if v != "" {
		return *t, fmt.Errorf("pack.yaml khai rerank_thresholds nên EAIS_RAG_MIN_SCORE (%q) phải trống: một nguồn ngưỡng", v)
	}
	model := ""
	if os.Getenv("EAIS_RERANK_PROVIDER") != "" {
		model = os.Getenv("EAIS_RERANK_MODEL")
	}
	if model != t.Model {
		return *t, fmt.Errorf("pack.yaml rerank_thresholds chọn cho model xếp lại %q nhưng EAIS_RERANK_MODEL đang là %q (EAIS_RERANK_PROVIDER trống = không xếp lại): "+
			"chọn lại ngưỡng cho model này rồi sửa pack, hoặc đặt lại model cũ", t.Model, model)
	}
	return *t, nil
}

func (a *App) ConfigureKnowledge() error {
	if a.RT.Meta.DLPProfile != "" || len(a.RT.Meta.CustomDLPPatterns) > 0 {
		custom := make([]guardrails.DLPRule, len(a.RT.Meta.CustomDLPPatterns))
		for i, r := range a.RT.Meta.CustomDLPPatterns {
			custom[i] = guardrails.DLPRule{Name: r.Name, Regex: r.Regex, Replacement: r.Replacement}
		}
		g, err := guardrails.NewDLPGuard(a.RT.Meta.DLPProfile, custom)
		if err != nil {
			return err
		}
		a.DLP = g
	}
	ps, ok := a.Store.(*pgstore.Store)
	if !ok {
		return nil
	}
	if err := ConfigureVectorBackend(ps); err != nil {
		return err
	}
	var scorer rag.LexicalScorer
	if a.RT.Meta.LexicalScoring == meta.LexicalBM25 {
		scorer = rag.DefaultBM25Scorer()
	}
	var cache *retrieve.RetrievalCache
	if a.RT.Meta.RetrievalCacheTTLSeconds > 0 {
		cache = retrieve.NewRetrievalCache(time.Duration(a.RT.Meta.RetrievalCacheTTLSeconds)*time.Second, 512)
	}
	var booster *retrieve.BoostEngine
	if len(a.RT.Meta.BoostRules) > 0 {
		rules := make([]retrieve.BoostRule, len(a.RT.Meta.BoostRules))
		for i, r := range a.RT.Meta.BoostRules {
			rules[i] = retrieve.BoostRule{
				Name:       r.Name,
				QueryRegex: r.QueryRegex,
				DocRegex:   r.DocRegex,
				Bonus:      r.Bonus,
				HeadBonus:  r.HeadBonus,
				HeadRunes:  r.HeadRunes,
			}
		}
		eng, err := retrieve.NewBoostEngine(rules)
		if err != nil {
			return err
		}
		booster = eng
	}
	ps.SetTenantKnowledge(contracts.TenantID(a.RT.Meta.Tenant), scorer, cache, booster)
	return nil
}

func buildCalibrator(th meta.RerankThresholds) retrieve.ScoreCalibrator {
	switch th.Calibration {
	case meta.CalibrationRelativePeak:
		return retrieve.RelativePeakCalibrator{MinRawPeak: th.MinRawPeak}
	case meta.CalibrationSigmoidLogit:
		return retrieve.SigmoidLogitCalibrator{Scale: th.SigmoidScale, Bias: th.SigmoidBias}
	default:
		return nil
	}
}

func ConfigureVectorBackend(ps *pgstore.Store) error {
	switch kind := strings.ToLower(strings.TrimSpace(os.Getenv("EAIS_VECTOR_BACKEND"))); kind {
	case "", "array":
		ps.VectorBackend = pgstore.ArrayVectorBackend{}
		return nil
	case "pgvector":
		b := pgstore.PgVectorBackend{Table: strings.TrimSpace(os.Getenv("EAIS_PGVECTOR_TABLE"))}
		if _, err := b.SchemaSQL(); err != nil {
			return err
		}
		ps.VectorBackend = b
		return nil
	default:
		return fmt.Errorf("EAIS_VECTOR_BACKEND %q không thuộc array | pgvector", kind)
	}
}

func (a *App) Embed(ctx context.Context) (string, error) {
	ps, ok := a.Store.(*pgstore.Store)
	if !ok {
		return "", nil
	}
	sem := ps.TenantRAG(contracts.TenantID(a.TenantID())).Semantic
	if sem == nil || sem.Embedder == nil {
		return "", nil
	}
	added, removed, err := ps.EmbedKnowledge(ctx, contracts.TenantID(a.TenantID()))
	if err != nil {
		return "", fmt.Errorf("nhúng kho tri thức: %w", err)
	}
	sum := fmt.Sprintf("%s: %d vector mới, %d xoá", sem.Embedder.Name(), added, removed)
	a.Log.Info("đã đồng bộ vector kho tri thức", "tenant", a.TenantID(), "vector", sum)
	return sum, nil
}
