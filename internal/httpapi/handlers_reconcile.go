package httpapi

import (
	"context"
	"encoding/json"
	"math/big"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/decimal"
	"github.com/luannt2002/eais/observability/traces"
	"github.com/luannt2002/eais/platform/pgstore"
)

type reportReadStore interface {
	ListReportRecords(ctx context.Context, tenantID contracts.TenantID, disposition string, limit int) (pgstore.ReportRecordsResponse, error)
	ListDiscrepancyTickets(ctx context.Context, tenantID contracts.TenantID, status string, limit int) ([]pgstore.DiscrepancyTicketView, error)
	ResolveDiscrepancyTicket(ctx context.Context, tenantID contracts.TenantID, ticketID string) (bool, error)
	PersistReconcileOutcome(ctx context.Context, tenantID contracts.TenantID, in pgstore.ReconcilePersistInput) (string, error)
}

func (s *server) reportsRecordsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(reportReadStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ đọc báo cáo hiện trường", Fault: contracts.FaultCode})
		return
	}
	q := r.URL.Query()
	res, err := st.ListReportRecords(r.Context(), pr.TenantID, strings.TrimSpace(q.Get("disposition")), parseQueryInt(q.Get("limit"), 50, 1, 200))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *server) reportsTicketsList(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(reportReadStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ đọc phiếu chênh lệch", Fault: contracts.FaultCode})
		return
	}
	q := r.URL.Query()
	items, err := st.ListDiscrepancyTickets(r.Context(), pr.TenantID, strings.TrimSpace(q.Get("status")), parseQueryInt(q.Get("limit"), 50, 1, 200))
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "tickets": items})
}

func (s *server) reportsTicketResolve(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để đóng phiếu chênh lệch", Fault: contracts.FaultPolicy})
		return
	}
	st, ok := any(s.st).(reportReadStore)
	if !ok {
		writeJSON(w, http.StatusNotImplemented, errBody{Error: "kho lưu trữ chưa hỗ trợ đóng phiếu chênh lệch", Fault: contracts.FaultCode})
		return
	}
	id := strings.TrimSpace(r.PathValue("id"))
	updated, err := st.ResolveDiscrepancyTicket(r.Context(), pr.TenantID, id)
	if err != nil {
		fault, msg := traces.SanitizeError(err)
		writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
		return
	}
	if !updated {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không tìm thấy phiếu mở để đóng", Fault: contracts.FaultData})
		return
	}
	s.recordAudit(r.Context(), pr.TenantID, "ticket-res-"+id, "reports.ticket_resolve", map[string]any{
		"principal": pr.ID,
		"ticket_id": id,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{"id": id, "status": "RESOLVED"})
}

type reconcileBody struct {
	LeftValue  string `json:"left_value"`
	RightValue string `json:"right_value"`
	Tolerance  string `json:"tolerance"`
	Unit       string `json:"unit"`
}

func (s *server) reportsReconcileRun(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok || !s.fullAccess(pr) {
		writeJSON(w, http.StatusForbidden, errBody{Error: "cần quyền quản trị toàn phạm vi để chạy đối soát", Fault: contracts.FaultPolicy})
		return
	}
	var body reconcileBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON đối soát không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	left, ok := decimal.Parse(strings.TrimSpace(body.LeftValue))
	if !ok {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "left_value không phải số hợp lệ", Fault: contracts.FaultInput})
		return
	}
	right, ok := decimal.Parse(strings.TrimSpace(body.RightValue))
	if !ok {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "right_value không phải số hợp lệ", Fault: contracts.FaultInput})
		return
	}
	tolStr := strings.TrimSpace(body.Tolerance)
	if tolStr == "" {
		tolStr = "0"
	}
	tol, ok := decimal.Parse(tolStr)
	if !ok {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "tolerance không phải số hợp lệ", Fault: contracts.FaultInput})
		return
	}
	diff := new(big.Rat).Sub(left, right)
	absDiff := new(big.Rat).Abs(diff)
	disposition := "ACCEPTED"
	if absDiff.Cmp(tol) > 0 {
		disposition = "HELD"
	}
	leftText, rightText := decimal.Format(left), decimal.Format(right)
	diffText, absDiffText, tolText := decimal.Format(diff), decimal.Format(absDiff), decimal.Format(tol)
	stamp := time.Now().UTC().Format("20060102150405.000")
	ticketID := ""
	if st, ok := any(s.st).(reportReadStore); ok {
		packVer := "v1"
		if app, aok := s.appFor(pr); aok && app.RT != nil && app.RT.PackVersion != "" {
			packVer = app.RT.PackVersion
		}
		tid, perr := st.PersistReconcileOutcome(r.Context(), pr.TenantID, pgstore.ReconcilePersistInput{
			RecordKey: "rec-" + stamp, TicketID: "tkt-" + stamp, Actor: pr.ID, Unit: strings.TrimSpace(body.Unit),
			LeftValue: leftText, RightValue: rightText, Diff: diffText, Tolerance: tolText,
			Disposition: disposition, PackVersion: packVer, CodeVersion: "live",
		})
		if perr != nil {
			fault, msg := traces.SanitizeError(perr)
			writeJSON(w, contracts.HTTPStatus(perr), errBody{Error: msg, Fault: publicFault(fault)})
			return
		}
		ticketID = tid
	}
	s.recordAudit(r.Context(), pr.TenantID, "reconcile-"+stamp, "reports.reconcile", map[string]any{
		"principal": pr.ID, "left": leftText, "right": rightText, "diff": diffText,
		"disposition": disposition, "ticket_id": ticketID,
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID, "left": leftText, "right": rightText, "diff": diffText,
		"abs_diff": absDiffText, "tolerance": tolText, "unit": strings.TrimSpace(body.Unit),
		"disposition": disposition, "ticket_id": ticketID, "unit_key": "rec-" + stamp,
	})
}

func shortHash(h string) string {
	if len(h) <= 12 {
		return h
	}
	return h[:12]
}
