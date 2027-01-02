package chatbothttp

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
	"github.com/luannt2002/eais/modules/chatbot/pricing"
	"github.com/luannt2002/eais/reliability/validation"
)

type Service struct {
	mu       sync.RWMutex
	entries  map[contracts.TenantID][]pricing.PriceEntry
	handoffs map[contracts.TenantID][]HandoffItem
	gaps     map[contracts.TenantID][]GapItem
}

func NewService() *Service {
	return &Service{
		entries:  map[contracts.TenantID][]pricing.PriceEntry{},
		handoffs: map[contracts.TenantID][]HandoffItem{},
		gaps:     map[contracts.TenantID][]GapItem{},
	}
}

func (s *Service) RegisterRoutes(mux *http.ServeMux, deps module.CoreDeps) {
	mux.HandleFunc("GET /v1/chatbot/pricing/entries", deps.Authed(s.listEntries))
	mux.HandleFunc("POST /v1/chatbot/pricing/import", deps.AdminOnly(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		s.importPricing(w, r, pr, deps)
	}))
	mux.HandleFunc("POST /v1/chatbot/pricing/dry-run", deps.AdminOnly(s.dryRunPricing))
	mux.HandleFunc("GET /v1/chatbot/pricing/resolve", deps.Authed(s.resolvePrice))
	mux.HandleFunc("POST /v1/chatbot/pricing/rollback", deps.AdminOnly(func(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
		s.rollbackPricing(w, r, pr, deps)
	}))
	s.registerWorkbenchRoutes(mux, deps)
}

type pricingImportReq struct {
	DocumentID    string               `json:"document_id"`
	Version       int                  `json:"version"`
	EffectiveFrom string               `json:"effective_from"`
	EffectiveTo   string               `json:"effective_to,omitempty"`
	XLSXBase64    string               `json:"xlsx_base64,omitempty"`
	Entries       []pricing.PriceEntry `json:"entries,omitempty"`
}

func parseDateOpt(raw string) (time.Time, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return time.Time{}, nil
	}
	if t, err := time.Parse("2006-01-02", s); err == nil {
		return t, nil
	}
	return time.Parse(time.RFC3339, s)
}

func decodeIncomingEntries(req pricingImportReq) ([]pricing.PriceEntry, []string, int, error) {
	from, err := parseDateOpt(req.EffectiveFrom)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("invalid effective_from: %w", err)
	}
	to, err := parseDateOpt(req.EffectiveTo)
	if err != nil {
		return nil, nil, 0, fmt.Errorf("invalid effective_to: %w", err)
	}
	docID := strings.TrimSpace(req.DocumentID)
	if docID == "" {
		docID = "BG-DEFAULT"
	}
	ver := req.Version
	if ver <= 0 {
		ver = 1
	}
	if strings.TrimSpace(req.XLSXBase64) != "" {
		raw, derr := base64.StdEncoding.DecodeString(strings.TrimSpace(req.XLSXBase64))
		if derr != nil {
			return nil, nil, 0, fmt.Errorf("invalid xlsx_base64: %w", derr)
		}
		rep, ierr := pricing.ImportDirtyExcel(raw, docID, ver, from, to)
		if ierr != nil {
			return nil, nil, 0, ierr
		}
		return rep.Entries, rep.Warnings, rep.Skipped, nil
	}
	out := make([]pricing.PriceEntry, len(req.Entries))
	for i, e := range req.Entries {
		if e.DocumentID == "" {
			e.DocumentID = docID
		}
		if e.Version <= 0 {
			e.Version = ver
		}
		if e.EffectiveFrom.IsZero() {
			e.EffectiveFrom = from
		}
		if e.EffectiveTo.IsZero() {
			e.EffectiveTo = to
		}
		out[i] = e
	}
	return out, nil, 0, nil
}

func (s *Service) listEntries(w http.ResponseWriter, _ *http.Request, pr contracts.Principal) {
	s.mu.RLock()
	items := append([]pricing.PriceEntry(nil), s.entries[pr.TenantID]...)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"entries": items, "total": len(items)})
}

