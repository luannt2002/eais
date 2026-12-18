package httpapi

import (
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/policy"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/keyvault"
	"github.com/luannt2002/eais/platform/pgstore"
	"github.com/luannt2002/eais/platform/safenet"
)

type agentDataSourceStore interface {
	ListAgentDataSources(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID string) ([]pgstore.DataSourceRow, error)
	GetAgentDataSourceSecret(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, sourceID string) (pgstore.DataSourceRow, bool, error)
	UpsertAgentDataSource(ctx context.Context, tenantID contracts.TenantID, ds pgstore.DataSourceRow) (pgstore.DataSourceRow, error)
	DeleteAgentDataSource(ctx context.Context, tenantID contracts.TenantID, workspaceID, agentID, sourceID string) (int64, error)
}

type agentDBTestInput struct {
	sqlConnectionUpsertBody
	SourceID string `json:"source_id,omitempty"`
}

type dataSourceUpsertInput struct {
	SourceID       string                   `json:"source_id"`
	Name           string                   `json:"name"`
	SourceType     string                   `json:"source_type"`
	Engine         string                   `json:"engine"`
	Config         map[string]any           `json:"config"`
	Secret         string                   `json:"secret"`
	DBConn         *sqlConnectionUpsertBody `json:"db_connection,omitempty"`
	TestBeforeSave bool                     `json:"test_before_save,omitempty"`
	Status         string                   `json:"status"`
}

func (s *server) resolveAgentForAccess(w http.ResponseWriter, r *http.Request, pr contracts.Principal, requireWrite bool) (pgstore.AgentRow, int, bool) {
	a, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return pgstore.AgentRow{}, 0, false
	}
	wid := strings.ToLower(strings.TrimSpace(r.PathValue("id")))
	aid := strings.ToLower(strings.TrimSpace(r.PathValue("agent_id")))
	actorLevel := a.RT.Policy.RoleLevel(pr)
	if ws, okWS := any(s.st).(workspaceStore); okWS {
		if !s.ensureWorkspaceAccess(r.Context(), ws, pr, actorLevel, wid) {
			writeJSON(w, http.StatusForbidden, errBody{Error: "không có quyền truy cập workspace này", Fault: contracts.FaultPolicy})
			return pgstore.AgentRow{}, 0, false
		}
		if requireWrite {
			if status, found, err := ws.GetWorkspaceStatus(r.Context(), pr.TenantID, wid); err == nil && found && status == "archived" {
				writeJSON(w, http.StatusConflict, errBody{Error: "workspace đang ở trạng thái lưu trữ (archived), không thể thay đổi cấu hình Bot", Fault: contracts.FaultPolicy})
				return pgstore.AgentRow{}, 0, false
			}
		}
	}
	as, okAS := any(s.st).(agentStore)
	if !okAS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ quản lý Bot", Fault: contracts.FaultCode})
		return pgstore.AgentRow{}, 0, false
	}
	existing, found, err := as.GetAgent(r.Context(), pr.TenantID, wid, aid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return pgstore.AgentRow{}, 0, false
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy Bot trong workspace", Fault: contracts.FaultData})
		return pgstore.AgentRow{}, 0, false
	}
	if requireWrite && !s.fullAccess(pr) && existing.OwnerSub != pr.ID && existing.OwnerRoleLevel >= actorLevel {
		writeJSON(w, http.StatusForbidden, errBody{Error: "không thể chỉnh sửa Bot của thành viên có cấp độ ngang hoặc cao hơn bạn", Fault: contracts.FaultPolicy})
		return pgstore.AgentRow{}, 0, false
	}
	return existing, actorLevel, true
}

func (s *server) agentSourcesList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, false)
	if !ok {
		return
	}
	ds, okDS := any(s.st).(agentDataSourceStore)
	if !okDS {
		writeJSON(w, http.StatusOK, map[string]any{
			"tenant_id":    pr.TenantID,
			"workspace_id": ag.WorkspaceID,
			"agent_id":     ag.AgentID,
			"sources":      []pgstore.DataSourceRow{},
		})
		return
	}
	rows, err := ds.ListAgentDataSources(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":    pr.TenantID,
		"workspace_id": ag.WorkspaceID,
		"agent_id":     ag.AgentID,
		"sources":      rows,
	})
}

