package httpapi

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/observability/traces"
)

type sqlPersistenceStore interface {
	SaveSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack nl2sql.SQLPack) error
	SaveSQLPackWithTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, pack nl2sql.SQLPack) error
	GetSQLPack(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) (nl2sql.SQLPack, bool, error)
	SaveSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, tpl nl2sql.SQLReportTemplate) error
	ListSQLTemplates(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID) ([]nl2sql.SQLReportTemplate, error)
	GetSQLTemplate(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, id string) (nl2sql.SQLReportTemplate, bool, error)
	SaveSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, st nl2sql.SQLSessionState) error
	GetSQLSession(ctx context.Context, tenantID contracts.TenantID, ws contracts.WorkspaceID, sessionID string) (nl2sql.SQLSessionState, bool, error)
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

func (s *server) loadSQLPack(ctx context.Context, pr contracts.Principal) (nl2sql.SQLPack, bool, error) {
	if ps, ok := s.sqlPGStore(); ok {
		pack, found, err := ps.GetSQLPack(ctx, pr.TenantID, pr.WorkspaceID)
		if err != nil {
			return nl2sql.SQLPack{}, false, err
		}
		return pack, found, nil
	}
	if s.sqlPacks != nil {
		pack, found := s.sqlPacks.Get(nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)))
		return pack, found, nil
	}
	return nl2sql.SQLPack{}, false, nil
}

func (s *server) saveSQLPack(ctx context.Context, pr contracts.Principal, pack nl2sql.SQLPack) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLPack(ctx, pr.TenantID, pr.WorkspaceID, pack); err != nil {
			return err
		}
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if s.sqlPacks != nil {
		s.sqlPacks.Save(scope, pack)
	}
	if s.sqlPlanCache != nil {
		s.sqlPlanCache.InvalidateScope(scope)
	}
	s.invalidateSQLResultCacheScope(pr.TenantID, pr.WorkspaceID)
	s.notifySQLConfigChange(pr.TenantID)
	return nil
}

func (s *server) saveSQLPackWithTemplates(ctx context.Context, pr contracts.Principal, pack nl2sql.SQLPack) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLPackWithTemplates(ctx, pr.TenantID, pr.WorkspaceID, pack); err != nil {
			return err
		}
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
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
	s.invalidateSQLResultCacheScope(pr.TenantID, pr.WorkspaceID)
	s.notifySQLConfigChange(pr.TenantID)
	return nil
}

func (s *server) loadSQLSession(ctx context.Context, pr contracts.Principal, sid string) (nl2sql.SQLSessionState, bool, error) {
	if ps, ok := s.sqlPGStore(); ok {
		st, found, err := ps.GetSQLSession(ctx, pr.TenantID, pr.WorkspaceID, sid)
		if err != nil {
			return nl2sql.SQLSessionState{}, false, err
		}
		return st, found, nil
	}
	if s.sqlSessions != nil {
		st, found := s.sqlSessions.Get(nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), sid)
		return st, found, nil
	}
	return nl2sql.SQLSessionState{}, false, nil
}

func (s *server) saveSQLSession(ctx context.Context, pr contracts.Principal, st nl2sql.SQLSessionState) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, st); err != nil {
			return err
		}
	}
	if s.sqlSessions != nil {
		s.sqlSessions.Save(nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), st)
	}
	return nil
}

func (s *server) resetSQLSession(ctx context.Context, pr contracts.Principal, sid string) error {
	sid = strings.TrimSpace(sid)
	if sid == "" {
		return nil
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLSession(ctx, pr.TenantID, pr.WorkspaceID, nl2sql.SQLSessionState{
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

func (s *server) listSQLTemplates(ctx context.Context, pr contracts.Principal) ([]nl2sql.SQLReportTemplate, error) {
	if ps, ok := s.sqlPGStore(); ok {
		items, err := ps.ListSQLTemplates(ctx, pr.TenantID, pr.WorkspaceID)
		if err != nil {
			return nil, err
		}
		return items, nil
	}
	if s.sqlTemplates != nil {
		return s.sqlTemplates.List(nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))), nil
	}
	return nil, nil
}

func (s *server) getSQLTemplate(ctx context.Context, pr contracts.Principal, id string) (nl2sql.SQLReportTemplate, bool, error) {
	if ps, ok := s.sqlPGStore(); ok {
		tpl, found, err := ps.GetSQLTemplate(ctx, pr.TenantID, pr.WorkspaceID, id)
		if err != nil {
			return nl2sql.SQLReportTemplate{}, false, err
		}
		return tpl, found, nil
	}
	if s.sqlTemplates != nil {
		tpl, found := s.sqlTemplates.Get(nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)), id)
		return tpl, found, nil
	}
	return nl2sql.SQLReportTemplate{}, false, nil
}

func (s *server) saveSQLTemplate(ctx context.Context, pr contracts.Principal, tpl nl2sql.SQLReportTemplate) error {
	if ps, ok := s.sqlPGStore(); ok {
		if err := ps.SaveSQLTemplate(ctx, pr.TenantID, pr.WorkspaceID, tpl); err != nil {
			return err
		}
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if s.sqlTemplates != nil {
		if err := s.sqlTemplates.Save(scope, tpl); err != nil {
			return err
		}
	}
	if s.sqlPlanCache != nil {
		s.sqlPlanCache.InvalidateScope(scope)
	}
	s.invalidateSQLResultCacheScope(pr.TenantID, pr.WorkspaceID)
	s.notifySQLConfigChange(pr.TenantID)
	return nil
}

func (s *server) invalidateSQLResultCacheScope(tid contracts.TenantID, ws contracts.WorkspaceID) {
	if s.tenants != nil {
		if app, ok := s.tenants.ForTenant(tid); ok && app != nil {
			app.InvalidateSQLResultCacheScope(tid, ws)
		}
	}
	if s.app != nil {
		s.app.InvalidateSQLResultCacheScope(tid, ws)
	}
}

func (s *server) invalidateSQLResultCacheTenant(tid contracts.TenantID) {
	if s.tenants != nil {
		if app, ok := s.tenants.ForTenant(tid); ok && app != nil {
			app.InvalidateSQLResultCacheTenant(tid)
		}
	}
	if s.app != nil {
		s.app.InvalidateSQLResultCacheTenant(tid)
	}
}

func (s *server) notifySQLConfigChange(tid contracts.TenantID) {
	if n, ok := any(s.st).(tenantInvalidationNotifier); ok && n != nil {
		nctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		if err := n.NotifyTenantInvalidate(nctx, tid, "sql_config"); err != nil && s.log != nil {
			s.log.Warn("không gửi được tín hiệu cross-pod sql_config", "tenant", tid, "err", err)
		}
		cancel()
	}
}
