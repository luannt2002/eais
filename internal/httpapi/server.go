package httpapi

import (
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
	"github.com/luannt2002/eais/execution/confirmtoken"
	"github.com/luannt2002/eais/execution/quota"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/internal/config"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/metrics"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/httpsec"
	"github.com/luannt2002/eais/reliability/guard"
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
	Unauthenticated atomic.Int64
	TraceSaveFailed atomic.Int64
	UsageSaveFailed atomic.Int64
	IngestDenied    atomic.Int64
	HostRejected    atomic.Int64
}

type server struct {
	app                  *runtime.App
	tenants              *tenantRouter
	st                   runtime.Store
	log                  *slog.Logger
	principals           map[string]contracts.Principal
	authenticator        auth.Authenticator
	delegation           *auth.DelegationService
	askTimeout           time.Duration
	askRPM               int
	distributedRateLimit bool
	hostGuard            bool
	inspectorEnabled     bool
	cnt                  counters
	metrics              *metrics.TenantRegistry
	auditChain           traces.AuditChainStore
	approvals            approvals.Store
	jobs                 *ingestion.JobRegistry
	askLimiter           *httpsec.SlidingRateLimiter
	loginLimiter         *httpsec.SlidingRateLimiter
	trustedProxies       []*net.IPNet
	flowLog              traces.FlowLogger
	enterpriseCfg        runtime.EnterpriseRAGConfig
	failures             *traces.FailureRecorder
	blockMonitor         *traces.BlockMonitor
	answerCache          *verifiedAnswerCache
	roomContext          *roomContextStore
	configLocks          *runtime.KeyedMutex
	draftCache           *draftAppCache
	coalescer            *quota.MessageCoalescer
	revokedBefore        sync.Map
	tenantLockMu         sync.Mutex
	tenantIngestMu       map[contracts.TenantID]*sync.Mutex
	sqlTemplates         *sqlguard.SQLTemplateRegistry
	sqlSessions          *sqlguard.SQLSessionStore
	sqlPacks             *sqlguard.SQLPackStore
	sqlPlanCache         *sqlguard.SQLPlanCache
	sqlPricing           sqlCostPricing
	confirm              *confirmtoken.Service
	toolDLP              *guard.DLPGuard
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
	toolDLP, err := guard.NewDLPGuard("vn_standard", nil)
	if err != nil {
		return nil, fmt.Errorf("init tool DLP guard: %w", err)
	}
	var coalescer *quota.MessageCoalescer
	if cfg.RateLimit.CoalesceWindow > 0 {
		coalescer = quota.NewMessageCoalescer(cfg.RateLimit.CoalesceWindow)
	}
	srv := &server{
		app:                  a,
		tenants:              newTenantRouter(a),
		st:                   a.Store,
		log:                  log,
		principals:           principals,
		authenticator:        auth.NewStaticAuthenticator(principals),
		askTimeout:           cfg.HTTP.AskTimeout,
		askRPM:               cfg.RateLimit.AskRPM,
		distributedRateLimit: cfg.RateLimit.Distributed,
		metrics:              metrics.NewTenantRegistry(2048),
		auditChain:           stores.audit,
		approvals:            stores.approvals,
		jobs:                 stores.jobs,
		askLimiter:           httpsec.NewSlidingRateLimiter(cfg.RateLimit.AskRPM, time.Minute, 4096),
		loginLimiter:         httpsec.NewSlidingRateLimiter(cfg.RateLimit.LoginRPM, time.Minute, 4096),
		trustedProxies:       httpsec.ParseTrustedProxies(cfg.HTTP.TrustedProxies),
		enterpriseCfg:        ecfg,
		sqlTemplates:         sqlguard.NewSQLTemplateRegistry(),
		sqlSessions:          sqlguard.NewSQLSessionStore(),
		sqlPacks:             sqlguard.NewSQLPackStore(),
		sqlPlanCache:         sqlguard.NewSQLPlanCache(5 * time.Minute),
		sqlPricing:           loadSQLPricingFromEnv(os.Getenv),
		failures:             stores.failures,
		blockMonitor:         traces.NewPersistentBlockMonitor(cfg.Paths.BlockMonitorPath, 500),
		answerCache:          newVerifiedAnswerCache(1024),
		roomContext:          newRoomContextStore(2048, defaultRoomWindowMessages),
		configLocks:          runtime.NewKeyedMutex(),
		draftCache:           newDraftAppCache(),
		coalescer:            coalescer,
		flowLog:              traces.NoopFlowLogger{},
		toolDLP:              toolDLP,
	}
	confirmSvc, err := srv.buildConfirmService()
	if err != nil {
		return nil, err
	}
	srv.confirm = confirmSvc
	return srv, nil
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

type errBody struct {
	Error   string `json:"error"`
	Fault   string `json:"fault,omitempty"`
	TraceID string `json:"trace_id,omitempty"`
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
