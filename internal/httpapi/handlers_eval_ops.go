package httpapi

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/tenant/overlay"
	"github.com/luannt2002/eais/evals"
	"github.com/luannt2002/eais/evals/redteam"
	"github.com/luannt2002/eais/internal/packloader"
	"github.com/luannt2002/eais/observability/traces"
)

type readinessCheck struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Status string `json:"status"`
	Detail string `json:"detail"`
	Metric string `json:"metric"`
}

func (s *server) evalReadiness(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	checks := make([]readinessCheck, 0, 5)
	ready := true

	if cs, ok := any(s.st).(packloader.ConfigSyncStore); ok {
		if snap, found, err := cs.LatestConfigVersion(r.Context(), pr.TenantID); err == nil && found {
			rep := overlay.LintBundle(snap.Bundle)
			status := "PASS"
			detail := fmt.Sprintf("v%d đạt kiểm định vệ sinh 0%% LLM", snap.Version)
			if rep.HasErrors() {
				status = "FAIL"
				ready = false
				detail = fmt.Sprintf("v%d có %d lỗi bảo mật/bí mật", snap.Version, len(rep.Findings))
			} else if len(rep.Findings) > 0 {
				status = "WARN"
				detail = fmt.Sprintf("v%d có %d cảnh báo độ dài/cấu hình", snap.Version, len(rep.Findings))
			}
			checks = append(checks, readinessCheck{
				ID: "prompt_hygiene", Label: "Kiểm định vệ sinh cấu hình (0% LLM Lint)",
				Status: status, Detail: detail, Metric: fmt.Sprintf("%d findings", len(rep.Findings)),
			})
		}
	}

	if s.auditChain != nil {
		rows, err := s.auditChain.Rows(r.Context(), pr.TenantID)
		anchor := ""
		if anchored, ok := s.auditChain.(interface {
			AnchorPrevHash(contracts.TenantID) string
		}); ok {
			anchor = anchored.AnchorPrevHash(pr.TenantID)
		}
		mismatches := traces.VerifyAuditChainFrom(rows, anchor)
		head := ""
		if len(rows) > 0 {
			head = rows[len(rows)-1].RowHash
		}
		status, detail := "PASS", fmt.Sprintf("%d bản ghi hợp lệ (HEAD %s)", len(rows), shortHash(head))
		if err != nil || len(mismatches) > 0 {
			status = "FAIL"
			ready = false
			detail = "phát hiện đứt chuỗi hoặc lỗi xác minh SHA-256"
		}
		checks = append(checks, readinessCheck{
			ID: "audit_chain", Label: "Toàn vẹn chuỗi kiểm toán SHA-256",
			Status: status, Detail: detail, Metric: fmt.Sprintf("%d rows", len(rows)),
		})
	}

	if pg, ok := any(s.st).(pgAnalyticsStore); ok {
		if ov, err := pg.GetBotOverview(r.Context(), pr.TenantID, "", 30); err == nil {
			docStatus := "PASS"
			if ov.DocCount == 0 {
				docStatus = "WARN"
			}
			checks = append(checks, readinessCheck{
				ID: "knowledge_index", Label: "Chỉ mục tài liệu & Vector RAG",
				Status: docStatus,
				Detail: fmt.Sprintf("%d tài liệu, %d vector đã đánh chỉ mục", ov.DocCount, ov.VectorCount),
				Metric: fmt.Sprintf("%d docs", ov.DocCount),
			})
			relStatus := "PASS"
			if ov.SystemFailCount > 0 {
				relStatus = "WARN"
			}
			if ov.TotalRequests >= 10 && ov.SuccessRatePct < 80 {
				relStatus = "FAIL"
				ready = false
			}
			checks = append(checks, readinessCheck{
				ID: "s9_reliability", Label: "Độ tin cậy S9 & Tỉ lệ trả lời (30 ngày)",
				Status: relStatus,
				Detail: fmt.Sprintf("RESOLVED %.1f%% (%d/%d lượt), lỗi hệ thống %d", ov.SuccessRatePct, ov.ResolvedCount, ov.TotalRequests, ov.SystemFailCount),
				Metric: fmt.Sprintf("%.1f%%", ov.SuccessRatePct),
			})
		}
	}

	if tl, ok := any(s.st).(pgTimelineAnalyticsStore); ok {
		if gaps, err := tl.GetKnowledgeGaps(r.Context(), pr.TenantID, 30, 50); err == nil {
			gStatus := "PASS"
			if len(gaps) > 5 {
				gStatus = "WARN"
			}
			checks = append(checks, readinessCheck{
				ID: "knowledge_gaps", Label: "Tồn đọng khoảng trống tri thức (A8)",
				Status: gStatus,
				Detail: fmt.Sprintf("%d nhóm câu hỏi thiếu bằng chứng trong 30 ngày", len(gaps)),
				Metric: fmt.Sprintf("%d gaps", len(gaps)),
			})
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id": pr.TenantID,
		"ready":     ready,
		"checks":    checks,
	})
}

func (s *server) evalRedTeamRun(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	rep := redteam.RunDefaultSuite()
	s.recordAudit(r.Context(), pr.TenantID, "redteam-"+time.Now().UTC().Format("20060102150405"), "eval.redteam", map[string]any{
		"principal":   pr.ID,
		"total":       rep.Total,
		"blocked":     rep.Blocked,
		"all_blocked": rep.AllBlocked(),
	}, time.Now().UTC())
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":   pr.TenantID,
		"all_blocked": rep.AllBlocked(),
		"total":       rep.Total,
		"blocked":     rep.Blocked,
		"probes":      rep.Probes,
	})
}

type mcnemarRequest struct {
	EAISWins     int `json:"eais_wins"`
	BaselineWins int `json:"baseline_wins"`
}

func (s *server) evalMcNemarPost(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	if _, ok := s.appFor(pr); !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return
	}
	var body mcnemarRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16<<10)).Decode(&body); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "JSON kiểm định McNemar không hợp lệ", Fault: contracts.FaultInput})
		return
	}
	if body.EAISWins < 0 || body.BaselineWins < 0 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "eais_wins và baseline_wins phải >= 0", Fault: contracts.FaultInput})
		return
	}
	p := evals.McNemarExact(body.EAISWins, body.BaselineWins)
	writeJSON(w, http.StatusOK, map[string]any{
		"tenant_id":                 pr.TenantID,
		"eais_wins":                 body.EAISWins,
		"baseline_wins":             body.BaselineWins,
		"p_value":                   p,
		"statistically_significant": p < 0.05 && body.EAISWins > body.BaselineWins,
	})
}
