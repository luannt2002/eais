package httpapi

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/execution/approvals"
	"github.com/luannt2002/eais/platform/pgstore"
)

func (s *server) buildConfirmService() (*approvals.ConfirmService, error) {
	secret := os.Getenv("EAIS_CONFIRM_TOKEN_SECRET")
	if secret == "" {
		return nil, nil
	}
	var store approvals.TokenStore
	if pg, ok := any(s.st).(interface{ ConfirmTokenStore() approvals.TokenStore }); ok {
		store = pg.ConfirmTokenStore()
		if store == nil {
			return nil, errors.New("confirmtoken: PostgreSQL store returned nil ConfirmTokenStore")
		}
	} else if _, isPG := any(s.st).(*pgstore.Store); isPG {
		return nil, errors.New("confirmtoken: PostgreSQL store missing ConfirmTokenStore")
	} else {
		store = approvals.NewTokenMemoryStore()
	}
	svc, err := approvals.NewConfirmServiceWithStore([]byte(secret), 5*time.Minute, nil, s.confirmAudit, store)
	if err != nil {
		return nil, fmt.Errorf("init confirmtoken service: %w", err)
	}
	return svc, nil
}

func (s *server) confirmAudit(e approvals.ConfirmEvent) {
	s.recordAudit(context.Background(), contracts.TenantID(e.Tenant), uuid.NewString(), "confirm."+e.Kind, map[string]any{
		"actor": e.User, "action": e.Action,
	}, e.At.UTC())
}

type confirmBody struct {
	Token  string         `json:"token"`
	Action string         `json:"action"`
	Params map[string]any `json:"params"`
}

func (s *server) confirmPrepare(w http.ResponseWriter, r *http.Request, pr contracts.Principal) (*approvals.ConfirmService, confirmBody, approvals.ConfirmBinding, bool) {
	var in confirmBody
	svc := s.confirm
	if svc == nil {
		writeJSON(w, http.StatusNotFound, errBody{Error: "token xác nhận chưa bật (EAIS_CONFIRM_TOKEN_SECRET)", Fault: contracts.FaultCode})
		return nil, in, approvals.ConfirmBinding{}, false
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&in); err != nil || in.Action == "" || pr.ID == "" {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần JSON {action, params, token?} hợp lệ", Fault: contracts.FaultInput})
		return nil, in, approvals.ConfirmBinding{}, false
	}
	return svc, in, approvals.ConfirmBinding{Tenant: string(pr.TenantID), User: pr.ID, Action: in.Action, Params: in.Params}, true
}

func (s *server) confirmIssue(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, _, bind, ok := s.confirmPrepare(w, r, pr)
	if !ok {
		return
	}
	tok, exp, err := svc.Issue(r.Context(), bind)
	if err != nil {
		s.briefFail(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"token": tok, "expires_at": exp.UTC()})
}

func mapConfirmErr(err error) (int, string, bool) {
	switch {
	case errors.Is(err, approvals.ErrParamsChanged):
		return http.StatusConflict, "tham số đã đổi — cần xác nhận lại", true
	case errors.Is(err, approvals.ErrExpired):
		return http.StatusGone, "token hết hạn", true
	case errors.Is(err, approvals.ErrContext):
		return http.StatusForbidden, "token không thuộc người dùng/hành động này", true
	case errors.Is(err, approvals.ErrMalformed):
		return http.StatusBadRequest, "token sai định dạng", true
	case errors.Is(err, approvals.ErrUnknown):
		return http.StatusNotFound, "token không tồn tại hoặc đã dùng", true
	default:
		return 0, "", false
	}
}

func (s *server) confirmRedeem(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, in, bind, ok := s.confirmPrepare(w, r, pr)
	if !ok {
		return
	}
	var execOut any
	var execFailed bool
	err := svc.ConfirmAndExecute(r.Context(), in.Token, bind, func(ctx context.Context) error {
		if toolName, isTool := strings.CutPrefix(in.Action, "tool.execute:"); isTool && strings.TrimSpace(toolName) != "" {
			if !s.fullAccess(pr) {
				execFailed = true
				return contracts.Errorf(contracts.FaultPolicy, "cần quyền quản trị toàn phạm vi để thực thi công cụ")
			}
			argsRaw, _ := in.Params["arguments"].(string)
			out, terr := s.executeApprovedTool(ctx, pr.TenantID, strings.TrimSpace(toolName), argsRaw)
			if terr != nil {
				execFailed = true
				return terr
			}
			execOut = out
		}
		s.recordAudit(ctx, pr.TenantID, uuid.NewString(), "confirm.executed", map[string]any{
			"actor":  pr.ID,
			"action": in.Action,
		}, time.Now().UTC())
		return nil
	})
	if err != nil {
		if status, msg, known := mapConfirmErr(err); known {
			writeJSON(w, status, errBody{Error: msg, Fault: contracts.FaultPolicy})
			return
		}
		if execFailed {
			writeJSON(w, contracts.HTTPStatus(err), errBody{Error: err.Error(), Fault: contracts.FaultPolicy})
			return
		}
		s.briefFail(w, err)
		return
	}
	resp := map[string]any{"confirmed": true}
	if execOut != nil {
		resp["execution"] = execOut
	}
	writeJSON(w, http.StatusOK, resp)
}
