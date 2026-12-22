package httpapi

import (
	"testing"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/internal/packloader"
	pgstore "github.com/luannt2002/eais/internal/store/pg"
	"github.com/luannt2002/eais/pkg/safenet"
)

var (
	_ safenet.WindowCounterStore = (*pgstore.Store)(nil)
	_ agentKeyStore              = (*pgstore.Store)(nil)
	_ auth.MemberLister          = (*pgstore.Store)(nil)
	_ byokKeyStore               = (*pgstore.Store)(nil)
	_ configDraftStore           = (*pgstore.Store)(nil)
	_ configVersionStore         = (*pgstore.Store)(nil)
	_ consentStore               = (*pgstore.Store)(nil)
	_ documentDeleter            = (*pgstore.Store)(nil)
	_ documentInspectorStore     = (*pgstore.Store)(nil)
	_ documentLister             = (*pgstore.Store)(nil)
	_ pgAnalyticsStore           = (*pgstore.Store)(nil)
	_ pgBlockEventStore          = (*pgstore.Store)(nil)
	_ pgRoomContextStore         = (*pgstore.Store)(nil)
	_ pgTimelineAnalyticsStore   = (*pgstore.Store)(nil)
	_ quotaConsumer              = (*pgstore.Store)(nil)
	_ reportReadStore            = (*pgstore.Store)(nil)
	_ riskAuditReader            = (*pgstore.Store)(nil)
	_ sessionRevoker             = (*pgstore.Store)(nil)
	_ subjectRevocationReader    = (*pgstore.Store)(nil)
	_ tenantAdvisoryLocker       = (*pgstore.Store)(nil)
	_ tenantInvalidationNotifier = (*pgstore.Store)(nil)
	_ tenantInvalidationWatcher  = (*pgstore.Store)(nil)
	_ packloader.ConfigSyncStore = (*pgstore.Store)(nil)
	_ tenantMemberStore          = (*pgstore.Store)(nil)
	_ toolCatalogStore           = (*pgstore.Store)(nil)
	_ workflowRunStore           = (*pgstore.Store)(nil)
	_ workflowRunLister          = (*pgstore.Store)(nil)
	_ modelPricingStore          = (*pgstore.Store)(nil)
)

func TestPGStoreSatisfiesAllHTTPAPIContracts(t *testing.T) {
	var st any = (*pgstore.Store)(nil)
	checks := []struct {
		name string
		ok   bool
	}{
		{"agentKeyStore", func() bool { _, ok := st.(agentKeyStore); return ok }()},
		{"auth.MemberLister", func() bool { _, ok := st.(auth.MemberLister); return ok }()},
		{"byokKeyStore", func() bool { _, ok := st.(byokKeyStore); return ok }()},
		{"configDraftStore", func() bool { _, ok := st.(configDraftStore); return ok }()},
		{"configVersionStore", func() bool { _, ok := st.(configVersionStore); return ok }()},
		{"consentStore", func() bool { _, ok := st.(consentStore); return ok }()},
		{"documentDeleter", func() bool { _, ok := st.(documentDeleter); return ok }()},
		{"documentInspectorStore", func() bool { _, ok := st.(documentInspectorStore); return ok }()},
		{"documentLister", func() bool { _, ok := st.(documentLister); return ok }()},
		{"pgAnalyticsStore", func() bool { _, ok := st.(pgAnalyticsStore); return ok }()},
		{"pgBlockEventStore", func() bool { _, ok := st.(pgBlockEventStore); return ok }()},
		{"pgRoomContextStore", func() bool { _, ok := st.(pgRoomContextStore); return ok }()},
		{"pgTimelineAnalyticsStore", func() bool { _, ok := st.(pgTimelineAnalyticsStore); return ok }()},
		{"quotaConsumer", func() bool { _, ok := st.(quotaConsumer); return ok }()},
		{"reportReadStore", func() bool { _, ok := st.(reportReadStore); return ok }()},
		{"riskAuditReader", func() bool { _, ok := st.(riskAuditReader); return ok }()},
		{"packloader.ConfigSyncStore", func() bool { _, ok := st.(packloader.ConfigSyncStore); return ok }()},
		{"tenantMemberStore", func() bool { _, ok := st.(tenantMemberStore); return ok }()},
		{"toolCatalogStore", func() bool { _, ok := st.(toolCatalogStore); return ok }()},
	}
	for _, c := range checks {
		if !c.ok {
			t.Fatalf("*pgstore.Store does not satisfy %s (would cause HTTP 501 in production)", c.name)
		}
	}
}