func (s *server) agentSourcesUpsert(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, true)
	if !ok {
		return
	}
	ds, okDS := any(s.st).(agentDataSourceStore)
	if !okDS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ nguồn dữ liệu Bot", Fault: contracts.FaultCode})
		return
	}
	var in dataSourceUpsertInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 32<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON nguồn dữ liệu không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	st, validST := policy.ParseSourceType(in.SourceType)
	if !validST {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "source_type bắt buộc thuộc: file, url, database", Fault: contracts.FaultInput})
		return
	}
	at, _ := policy.ParseAgentType(ag.AgentType)
	if !policy.AgentAllowsSourceType(at, st) {
		writeJSON(w, http.StatusBadRequest, errBody{
			Error: "loại Bot " + ag.AgentType + " không hỗ trợ nguồn dữ liệu loại " + string(st),
			Fault: contracts.FaultInput,
		})
		return
	}
	cfg := in.Config
	if cfg == nil {
		cfg = map[string]any{}
	}
	if st == policy.SourceURL {
		rawURL, _ := cfg["url"].(string)
		if _, uerr := safenet.ValidatePublicURL(strings.TrimSpace(rawURL), false); uerr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: "đường dẫn URL không hợp lệ hoặc bị chặn chống SSRF: " + uerr.Error(), Fault: contracts.FaultPolicy})
			return
		}
	}
	rawSecret := strings.TrimSpace(in.Secret)
	if st == policy.SourceDatabase && in.DBConn != nil {
		dsn, dsnErr := buildPostgresDSNFromBody(*in.DBConn)
		if dsnErr != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: dsnErr.Error(), Fault: contracts.FaultInput})
			return
		}
		if in.TestBeforeSave {
			target, dbUser, terr := pgstore.TestReadOnlyDSN(r.Context(), dsn)
			if terr != nil {
				writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: terr.Error(), Fault: contracts.FaultPolicy})
				return
			}
			cfg["db_target"] = target
			cfg["db_user"] = dbUser
		}
		rawSecret = dsn
	}
	var encryptedSecret string
	if rawSecret != "" {
		ring, _, err := byokKeyRingFromEnv()
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chưa cấu hình két mã hóa bí mật (EAIS_BYOK_KEK) trên máy chủ", Fault: contracts.FaultPolicy})
			return
		}
		aad := keyvault.BuildAAD(string(pr.TenantID), strings.ToLower(strings.TrimSpace(in.SourceID)), string(st))
		ct, err := ring.Encrypt(rawSecret, aad)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không thể mã hóa thông tin bí mật nguồn dữ liệu", Fault: contracts.FaultCode})
			return
		}
		encryptedSecret = ct
	}
	row := pgstore.DataSourceRow{
		WorkspaceID:     ag.WorkspaceID,
		AgentID:         ag.AgentID,
		SourceID:        in.SourceID,
		Name:            in.Name,
		SourceType:      string(st),
		Engine:          in.Engine,
		Config:          cfg,
		EncryptedSecret: encryptedSecret,
		Status:          in.Status,
		CreatedBy:       pr.ID,
	}
	saved, err := ds.UpsertAgentDataSource(r.Context(), pr.TenantID, row)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-src-"+ag.AgentID+"-"+saved.SourceID, "agent.source.upsert", map[string]any{
		"actor": pr.ID, "workspace_id": ag.WorkspaceID, "agent_id": ag.AgentID, "source_id": saved.SourceID, "source_type": saved.SourceType,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, saved)
}

