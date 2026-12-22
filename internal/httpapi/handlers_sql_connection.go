package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/nl2sql"
	"github.com/luannt2002/eais/internal/runtime"
	"github.com/luannt2002/eais/pkg/keyvault"
)

type sqlConnectionUpsertBody struct {
	DSN      string `json:"dsn,omitempty"`
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Database string `json:"database,omitempty"`
	User     string `json:"user,omitempty"`
	Password string `json:"password,omitempty"`
	SSLMode  string `json:"sslmode,omitempty"`
	TestOnly bool   `json:"test_only,omitempty"`
}

var allowedPostgresSSLModes = map[string]struct{}{
	"disable":     {},
	"prefer":      {},
	"require":     {},
	"verify-ca":   {},
	"verify-full": {},
}

func buildPostgresDSNFromBody(b sqlConnectionUpsertBody) (string, error) {
	if raw := strings.TrimSpace(b.DSN); raw != "" {
		return raw, nil
	}
	host := strings.TrimSpace(b.Host)
	db := strings.TrimSpace(b.Database)
	user := strings.TrimSpace(b.User)
	if host == "" || db == "" || user == "" {
		return "", contracts.Errorf(contracts.FaultInput, "cần nhập dsn hoặc đủ host, port, database, user")
	}
	if b.Port < 1 || b.Port > 65535 {
		return "", contracts.Errorf(contracts.FaultInput, "port kết nối DB bắt buộc trong khoảng 1..65535")
	}
	ssl := strings.ToLower(strings.TrimSpace(b.SSLMode))
	if ssl == "" {
		return "", contracts.Errorf(contracts.FaultInput, "cần chọn sslmode hợp lệ (disable, prefer, require, verify-ca, verify-full)")
	}
	if _, ok := allowedPostgresSSLModes[ssl]; !ok {
		return "", contracts.Errorf(contracts.FaultInput, "sslmode không hợp lệ (chỉ hỗ trợ disable, prefer, require, verify-ca, verify-full)")
	}
	u := &url.URL{
		Scheme:   "postgres",
		User:     url.UserPassword(user, b.Password),
		Host:     fmt.Sprintf("%s:%d", host, b.Port),
		Path:     "/" + db,
		RawQuery: "sslmode=" + url.QueryEscape(ssl),
	}
	return u.String(), nil
}

func sqlConnectionAAD(pr contracts.Principal) string {
	ws := string(pr.WorkspaceID)
	if strings.TrimSpace(ws) == "" {
		ws = "default"
	}
	return keyvault.BuildAAD(string(pr.TenantID), ws, "sql_dsn")
}

func decryptSQLPackDSN(pr contracts.Principal, pack nl2sql.SQLPack) (string, bool, error) {
	ct := strings.TrimSpace(pack.EncryptedDSN)
	if ct == "" {
		return "", false, nil
	}
	ring, _, err := byokKeyRingFromEnv()
	if err != nil {
		return "", true, err
	}
	plain, err := ring.Decrypt(ct, sqlConnectionAAD(pr))
	if err != nil {
		return "", true, err
	}
	return strings.TrimSpace(plain), true, nil
}

func (s *server) toolSQLConnectionGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	if !requireDelegatedScope(w, pr, "sql.read", "metrics.read") {
		return
	}
	pack, ok, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	if !ok {
		writeJSON(w, http.StatusOK, map[string]any{"configured": false, "mode": "none"})
		return
	}
	if strings.TrimSpace(pack.EncryptedDSN) != "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"configured": true,
			"mode":       "vault",
			"db_target":  pack.DBTarget,
			"dsn_env":    pack.DSNEnv,
		})
		return
	}
	if strings.TrimSpace(pack.DSNEnv) != "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"configured": true,
			"mode":       "env",
			"dsn_env":    pack.DSNEnv,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"configured": false, "mode": "none"})
}

func (s *server) toolSQLConnectionSave(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body sqlConnectionUpsertBody
	if _, status, err := readStrictJSONBody(w, r, &body, "dsn, host, port, database, user, password, sslmode, test_only", 16<<10); err != nil {
		writeJSON(w, status, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	dsn, err := buildPostgresDSNFromBody(body)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	target, dbUser, err := runtime.TestReadOnlyDSN(r.Context(), dsn)
	if err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, map[string]any{"ok": false, "error": err.Error(), "fault": contracts.FaultPolicy})
		return
	}
	if body.TestOnly {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "tested": true, "db_target": target, "db_user": dbUser})
		return
	}
	ring, _, err := byokKeyRingFromEnv()
	if err != nil {
		writeJSON(w, http.StatusServiceUnavailable, errBody{Error: "chưa cấu hình EAIS_BYOK_KEK để mã hóa kết nối DB", Fault: contracts.FaultCode})
		return
	}
	ct, err := ring.Encrypt(dsn, sqlConnectionAAD(pr))
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: "mã hóa chuỗi kết nối DB thất bại", Fault: contracts.FaultCode})
		return
	}
	pack, _, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	pack.Tenant = string(pr.TenantID)
	pack.EncryptedDSN = ct
	pack.DBTarget = target
	if err := s.saveSQLPack(r.Context(), pr, pack); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.connection.save", pr.ID, map[string]any{
		"scope":     nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)),
		"db_target": target,
		"db_user":   dbUser,
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "configured": true, "mode": "vault", "db_target": target, "db_user": dbUser})
}

func (s *server) toolSQLConnectionDelete(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	pack, ok, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	if ok {
		pack.EncryptedDSN = ""
		pack.DBTarget = ""
		if err := s.saveSQLPack(r.Context(), pr, pack); err != nil {
			s.writeSQLStoreError(w, err)
			return
		}
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.connection.delete", pr.ID, map[string]any{
		"scope": nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID)),
	}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "configured": false, "mode": "none"})
}

func (s *server) toolSQLPackSave(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var pack nl2sql.SQLPack
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 256<<10)).Decode(&pack); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON gói cấu hình SQL không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if err := pack.Validate(); err != nil {
		writeJSON(w, http.StatusUnprocessableEntity, errBody{Error: err.Error(), Fault: contracts.FaultInput})
		return
	}
	prev, hasPrev, pErr := s.loadSQLPack(r.Context(), pr)
	if pErr != nil {
		s.writeSQLStoreError(w, pErr)
		return
	}
	if hasPrev && strings.TrimSpace(pack.EncryptedDSN) == "" {
		pack.EncryptedDSN = prev.EncryptedDSN
		pack.DBTarget = prev.DBTarget
	}
	scope := nl2sql.ScopeKey(string(pr.TenantID), string(pr.WorkspaceID))
	if err := s.saveSQLPackWithTemplates(r.Context(), pr, pack); err != nil {
		writeJSON(w, http.StatusInternalServerError, errBody{Error: err.Error(), Fault: contracts.FaultCode})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "sql.pack.save", pr.ID, map[string]any{"scope": scope, "tables": len(pack.AllowedTables), "templates": len(pack.SQLTemplates)}, time.Now())
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "scope": scope, "tables": len(pack.AllowedTables), "templates": len(pack.SQLTemplates)})
}
