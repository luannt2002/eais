package chatbothttp

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/core/module"
)

type HandoffItem struct {
	ID         string `json:"id"`
	Customer   string `json:"customer"`
	Question   string `json:"question"`
	TraceID    string `json:"trace_id,omitempty"`
	Status     string `json:"status"`
	AssignedTo string `json:"assigned_to,omitempty"`
	Reply      string `json:"reply,omitempty"`
	CreatedAt  string `json:"created_at"`
	UpdatedAt  string `json:"updated_at"`
}

type GapItem struct {
	ID        string `json:"id"`
	Question  string `json:"question"`
	TraceID   string `json:"trace_id,omitempty"`
	Answer    string `json:"answer,omitempty"`
	Status    string `json:"status"`
	UpdatedAt string `json:"updated_at"`
}

func (s *Service) registerWorkbenchRoutes(mux *http.ServeMux, deps module.CoreDeps) {
	mux.HandleFunc("GET /v1/chatbot/handoffs", deps.Authed(s.listHandoffs))
	mux.HandleFunc("POST /v1/chatbot/handoffs", deps.Authed(s.createHandoff))
	mux.HandleFunc("POST /v1/chatbot/handoffs/{id}/claim", deps.Authed(s.claimHandoff))
	mux.HandleFunc("POST /v1/chatbot/handoffs/{id}/reply", deps.Authed(s.replyHandoff))
	mux.HandleFunc("POST /v1/chatbot/handoffs/{id}/close", deps.Authed(s.closeHandoff))
	mux.HandleFunc("GET /v1/chatbot/gaps", deps.Authed(s.listGaps))
	mux.HandleFunc("POST /v1/chatbot/gaps", deps.Authed(s.createGap))
	mux.HandleFunc("POST /v1/chatbot/gaps/{id}/promote", deps.AdminOnly(s.promoteGap))
}

func (s *Service) listHandoffs(w http.ResponseWriter, _ *http.Request, pr contracts.Principal) {
	s.mu.RLock()
	items := append([]HandoffItem(nil), s.handoffs[pr.TenantID]...)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Service) createHandoff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	var req struct {
		Customer string `json:"customer"`
		Question string `json:"question"`
		TraceID  string `json:"trace_id,omitempty"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Question) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "question is required"})
		return
	}
	now := time.Now().UTC().Format(time.RFC3339)
	s.mu.Lock()
	id := fmt.Sprintf("ho-%d", len(s.handoffs[pr.TenantID])+1)
	item := HandoffItem{
		ID:        id,
		Customer:  strings.TrimSpace(req.Customer),
		Question:  strings.TrimSpace(req.Question),
		TraceID:   strings.TrimSpace(req.TraceID),
		Status:    "open",
		CreatedAt: now,
		UpdatedAt: now,
	}
	s.handoffs[pr.TenantID] = append(s.handoffs[pr.TenantID], item)
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, item)
}

func (s *Service) claimHandoff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.handoffs[pr.TenantID]
	for i := range items {
		if items[i].ID == id {
			items[i].AssignedTo = pr.ID
			items[i].Status = "claimed"
			items[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			writeJSON(w, http.StatusOK, items[i])
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "handoff not found"})
}

func (s *Service) replyHandoff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	id := r.PathValue("id")
	var req struct {
		Reply string `json:"reply"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Reply) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "reply is required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.handoffs[pr.TenantID]
	for i := range items {
		if items[i].ID == id {
			items[i].Reply = strings.TrimSpace(req.Reply)
			if items[i].AssignedTo == "" {
				items[i].AssignedTo = pr.ID
			}
			items[i].Status = "replied"
			items[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			writeJSON(w, http.StatusOK, items[i])
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "handoff not found"})
}

func (s *Service) closeHandoff(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	id := r.PathValue("id")
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.handoffs[pr.TenantID]
	for i := range items {
		if items[i].ID == id {
			items[i].Status = "closed"
			items[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			writeJSON(w, http.StatusOK, items[i])
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "handoff not found"})
}

func (s *Service) listGaps(w http.ResponseWriter, _ *http.Request, pr contracts.Principal) {
	s.mu.RLock()
	items := append([]GapItem(nil), s.gaps[pr.TenantID]...)
	s.mu.RUnlock()
	writeJSON(w, http.StatusOK, map[string]any{"items": items, "total": len(items)})
}

func (s *Service) createGap(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	var req struct {
		Question string `json:"question"`
		TraceID  string `json:"trace_id,omitempty"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Question) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "question is required"})
		return
	}
	s.mu.Lock()
	id := fmt.Sprintf("gap-%d", len(s.gaps[pr.TenantID])+1)
	item := GapItem{
		ID:        id,
		Question:  strings.TrimSpace(req.Question),
		TraceID:   strings.TrimSpace(req.TraceID),
		Status:    "pending",
		UpdatedAt: time.Now().UTC().Format(time.RFC3339),
	}
	s.gaps[pr.TenantID] = append(s.gaps[pr.TenantID], item)
	s.mu.Unlock()
	writeJSON(w, http.StatusCreated, item)
}

func (s *Service) promoteGap(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	id := r.PathValue("id")
	var req struct {
		Answer string `json:"answer"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&req); err != nil || strings.TrimSpace(req.Answer) == "" {
		writeJSON(w, http.StatusBadRequest, map[string]string{"error": "answer is required"})
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	items := s.gaps[pr.TenantID]
	for i := range items {
		if items[i].ID == id {
			items[i].Answer = strings.TrimSpace(req.Answer)
			items[i].Status = "published"
			items[i].UpdatedAt = time.Now().UTC().Format(time.RFC3339)
			writeJSON(w, http.StatusOK, items[i])
			return
		}
	}
	writeJSON(w, http.StatusNotFound, map[string]string{"error": "gap not found"})
}
