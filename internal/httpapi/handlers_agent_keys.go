package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/auth"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type agentKeyStore interface {
	CreateAgentKey(ctx context.Context, tenantID contracts.TenantID, ownerSub, name string, scopes []string) (pgstore.CreatedAgentKey, error)
	ListAgentKeys(ctx context.Context, tenantID contracts.TenantID) ([]pgstore.AgentKeyMeta, error)
	RevokeAgentKey(ctx context.Context, tenantID contracts.TenantID, id string) (int64, error)
	AuthenticateAgentKey(ctx context.Context, rawKey string) (contracts.Principal, error)
}

type agentKeyRouterAuth struct {
	keys     agentKeyStore
	fallback auth.Authenticator
}

func wrapAgentKeyAuth(st any, next auth.Authenticator) auth.Authenticator {
	ks, ok := st.(agentKeyStore)
	if !ok || next == nil {
		return next
	}
	return &agentKeyRouterAuth{keys: ks, fallback: next}
}

func (a *agentKeyRouterAuth) Authenticate(ctx context.Context, token string) (contracts.Principal, error) {
	if strings.HasPrefix(strings.TrimSpace(token), pgstore.AgentKeyPrefix) {
		return a.keys.AuthenticateAgentKey(ctx, strings.TrimSpace(token))
	}
	return a.fallback.Authenticate(ctx, token)
}

func (s *server) agentKeysList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để xem danh sách khóa Agent", Fault: contracts.FaultPolicy})
		return
	}
	ks, ok := any(s.st).(agentKeyStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khóa Agent dài hạn", Fault: contracts.FaultCode})
		return
	}
	rows, err := ks.ListAgentKeys(r.Context(), pr.TenantID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"tenant_id": pr.TenantID, "keys": rows})
}

func (s *server) agentKeysCreate(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để tạo khóa Agent", Fault: contracts.FaultPolicy})
		return
	}
	ks, ok := any(s.st).(agentKeyStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khóa Agent dài hạn", Fault: contracts.FaultCode})
		return
	}
	var req struct {
		Name   string   `json:"name"`
		Scopes []string `json:"scopes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 8<<10)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON tạo khóa Agent không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	created, err := ks.CreateAgentKey(r.Context(), pr.TenantID, pr.ID, req.Name, req.Scopes)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, created.ID, "agent_key.create", map[string]any{
		"actor": pr.ID, "name": created.Name, "key_prefix": created.KeyPrefix, "scopes": created.Scopes,
	}, time.Now().UTC())
	writeJSON(w, http.StatusCreated, created)
}

func (s *server) agentKeysRevoke(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if pr.IsDelegated() || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để thu hồi khóa Agent", Fault: contracts.FaultPolicy})
		return
	}
	ks, ok := any(s.st).(agentKeyStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ khóa Agent dài hạn", Fault: contracts.FaultCode})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	n, err := ks.RevokeAgentKey(r.Context(), pr.TenantID, id)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy khóa Agent hoặc đã thu hồi trước đó", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "rev-"+id, "agent_key.revoke", map[string]any{
		"actor": pr.ID, "key_id": id,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"revoked": true, "id": id})
}
