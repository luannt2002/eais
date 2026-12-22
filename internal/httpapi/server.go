package httpapi

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"sync"
	"sync/atomic"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/httpapi/middleware"
	"github.com/luannt2002/eais/internal/runtime"
	storecontracts "github.com/luannt2002/eais/internal/store/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/pkg/guardrails"
	"github.com/luannt2002/eais/pkg/httpsec"
	"github.com/luannt2002/eais/pkg/metrics"
)

const (
	maxAskBody      = 64 << 10
	maxAskMediaBody = maxAskBody + contracts.MaxAttachmentsPerTurn*contracts.MaxAttachmentDataURI
	maxIngestBody   = 1 << 10
	saveTimeout     = 5 * time.Second
	ingestTimeout   = 15 * time.Minute
)

const maxCommandBody = 8 << 10

type counters struct {
	Unauthenticated    atomic.Int64
	TraceSaveFailed    atomic.Int64
	UsageSaveFailed    atomic.Int64
	QuotaFailOpen      atomic.Int64
	lastQuotaWarnUnix  atomic.Int64
	lastDistRLWarnUnix atomic.Int64
	IngestDenied       atomic.Int64
	HostRejected       atomic.Int64
}

type authState struct {
	principals           map[string]contracts.Principal
	authenticator        auth.Authenticator
	delegation           *auth.DelegationService
	askRPM               int
	distributedRateLimit bool
	hostGuard            bool
	askLimiter           *httpsec.SlidingRateLimiter
	loginLimiter         *httpsec.SlidingRateLimiter
	trustedProxies       []*net.IPNet
	revokedBefore        sync.Map
}

type runtimeState struct {
	app            *runtime.App
	tenants        *tenantRouter
	st             runtime.Store
	baseCtx        context.Context
	bgWG           sync.WaitGroup
	askTimeout     time.Duration
	mediaSem       chan struct{}
	maxMediaBytes  int64
	enterpriseCfg  runtime.EnterpriseRAGConfig
	jobs           *ingestion.JobRegistry
	configLocks    *runtime.KeyedMutex
	coalescer      *middleware.MessageCoalescer
	features       config.FeatureConfig
	tenantLockMu   sync.Mutex
	tenantIngestMu map[contracts.TenantID]*sync.Mutex
}

type cacheState struct {
	answerCache *verifiedAnswerCache
	roomContext *roomContextStore
	draftCache  *draftAppCache
}

type sqlState struct {
	sqlTemplates *nl2sql.SQLTemplateRegistry
	sqlSessions  *nl2sql.SQLSessionStore
	sqlPacks     *nl2sql.SQLPackStore
	sqlPlanCache *nl2sql.SQLPlanCache
	sqlPricing   sqlCostPricing
}

type govState struct {
	auditChain traces.AuditChainStore
	approvals  approvals.Store
	confirm    *approvals.ConfirmService
	toolDLP    *guardrails.DLPGuard
}

type obsState struct {
	log              *slog.Logger
	cnt              counters
	metrics          *metrics.TenantRegistry
	flowLog          traces.FlowLogger
	failures         *traces.FailureRecorder
	blockMonitor     *traces.BlockMonitor
	inspectorEnabled bool
}

type server struct {
	authState
	runtimeState
	cacheState
	sqlState
	govState
	obsState
}

func newServer(a *runtime.App, principals map[string]contracts.Principal, log *slog.Logger) *server {
	srv, err := newServerE(a, principals, log)
	if err != nil {
		panic(fmt.Sprintf("newServer: %v", err))
	}
	return srv
}

func newServerE(a *runtime.App, principals map[string]contracts.Principal, log *slog.Logger) (*server, error) {
	cfg, err := config.Load(os.Getenv)
	if err != nil {
		return nil, err
	}
	return newServerWithConfig(a, principals, log, cfg)
}

