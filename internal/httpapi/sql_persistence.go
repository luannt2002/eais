package httpapi

import (
	"context"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/sqlguard"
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

func (s *server) sqlPGStore() (sqlPersistenceStore, bool) {
	if s == nil || s.st == nil {
		return nil, false
	}
	ps, ok := any(s.st).(sqlPersistenceStore)
	return ps, ok && ps != nil
}

func (s *server) loadSQLPack(ctx context.Context, pr contracts.Principal) (sqlguard.SQLPack, bool) {
	if ps, ok := s.sqlPGStore(); ok {
		if pack, found, err := ps.GetSQLPack(ctx, pr.TenantID, pr.WorkspaceID); err == nil && found {
			return pack, true
		}
	}
	if s.sqlPacks != nil {
		return s.sqlPacks.Get(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)))
	}
	return sqlguard.SQLPack{}, false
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

func (s *server) loadSQLSession(ctx context.Context, pr contracts.Principal, sid string) (sqlguard.SQLSessionState, bool) {
	if ps, ok := s.sqlPGStore(); ok {
		if st, found, err := ps.GetSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sid); err == nil && found {
			return st, true
		}
	}
	if s.sqlSessions != nil {
		return s.sqlSessions.Get(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), sid)
	}
	return sqlguard.SQLSessionState{}, false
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

func (s *server) resetSQLSession(ctx context.Context, pr contracts.Principal, sid string) {
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return
	}
	scope := sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if s.sqlSessions != nil {
		s.sqlSessions.Delete(scope, sid)
	}
	if ps, ok := s.sqlPGStore(); ok {
		_ = ps.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sqlguard.SQLSessionState{
			SessionID: sid,
			TenantID:  scope,
			UpdatedAt: time.Now().UTC(),
		})
	}
}

func (s *server) listSQLTemplates(ctx context.Context, pr contracts.Principal) []sqlguard.SQLReportTemplate {
	if ps, ok := s.sqlPGStore(); ok {
		if items, err := ps.ListSQLTemplates(ctx, pr.TenantID, pr.WorkspaceID); err == nil && len(items) > 0 {
			return items
		}
	}
	if s.sqlTemplates != nil {
		return s.sqlTemplates.List(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)))
	}
	return nil
}

func (s *server) getSQLTemplate(ctx context.Context, pr contracts.Principal, id string) (sqlguard.SQLReportTemplate, bool) {
	if ps, ok := s.sqlPGStore(); ok {
		if tpl, found, err := ps.GetSQLTemplate(ctx, pr.TenantID, pr.WorkspaceID, id); err == nil && found {
			return tpl, true
		}
	}
	if s.sqlTemplates != nil {
		return s.sqlTemplates.Get(sqlguard.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), id)
	}
	return sqlguard.SQLReportTemplate{}, false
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