func (s *Service) importPricing(w http.ResponseWriter, r *http.Request, pr contracts.Principal, deps module.CoreDeps) {
	var req pricingImportReq
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	incoming, warnings, skipped, err := decodeIncomingEntries(req)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	merged := append(append([]pricing.PriceEntry(nil), s.entries[pr.TenantID]...), incoming...)
	s.entries[pr.TenantID] = merged
	s.mu.Unlock()

	asOf := time.Now().UTC()
	var conflicts []pricing.Conflict
	seenSKU := map[string]bool{}
	for _, e := range incoming {
		k := strings.ToLower(strings.TrimSpace(e.SKU))
		if seenSKU[k] {
			continue
		}
		seenSKU[k] = true
		res := pricing.ResolveAsOf(merged, e.SKU, asOf)
		conflicts = append(conflicts, res.Conflicts...)
	}
	if deps.RecordAudit != nil {
		deps.RecordAudit(r.Context(), pr.TenantID, "chatbot.pricing.import", pr.ID, map[string]any{
			"document_id": req.DocumentID,
			"imported":    len(incoming),
			"conflicts":   len(conflicts),
		}, time.Now().UTC())
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"imported":  len(incoming),
		"skipped":   skipped,
		"warnings":  warnings,
		"conflicts": conflicts,
	})
}

func (s *Service) dryRunPricing(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	var req struct {
		AsOf string `json:"as_of,omitempty"`
		pricingImportReq
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 10<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	incoming, warnings, skipped, err := decodeIncomingEntries(req.pricingImportReq)
	if err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	asOf := time.Now().UTC()
	if strings.TrimSpace(req.AsOf) != "" {
		if parsed, perr := parseDateOpt(req.AsOf); perr == nil && !parsed.IsZero() {
			asOf = parsed
		}
	}
	s.mu.RLock()
	current := append([]pricing.PriceEntry(nil), s.entries[pr.TenantID]...)
	s.mu.RUnlock()
	candidate := append(append([]pricing.PriceEntry(nil), current...), incoming...)
	diffs := pricing.DryRunDiff(current, candidate, asOf)
	writeJSON(w, http.StatusOK, map[string]any{
		"as_of":    asOf.Format("2006-01-02"),
		"diffs":    diffs,
		"warnings": warnings,
		"skipped":  skipped,
	})
}

func (s *Service) resolvePrice(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if q == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "missing query parameter q"})
		return
	}
	asOf := time.Now().UTC()
	if raw := strings.TrimSpace(r.URL.Query().Get("as_of")); raw != "" {
		if parsed, err := parseDateOpt(raw); err == nil && !parsed.IsZero() {
			asOf = parsed
		}
	}
	s.mu.RLock()
	current := append([]pricing.PriceEntry(nil), s.entries[pr.TenantID]...)
	s.mu.RUnlock()
	res := pricing.ResolveAsOf(current, q, asOf)
	if len(res.Conflicts) > 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"status":    "PRICE_CONFLICT",
			"conflicts": res.Conflicts,
		})
		return
	}
	if !res.Found {
		writeJSON(w, http.StatusNotFound, map[string]string{"status": "NOT_FOUND"})
		return
	}
	answer := fmt.Sprintf("%s (%s): %s %s", res.Entry.ProductName, res.Entry.SKU, res.Entry.PriceRaw, pricing.FormatCitation(res.Entry))
	tableMD := fmt.Sprintf("| SKU | Sản phẩm | Đơn giá |\n|---|---|---|\n| %s | %s | %s |", res.Entry.SKU, res.Entry.ProductName, res.Entry.PriceRaw)
	vs := validation.TableRowBinding(contracts.Draft{Text: answer}, []contracts.Evidence{{ID: "price:" + res.Entry.DocumentID, Text: tableMD}})
	writeJSON(w, http.StatusOK, map[string]any{
		"status":         "RESOLVED",
		"answer":         answer,
		"citation":       pricing.FormatCitation(res.Entry),
		"source_file":    res.Entry.DocumentID,
		"version":        res.Entry.Version,
		"row_ref":        res.Entry.RowRef,
		"price":          res.Entry.PriceRaw,
		"s9_verified":    len(vs) == 0,
		"s9_violations":  vs,
		"effective_date": asOf.Format("2006-01-02"),
	})
}

func (s *Service) rollbackPricing(w http.ResponseWriter, r *http.Request, pr contracts.Principal, deps module.CoreDeps) {
	var req struct {
		DocumentID string `json:"document_id"`
		Version    int    `json:"version"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": err.Error()})
		return
	}
	s.mu.Lock()
	s.entries[pr.TenantID] = pricing.RollbackDocumentVersion(s.entries[pr.TenantID], req.DocumentID, req.Version)
	s.mu.Unlock()
	if deps.RecordAudit != nil {
		deps.RecordAudit(r.Context(), pr.TenantID, "chatbot.pricing.rollback", pr.ID, map[string]any{
			"document_id": req.DocumentID,
			"version":     req.Version,
		}, time.Now().UTC())
	}
	writeJSON(w, http.StatusOK, map[string]any{"rolled_back": true, "document_id": req.DocumentID, "version": req.Version})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}