func (s *server) agentSourcesDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, true)
	if !ok {
		return
	}
	ds, okDS := any(s.st).(agentDataSourceStore)
	if !okDS {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ nguồn dữ liệu Bot", Fault: contracts.FaultCode})
		return
	}
	sid := strings.ToLower(strings.TrimSpace(r.PathValue("source_id")))
	if sid == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "thiếu mã nguồn dữ liệu (source_id)", Fault: contracts.FaultInput})
		return
	}
	n, err := ds.DeleteAgentDataSource(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID, sid)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if n == 0 {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy nguồn dữ liệu trên Bot này", Fault: contracts.FaultData})
		return
	}
	demoted := false
	if ag.Status == string(policy.AgentStatusActive) {
		if s.verifyAgentReadiness(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID, ag.AgentType) != nil {
			if as, okAS := any(s.st).(agentStore); okAS {
				ag.Status = string(policy.AgentStatusDraft)
				if _, uerr := as.UpsertAgent(r.Context(), pr.TenantID, ag); uerr == nil {
					demoted = true
				}
			}
		}
	}
	s.recordAudit(r.Context(), pr.TenantID, "agent-src-del-"+ag.AgentID+"-"+sid, "agent.source.delete", map[string]any{
		"actor": pr.ID, "workspace_id": ag.WorkspaceID, "agent_id": ag.AgentID, "source_id": sid, "demoted_to_draft": demoted,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"deleted":          true,
		"workspace_id":     ag.WorkspaceID,
		"agent_id":         ag.AgentID,
		"source_id":        sid,
		"demoted_to_draft": demoted,
	})
}

func (s *server) verifyAgentReadiness(ctx context.Context, tenantID contracts.TenantID, wid, aid, agentType string) error {
	ds, okDS := any(s.st).(agentDataSourceStore)
	if !okDS {
		return nil
	}
	sources, err := ds.ListAgentDataSources(ctx, tenantID, wid, aid)
	if err != nil {
		return err
	}
	activeTypes := make([]policy.SourceType, 0, len(sources))
	for _, src := range sources {
		if src.Status == string(policy.AgentStatusActive) {
			if st, okST := policy.ParseSourceType(src.SourceType); okST {
				activeTypes = append(activeTypes, st)
			}
		}
	}
	at, _ := policy.ParseAgentType(agentType)
	return policy.CheckAgentReadiness(at, activeTypes)
}

func (s *server) agentSourcesTestDB(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	ag, _, ok := s.resolveAgentForAccess(w, r, pr, true)
	if !ok {
		return
	}
	at, _ := policy.ParseAgentType(ag.AgentType)
	if !policy.AgentAllowsSourceType(at, policy.SourceDatabase) {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "Bot loại " + ag.AgentType + " không hỗ trợ kết nối Database", Fault: contracts.FaultInput})
		return
	}
	var body agentDBTestInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON kiểm tra kết nối DB không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var dsn string
	if sid := strings.ToLower(strings.TrimSpace(body.SourceID)); sid != "" && strings.TrimSpace(body.DSN) == "" && strings.TrimSpace(body.Host) == "" {
		ds, okDS := any(s.st).(agentDataSourceStore)
		if !okDS {
			writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ đọc nguồn DB đã lưu", Fault: contracts.FaultCode})
			return
		}
		saved, found, err := ds.GetAgentDataSourceSecret(r.Context(), pr.TenantID, ag.WorkspaceID, ag.AgentID, sid)
		if err != nil || !found || strings.TrimSpace(saved.EncryptedSecret) == "" {
			writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy chuỗi kết nối mã hóa cho nguồn DB này", Fault: contracts.FaultData})
			return
		}
		ring, _, err := byokKeyRingFromEnv()
		if err != nil {
			writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chưa cấu hình két mã hóa bí mật (EAIS_BYOK_KEK) trên máy chủ", Fault: contracts.FaultPolicy})
			return
		}
		aad := keyvault.BuildAAD(string(pr.TenantID), sid, string(policy.SourceDatabase))
		plain, err := ring.Decrypt(saved.EncryptedSecret, aad)
		if err != nil {
			writeJSON(w, http.StatusInternalServerError, errBody{Error: "không thể giải mã chuỗi kết nối DB đã lưu", Fault: contracts.FaultCode})
			return
		}
		dsn = strings.TrimSpace(plain)
	} else {
		var err error
		dsn, err = buildPostgresDSNFromBody(body.sqlConnectionUpsertBody)
		if err != nil {
			writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
			return
		}
	}
	target, dbUser, tables, err := pgstore.ListTablesFromDSN(r.Context(), dsn)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":        true,
		"db_target": target,
		"db_user":   dbUser,
		"tables":    tables,
	})
}
