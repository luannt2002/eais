package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
	"github.com/luannt2002/eais/observability/traces"
)

type sqlPersistenceStore interface {
	SaveSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack sqlguard.SQLPack) error
	SaveSQLPackWithTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack sqlguard.SQLPack) error
	GetSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) (sqlguard.SQLPack, bool, error)
	SaveSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, tpl sqlguard.SQLReportTemplate) error
	ListSQLTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) ([]sqlguard.SQLReportTemplate, error)
	GetSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, id string) (sqlguard.SQLReportTemplate, bool, error)
	SaveSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, st sqlguard.SQLSessionState) error
	GetSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, sessionID string) (sqlguard.SQLSessionState, bool, error)
}

func (s *server) writeSQLStoreError(w http.ResponseWriter, err error) {
	fault, msg := traces.SanitizeError(err)
	if s.log != nil {
		s.log.Error("sql persistence store error", "fault", fault, "err", msg)
	}
	writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
}

func (s *server) sqlPGStore() (sqlPersistenceStore, bool) {
	if s == nil || s.st == nil {
		return nil, false
	}
	ps, ok := any(s.st).(sqlPersistenceStore)
	return ps, ok && ps != nil
}

func (s *server) loadSQLPack(ctx context.Context, pr contracts.Principal) (sqlguard.SQLPack, bool, error) {
	if ps, ok := s.sqlPGStore(); ok {
		pack, found, err := ps.GetSQLPack(ctx, pr.TenantID, pr.WorkspaceID)
		if err != nil {
			return sqlguard.SQLPack{}, false, err
		}
		return pack, found, nil
	}
	if s.sqlPacks != nil {
		pack, found := s.sqlPacks.Get(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)))
		return pack, found, nil
	}
	return sqlguard.SQLPack{}, false, nil
}

func (s *server) saveSQLPack(ctx context.Context, pr contracts.Principal, pack sqlguard.SQLPack) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLPack(ctx, pr.TenantID, pr.WorkspaceID, pack); err != nil {
			return err
		}
	}
	scope := sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if s.sqlPacks != nil {
		s.sqlPacks.Save(scope, pack)
	}
	if s.sqlPlanCache != nil {
		s.sqlPlanCache.InvalidateScope(scope)
	}
	return nil
}

func (s *server) saveSQLPackWithTemplates(ctx context.Context, pr contracts.Principal, pack sqlguard.SQLPack) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLPackWithTemplates(ctx, pr.TenantID, pr.WorkspaceID, pack); err != nil {
			return err
		}
	}
	scope := sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if s.sqlPacks != nil {
		s.sqlPacks.Save(scope, pack)
	}
	if s.sqlPlanCache != nil {
		s.sqlPlanCache.InvalidateScope(scope)
	}
	if s.sqlTemplates != nil {
		for _, tpl := range pack.SQLTemplates {
			if err := s.sqlTemplates.Save(scope, tpl); err != nil {
				return err
			}
		}
	}
	return nil
}

func (s *server) loadSQLSession(ctx context.Context, pr contracts.Principal, sid string) (sqlguard.SQLSessionState, bool, error) {
	if ps, ok := s.sqlPGStore(); ok {
		st, found, err := ps.GetSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sid)
		if err != nil {
			return sqlguard.SQLSessionState{}, false, err
		}
		return st, found, nil
	}
	if s.sqlSessions != nil {
		st, found := s.sqlSessions.Get(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), sid)
		return st, found, nil
	}
	return sqlguard.SQLSessionState{}, false, nil
}

func (s *server) saveSQLSession(ctx context.Context, pr contracts.Principal, st sqlguard.SQLSessionState) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, st); err != nil {
			return err
		}
	}
	if s.sqlSessions != nil {
		s.sqlSessions.Save(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), st)
	}
	return nil
}

func (s *server) resetSQLSession(ctx context.Context, pr contracts.Principal, sid string) error {
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return nil
	}
	scope := sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sqlguard.SQLSessionState{
			SessionID: sid,
			TenantID:  scope,
			UpdatedAt: time.Now().UTC(),
		}); err != nil {
			return err
		}
	}
	if s.sqlSessions != nil {
		s.sqlSessions.Delete(scope, sid)
	}
	return nil
}

func (s *server) listSQLTemplates(ctx context.Context, pr contracts.Principal) ([]sqlguard.SQLReportTemplate, error) {
	if ps, ok := s.sqlPGStore(); ok {
		items, err := ps.ListSQLTemplates(ctx, pr.TenantID, pr.WorkspaceID)
		if err != nil {
			return nil, err
		}
		return items, nil
	}
	if s.sqlTemplates != nil {
		return s.sqlTemplates.List(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))), nil
	}
	return nil, nil
}

func (s *server) getSQLTemplate(ctx context.Context, pr contracts.Principal, id string) (sqlguard.SQLReportTemplate, bool, error) {
	if ps, ok := s.sqlPGStore(); ok {
		tpl, found, err := ps.GetSQLTemplate(ctx, pr.TenantID, pr.WorkspaceID, id)
		if err != nil {
			return sqlguard.SQLReportTemplate{}, false, err
		}
		return tpl, found, nil
	}
	if s.sqlTemplates != nil {
		tpl, found := s.sqlTemplates.Get(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), id)
		return tpl, found, nil
	}
	return sqlguard.SQLReportTemplate{}, false, nil
}

func (s *server) saveSQLTemplate(ctx context.Context, pr contracts.Principal, tpl sqlguard.SQLReportTemplate) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLTemplate(ctx, pr.TenantID, pr.WorkspaceID, tpl); err != nil {
			return err
		}
	}
	if s.sqlTemplates != nil {
		return s.sqlTemplates.Save(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), tpl)
	}
	return nil
}
