package runtime

import (
	"context"
	"log/slog"
	"os"
	"sync/atomic"
	"time"

	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/data/documents"
	"github.com/luannt2002/eais/data/entityresolution"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/data/sourceoftruth"
	"github.com/luannt2002/eais/execution/pipeline"
	"github.com/luannt2002/eais/internal/packloader"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/observability/telemetry"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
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
	Load(ctx context.Context, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []documents.Document) error
	Ping(ctx context.Context) error
	Ready(ctx context.Context) error
}

var _ Store = (*pgstore.Store)(nil)

type loadLedger interface {
	LoadWithVersion(ctx context.Context, info pgstore.LoadInfo, entities []entityresolution.Entity, facts []sourceoftruth.Fact, docs []documents.Document) error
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

	Tools     []string
	ToolInfos map[string]module.CommandToolInfo
	Cmds      map[string]module.CommandPipeline
}

func NewApp(cfg Config, st Store, log *slog.Logger) (*App, error) {
	return newAppFromFS(cfg, os.DirFS(cfg.Pack), nil, cfg.Pack, st, log)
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
	return nil
}