func newServerWithConfig(a *runtime.App, principals map[string]contracts.Principal, log *slog.Logger, cfg config.Config) (*server, error) {
	ecfg, err := runtime.LoadEnterpriseRAGConfig(os.Getenv)
	if err != nil {
		if log != nil {
			log.Error("invalid enterprise RAG config", "err", traces.Sanitize(err.Error()))
		}
		return nil, fmt.Errorf("load enterprise RAG config: %w", err)
	}
	stores, err := initServerStores(a, log)
	if err != nil {
		return nil, err
	}
	toolDLP, err := guardrails.NewDLPGuard("vn_standard", nil)
	if err != nil {
		return nil, fmt.Errorf("init tool DLP guard: %w", err)
	}
	var coalescer *middleware.MessageCoalescer
	if cfg.RateLimit.CoalesceWindow > 0 {
		coalescer = middleware.NewMessageCoalescer(cfg.RateLimit.CoalesceWindow)
	}
	var blockMonitor *traces.BlockMonitor
	if a == nil || func() bool { _, ok := any(a.Store).(storecontracts.BlockEventStore); return !ok }() {
		blockMonitor = traces.NewPersistentBlockMonitor(cfg.Paths.BlockMonitorPath, 500)
	}
	mediaConc := cfg.HTTP.MaxAskMediaConcurrency
	if mediaConc <= 0 {
		mediaConc = 4
	}
	maxMediaBytes := cfg.HTTP.MaxAskMediaBytes
	if maxMediaBytes <= 0 {
		maxMediaBytes = maxAskMediaBody
	}
	srv := &server{
		authState: authState{
			principals:           principals,
			authenticator:        auth.NewStaticAuthenticator(principals),
			askRPM:               cfg.RateLimit.AskRPM,
			distributedRateLimit: cfg.RateLimit.Distributed,
			askLimiter:           httpsec.NewSlidingRateLimiter(cfg.RateLimit.AskRPM, time.Minute, 4096),
			loginLimiter:         httpsec.NewSlidingRateLimiter(cfg.RateLimit.LoginRPM, time.Minute, 4096),
			trustedProxies:       httpsec.ParseTrustedProxies(cfg.HTTP.TrustedProxies),
		},
		runtimeState: runtimeState{
			app:           a,
			tenants:       newTenantRouter(a),
			st:            a.Store,
			askTimeout:    cfg.HTTP.AskTimeout,
			mediaSem:      make(chan struct{}, mediaConc),
			maxMediaBytes: maxMediaBytes,
			enterpriseCfg: ecfg,
			jobs:          stores.jobs,
			configLocks:   runtime.NewKeyedMutex(),
			coalescer:     coalescer,
			features:      cfg.Features,
		},
		cacheState: cacheState{
			answerCache: newVerifiedAnswerCache(1024),
			roomContext: newRoomContextStore(2048, defaultRoomWindowMessages),
			draftCache:  newDraftAppCache(),
		},
		sqlState: sqlState{
			sqlTemplates: nl2sql.NewSQLTemplateRegistry(),
			sqlSessions:  nl2sql.NewSQLSessionStore(),
			sqlPacks:     nl2sql.NewSQLPackStore(),
			sqlPlanCache: nl2sql.NewSQLPlanCache(5 * time.Minute),
			sqlPricing:   loadSQLPricingFromEnv(os.Getenv),
		},
		govState: govState{
			auditChain: stores.audit,
			approvals:  stores.approvals,
			toolDLP:    toolDLP,
		},
		obsState: obsState{
			log:          log,
			metrics:      metrics.NewTenantRegistry(2048),
			flowLog:      traces.NoopFlowLogger{},
			failures:     stores.failures,
			blockMonitor: blockMonitor,
		},
	}
	confirmSvc, err := srv.buildConfirmService()
	if err != nil {
		return nil, err
	}
	srv.confirm = confirmSvc
	return srv, nil
}

func (s *server) shutdownCtx() context.Context {
	if s != nil && s.baseCtx != nil {
		return s.baseCtx
	}
	return context.Background()
}

func (s *server) waitBackground(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		s.bgWG.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-ctx.Done():
	}
}

func (s *server) withDelegation(del *auth.DelegationService, jwtAuth auth.Authenticator) *server {
	s.delegation = del
	if jwtAuth != nil {
		s.authenticator = auth.NewTokenRouterAuthenticator(jwtAuth, s.authenticator)
	}
	return s
}

func (s *server) appFor(pr contracts.Principal) (*runtime.App, bool) {
	if pr.TenantID == "" {
		return nil, false
	}
	if s.tenants != nil {
		if a, ok := s.tenants.ForTenant(pr.TenantID); ok {
			return a, true
		}
		return nil, false
	}
	if s.app != nil && string(pr.TenantID) == s.app.TenantID() {
		return s.app, true
	}
	return nil, false
}

const (
	maxEvidenceK     = 12
	defaultEvidenceK = 6
)

type evidenceRequest struct {
	Text string `json:"text"`
	K    int    `json:"k"`
}

type askRequest struct {
	Text            string                 `json:"text"`
	ConversationID  string                 `json:"conversation_id"`
	MessageID       string                 `json:"message_id"`
	Attachments     []contracts.Attachment `json:"attachments,omitempty"`
	RequestedOutput contracts.OutputKind   `json:"requested_output,omitempty"`
}
