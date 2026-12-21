package pg

import (
	"context"
	"fmt"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/execution/quota"
	"github.com/luannt2002/eais/internal/store/pg/auth"
	"github.com/luannt2002/eais/internal/store/pg/governance"
	"github.com/luannt2002/eais/internal/store/pg/obs"
	"github.com/luannt2002/eais/internal/store/pg/org"
	"github.com/luannt2002/eais/internal/store/pg/pgtx"
	"github.com/luannt2002/eais/internal/store/pg/rag"
	"github.com/luannt2002/eais/internal/store/pg/reports"
	"github.com/luannt2002/eais/internal/store/pg/sqlagent"
	"github.com/luannt2002/eais/plugins/reconcile"
)

const DefaultTablePrefix = auth.DefaultTablePrefix

type (
	AgentKeyMeta    = auth.AgentKeyMeta
	CreatedAgentKey = auth.CreatedAgentKey
	TenantMemberRow = auth.TenantMemberRow

	WorkspaceRow       = org.WorkspaceRow
	WorkspaceMemberRow = org.WorkspaceMemberRow
	AgentRow           = org.AgentRow
	DataSourceRow      = org.DataSourceRow

	LoadInfo              = rag.LoadInfo
	LoadRecord            = rag.LoadRecord
	TenantRAGConfig       = rag.TenantRAGConfig
	VectorBackend         = rag.VectorBackend
	ArrayVectorBackend    = rag.ArrayVectorBackend
	PgVectorBackend       = rag.PgVectorBackend
	VectorHit             = rag.VectorHit
	PGConversationHistory = rag.PGConversationHistory

	PGApprovalStore   = governance.PGApprovalStore
	PGAuditChainStore = governance.PGAuditChainStore
	IngestJobRecord   = governance.IngestJobRecord
	ModelPricing      = governance.ModelPricing

	QuarantineRecord = obs.QuarantineRecord
	PGJobStore       = obs.PGJobStore
	UsageRecord      = obs.UsageRecord

	PGReportStore = reports.PGReportStore
	PGTicketStore = reports.PGTicketStore
)

var (
	KnowledgeSQL                = rag.KnowledgeSQL
	ListTablesFromDSN           = org.ListTablesFromDSN
	TestReadOnlyDSN             = sqlagent.TestReadOnlyDSN
	IntrospectSchemaFromEnv     = sqlagent.IntrospectSchemaFromEnv
	IntrospectSchemaFromDSN     = sqlagent.IntrospectSchemaFromDSN
	ExecApprovedWriteSQL        = sqlagent.ExecApprovedWriteSQL
	ExecApprovedWriteSQLFromDSN = sqlagent.ExecApprovedWriteSQLFromDSN
)

func NewPGApprovalStore(st *Store) (*PGApprovalStore, error) {
	var db *pgtx.DB
	if st != nil {
		db = st.db
	}
	return governance.NewPGApprovalStore(db)
}

func NewPGAuditChainStore(st *Store) (*PGAuditChainStore, error) {
	var db *pgtx.DB
	if st != nil {
		db = st.db
	}
	return governance.NewPGAuditChainStore(db)
}

func NewPGConversationHistory(st *Store) (*PGConversationHistory, error) {
	var db *pgtx.DB
	if st != nil {
		db = st.db
	}
	return rag.NewPGConversationHistory(db)
}

func NewPGJobStore(st *Store, tenantID contracts.TenantID) (*PGJobStore, error) {
	var db *pgtx.DB
	if st != nil {
		db = st.db
	}
	return obs.NewPGJobStore(db, tenantID)
}

func NewPGReportStore(db TenantTxBeginner, opt reconcile.Options) *PGReportStore {
	return reports.NewPGReportStore(db, opt)
}

func NewPGTicketStore(db TenantTxBeginner) *PGTicketStore {
	return reports.NewPGTicketStore(db)
}

func (s *Store) SaveIngestJob(ctx context.Context, rec IngestJobRecord) error {
	if s == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.GovRepo.SaveIngestJob(ctx, rec)
}

func (s *Store) GetIngestJob(ctx context.Context, tenantID contracts.TenantID, jobID string) (IngestJobRecord, bool, error) {
	if s == nil {
		return IngestJobRecord{}, false, fmt.Errorf("pgstore: store is not initialized")
	}
	return s.GovRepo.GetIngestJob(ctx, tenantID, jobID)
}

func (s *Store) ConsumeQuota(ctx context.Context, tenantID contracts.TenantID, period string, amount int64, cfg quota.QuotaConfig) (quota.ConsumeDecision, error) {
	if s == nil {
		return quota.ConsumeDecision{}, fmt.Errorf("pgstore: store is not initialized")
	}
	return s.GovRepo.ConsumeQuota(ctx, tenantID, period, amount, cfg)
}

func (s *Store) SaveConfigDraft(ctx context.Context, tenantID contracts.TenantID, expectedVersion int, bundle overlay.ConfigBundle) error {
	if s == nil {
		return fmt.Errorf("pgstore: store is not initialized")
	}
	return s.GovRepo.SaveConfigDraft(ctx, tenantID, expectedVersion, bundle)
}

func (s *Store) PublishConfigDraft(ctx context.Context, tenantID contracts.TenantID, expectedVersion int) (overlay.VersionSnapshot, error) {
	if s == nil {
		return overlay.VersionSnapshot{}, fmt.Errorf("pgstore: store is not initialized")
	}
	return s.GovRepo.PublishConfigDraft(ctx, tenantID, expectedVersion)
}

func (s *Store) SearchVectorsTopK(ctx context.Context, tenantID contracts.TenantID, space string, queryVec []float32, k int) ([]VectorHit, error) {
	if s == nil {
		return nil, fmt.Errorf("pgstore: store is not initialized")
	}
	return s.RAGRepo.SearchVectorsTopK(ctx, tenantID, space, queryVec, k)
}
