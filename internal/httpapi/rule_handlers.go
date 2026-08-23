package httpapi

import (
	"net/http"

	"task179-sigverify/internal/model"
)

// ---- 规则 handlers ----

type createRuleRequest struct {
	Name         string            `json:"name"`
	Description  string            `json:"description"`
	Threshold    int               `json:"threshold"`
	TotalParties int               `json:"totalParties"`
	Rounds       []model.RoundSpec `json:"rounds"`
}

func (s *Server) handleCreateRule(w http.ResponseWriter, r *http.Request) {
	var req createRuleRequest
	if err := parseBody(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	rule, err := s.app.CreateRule(r.Context(), req.Name, req.Description, req.Threshold, req.TotalParties, req.Rounds)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, rule)
}

func (s *Server) handleListRules(w http.ResponseWriter, r *http.Request) {
	rules, err := s.app.ListRules(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rules)
}

func (s *Server) handleGetRule(w http.ResponseWriter, r *http.Request) {
	rule, err := s.app.GetRule(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleActivateRule(w http.ResponseWriter, r *http.Request) {
	rule, err := s.app.ActivateRule(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}

func (s *Server) handleSupersedeRule(w http.ResponseWriter, r *http.Request) {
	rule, err := s.app.SupersedeRule(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, rule)
}
