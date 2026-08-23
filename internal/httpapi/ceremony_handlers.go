package httpapi

import (
	"net/http"

	"task179-sigverify/internal/model"
)

type createCeremonyRequest struct {
	RuleID string `json:"ruleId"`
}

type importEventsRequest struct {
	Events []model.EventInput `json:"events"`
}

type recheckRequest struct {
	Reason string              `json:"reason"`
	Events []model.EventInput  `json:"events"`
}

func (s *Server) handleCreateCeremony(w http.ResponseWriter, r *http.Request) {
	var req createCeremonyRequest
	if err := parseBody(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	c, err := s.app.CreateCeremony(r.Context(), req.RuleID)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, c)
}

func (s *Server) handleListCeremonies(w http.ResponseWriter, r *http.Request) {
	cs, err := s.app.ListCeremonies(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) handleGetCeremony(w http.ResponseWriter, r *http.Request) {
	c, err := s.app.GetCeremony(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleImportEvents(w http.ResponseWriter, r *http.Request) {
	var req importEventsRequest
	if err := parseBody(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	res, err := s.app.ImportEvents(r.Context(), pathParam(r, "id"), req.Events)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleListEvents(w http.ResponseWriter, r *http.Request) {
	evs, err := s.app.ListEvents(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, evs)
}

func (s *Server) handleReplay(w http.ResponseWriter, r *http.Request) {
	res, err := s.app.Replay(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (s *Server) handleMissing(w http.ResponseWriter, r *http.Request) {
	m, err := s.app.Missing(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, m)
}

func (s *Server) handleConflicts(w http.ResponseWriter, r *http.Request) {
	c, err := s.app.Conflicts(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, c)
}

func (s *Server) handleSeal(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.Seal(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleGetProof(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.GetProof(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleLateRecheck(w http.ResponseWriter, r *http.Request) {
	var req recheckRequest
	if err := parseBody(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	b, err := s.app.LateEventRecheck(r.Context(), pathParam(r, "id"), req.Reason, req.Events)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, b)
}

func (s *Server) handleListRechecks(w http.ResponseWriter, r *http.Request) {
	bs, err := s.app.ListRechecks(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bs)
}
