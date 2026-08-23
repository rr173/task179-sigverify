package httpapi

import (
	"net/http"
)

type registerPartyRequest struct {
	Name      string `json:"name"`
	PublicKey string `json:"publicKey"`
}

func (s *Server) handleRegisterParty(w http.ResponseWriter, r *http.Request) {
	var req registerPartyRequest
	if err := parseBody(r, &req); err != nil {
		writeErr(w, err)
		return
	}
	p, err := s.app.RegisterParty(r.Context(), pathParam(r, "id"), req.Name, req.PublicKey)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, p)
}

func (s *Server) handleListParties(w http.ResponseWriter, r *http.Request) {
	parties, err := s.app.ListParties(r.Context(), r.URL.Query().Get("rule_id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, parties)
}

func (s *Server) handleGetParty(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.GetParty(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleConfirmParty(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.ConfirmParty(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleExitParty(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.ExitParty(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}

func (s *Server) handleRevokeParty(w http.ResponseWriter, r *http.Request) {
	p, err := s.app.RevokeParty(r.Context(), pathParam(r, "id"))
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, p)
}
