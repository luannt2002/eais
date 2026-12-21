package httpapi

import (
	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/data/ingestion"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/execution/confirmtoken"
	"github.com/luannt2002/eais/execution/quota"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/observability/metrics"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/httpsec"
	"log/slog"
	"net"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"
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
	app              *runtime.App
	tenants          *tenantRouter
	st               runtime.Store
	log              *slog.Logger
	principals       map[string]contracts.Principal
	authenticator    auth.Authenticator
	delegation       *auth.DelegationService
	askTimeout       time.Duration
	hostGuard        bool
	inspectorEnabled bool
	cnt              counters
	metrics          *metrics.TenantRegistry
	auditChain       traces.AuditChainStore
	approvals        approvals.Store
	jobs             *ingestion.JobRegistry
	askLimiter       *httpsec.SlidingRateLimiter
	loginLimiter     *httpsec.SlidingRateLimiter
	trustedProxies   []*net.IPNet
	flowLog          traces.FlowLogger
	enterpriseCfg    runtime.EnterpriseRAGConfig
	failures         *traces.FailureRecorder
	blockMonitor     *traces.BlockMonitor
	answerCache      *verifiedAnswerCache
	roomContext      *roomContextStore
	configLocks      *runtime.KeyedMutex
	draftCache       *draftAppCache
	coalescer        *quota.MessageCoalescer
	revokedBefore    sync.Map
	tenantLockMu     sync.Mutex
	tenantIngestMu   map[contracts.TenantID]*sync.Mutex
	sqlTemplates     *sqlguard.SQLTemplateRegistry
	sqlSessions      *sqlguard.SQLSessionStore
	sqlPacks         *sqlguard.SQLPackStore
	sqlPlanCache     *sqlguard.SQLPlanCache
	sqlPricing       sqlCostPricing
	confirm          *confirmtoken.Service
}

func coalescerFromEnv() *quota.MessageCoalescer {
	raw := os.Getenv("EAIS_COALESCE_WINDOW_MS")
	if raw == "" {
		return nil
	}
	ms, err := strconv.Atoi(raw)
	if err != nil || ms <= 0 {
		return nil
	}
	return quota.NewMessageCoalescer(time.Duration(ms) * time.Millisecond)
}

func newServer(a *runtime.App, principals map[string]contracts.Principal, log *slog.Logger) *server {
	ecfg, err := runtime.LoadEnterpriseRAGConfig(os.Getenv)
	if err != nil && log != nil {
		log.Error("invalid enterprise RAG config, using safe defaults", "err", traces.Sanitize(err.Error()))
	}
	stores := initServerStores(a, log)
	return &server{
		app:            a,
		tenants:        newTenantRouter(a),
		st:             a.Store,
		log:            log,
		principals:     principals,
		authenticator:  auth.NewStaticAuthenticator(principals),
		askTimeout:     660 * time.Second,
		metrics:        metrics.NewTenantRegistry(2048),
		auditChain:     stores.audit,
		approvals:      stores.approvals,
		jobs:           stores.jobs,
		askLimiter:     httpsec.NewSlidingRateLimiter(httpsec.EnvRPM("EAIS_ASK_RPM", 120), time.Minute, 4096),
		loginLimiter:   httpsec.NewSlidingRateLimiter(httpsec.EnvRPM("EAIS_LOGIN_RPM", 20), time.Minute, 4096),
		trustedProxies: httpsec.ParseTrustedProxies(os.Getenv("EAIS_TRUSTED_PROXIES")),
		enterpriseCfg:  ecfg,
		sqlTemplates:   sqlguard.NewSQLTemplateRegistry(),
		sqlSessions:    sqlguard.NewSQLSessionStore(),
		sqlPacks:       sqlguard.NewSQLPackStore(),
		sqlPlanCache:   sqlguard.NewSQLPlanCache(5 * time.Minute),
		sqlPricing:     loadSQLPricingFromEnv(os.Getenv),
		failures:       stores.failures,
		blockMonitor:   traces.NewPersistentBlockMonitor(os.Getenv("EAIS_BLOCK_MONITOR_PATH"), 500),
		answerCache:    newVerifiedAnswerCache(1024),
		roomContext:    newRoomContextStore(2048, defaultRoomWindowMessages),
		configLocks:    runtime.NewKeyedMutex(),
		draftCache:     newDraftAppCache(),
		coalescer:      coalescerFromEnv(),
		flowLog:        traces.NoopFlowLogger{},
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
