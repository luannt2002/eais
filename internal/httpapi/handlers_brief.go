package httpapi

import (
	"encoding/json"
	"net/http"
	"sort"
	"time"

	"github.com/luannt2002/eais/core/brief"
	"github.com/luannt2002/eais/core/contracts"
	"github.com/luannt2002/eais/observability/traces"
)

func (s *server) registerBriefRoutes(mux *http.ServeMux) {
	mux.HandleFunc("GET /v1/brief", s.authed(s.briefGet))
	mux.HandleFunc("PATCH /v1/brief", s.authed(s.briefPatch))
	mux.HandleFunc("DELETE /v1/brief", s.authed(s.briefReset))
	mux.HandleFunc("DELETE /v1/brief/{key}", s.authed(s.briefDeleteKey))
	mux.HandleFunc("POST /v1/brief/session", s.authed(s.briefNewSession))
	mux.HandleFunc("POST /v1/brief/conflicts/{key}/resolve", s.authed(s.briefResolve))
}

func (s *server) briefService(w http.ResponseWriter, pr contracts.Principal) (*brief.Service, bool) {
	app, ok := s.appFor(pr)
	if !ok {
		writeJSON(w, http.StatusForbidden, errBody{Error: "tenant chưa được nạp trên máy chủ", Fault: contracts.FaultPolicy})
		return nil, false
	}
	svc, _ := app.Ask().Deps.Brief.(*brief.Service)
	if svc == nil {
		writeJSON(w, http.StatusNotFound, errBody{Error: "bộ nhớ ngữ cảnh chưa bật (EAIS_ENABLE_WORKING_BRIEF)", Fault: contracts.FaultCode})
		return nil, false
	}
	if pr.ID == "" {
		writeJSON(w, http.StatusForbidden, errBody{Error: "thiếu định danh người dùng", Fault: contracts.FaultPolicy})
		return nil, false
	}
	return svc, true
}

type briefView struct {
	Slots          []brief.Slot     `json:"slots"`
	Conflicts      []brief.Conflict `json:"conflicts"`
	LastResultRefs []string         `json:"last_result_refs"`
}

func viewOf(b *brief.Brief) briefView {
	v := briefView{Slots: []brief.Slot{}, Conflicts: []brief.Conflict{}, LastResultRefs: b.LastResultRefs}
	if v.LastResultRefs == nil {
		v.LastResultRefs = []string{}
	}
	for _, sl := range b.Slots {
		v.Slots = append(v.Slots, *sl)
	}
	for _, c := range b.Conflicts {
		v.Conflicts = append(v.Conflicts, *c)
	}
	sort.Slice(v.Slots, func(i, j int) bool { return v.Slots[i].Key < v.Slots[j].Key })
	sort.Slice(v.Conflicts, func(i, j int) bool { return v.Conflicts[i].Key < v.Conflicts[j].Key })
	return v
}

func (s *server) briefFail(w http.ResponseWriter, err error) {
	fault, msg := traces.SanitizeError(err)
	writeJSON(w, contracts.HTTPStatus(err), errBody{Error: msg, Fault: publicFault(fault)})
}

func (s *server) briefGet(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, ok := s.briefService(w, pr)
	if !ok {
		return
	}
	b, err := svc.Store.View(r.Context(), brief.KeyOf(pr))
	if err != nil {
		s.briefFail(w, err)
		return
	}
	b.Expire(time.Now())
	writeJSON(w, http.StatusOK, viewOf(b))
}

type briefPatchBody struct {
	Key        string `json:"key"`
	Value      string `json:"value"`
	TTLSeconds int64  `json:"ttl_seconds"`
}

func (s *server) briefPatch(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, ok := s.briefService(w, pr)
	if !ok {
		return
	}
	var in briefPatchBody
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<10)).Decode(&in); err != nil || in.Key == "" || in.Value == "" || in.TTLSeconds < 0 || in.TTLSeconds > 365*24*3600 {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần JSON {key, value, ttl_seconds?} hợp lệ", Fault: contracts.FaultInput})
		return
	}
	var out brief.Outcome
	err := svc.Store.Update(r.Context(), brief.KeyOf(pr), func(b *brief.Brief) error {
		out = b.Apply(in.Key, in.Value, brief.SrcUserExplicit, time.Duration(in.TTLSeconds)*time.Second, time.Now(), svc.PII)
		return nil
	})
	if err != nil {
		s.briefFail(w, err)
		return
	}
	status := http.StatusOK
	switch out.Kind {
	case brief.OutRejectedPII:
		status = http.StatusUnprocessableEntity
	case brief.OutIgnored:
		status = http.StatusBadRequest
	case brief.OutConflict:
		status = http.StatusConflict
	}
	writeJSON(w, status, map[string]any{"outcome": out.Kind, "conflict": out.Conflict})
}

func (s *server) briefDeleteKey(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, ok := s.briefService(w, pr)
	if !ok {
		return
	}
	key := r.PathValue("key")
	if err := svc.Store.Update(r.Context(), brief.KeyOf(pr), func(b *brief.Brief) error { b.Delete(key); return nil }); err != nil {
		s.briefFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) briefReset(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, ok := s.briefService(w, pr)
	if !ok {
		return
	}
	if err := svc.Store.Remove(r.Context(), brief.KeyOf(pr)); err != nil {
		s.briefFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) briefNewSession(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, ok := s.briefService(w, pr)
	if !ok {
		return
	}
	if err := svc.Store.Update(r.Context(), brief.KeyOf(pr), func(b *brief.Brief) error { b.NewSession(); return nil }); err != nil {
		s.briefFail(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) briefResolve(w http.ResponseWriter, r *http.Request, pr contracts.Principal) {
	svc, ok := s.briefService(w, pr)
	if !ok {
		return
	}
	var in struct {
		UseNew bool `json:"use_new"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<10)).Decode(&in); err != nil {
		writeJSON(w, http.StatusBadRequest, errBody{Error: "cần JSON {use_new: bool}", Fault: contracts.FaultInput})
		return
	}
	found := false
	err := svc.Store.Update(r.Context(), brief.KeyOf(pr), func(b *brief.Brief) error {
		found = b.ResolveConflict(r.PathValue("key"), in.UseNew, time.Now())
		return nil
	})
	if err != nil {
		s.briefFail(w, err)
		return
	}
	if !found {
		writeJSON(w, http.StatusNotFound, errBody{Error: "không có xung đột nào cho khóa này", Fault: contracts.FaultInput})
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
