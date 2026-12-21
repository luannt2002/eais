package contracts

import (
	"context"

	corecontracts "github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
)

type SQLPersistenceStore interface {
	SaveSQLPack(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID, pack nl2sql.SQLPack) error
	SaveSQLPackWithTemplates(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID, pack nl2sql.SQLPack) error
	GetSQLPack(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID) (nl2sql.SQLPack, bool, error)
	SaveSQLTemplate(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID, tpl nl2sql.SQLReportTemplate) error
	ListSQLTemplates(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error)
	GetSQLTemplate(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID, id string) (nl2sql.SQLReportTemplate, bool, error)
	SaveSQLSession(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID, st nl2sql.SQLSessionState) error
	GetSQLSession(ctx context.Context, tenantID corecontracts.TenantID, ws corecontracts.WorkspaceID, sessionID string) (nl2sql.SQLSessionState, bool, error)
}
