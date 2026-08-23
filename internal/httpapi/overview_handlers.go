package httpapi

import "net/http"

func (s *Server) handleListProofs(w http.ResponseWriter, r *http.Request) {
	ps, err := s.app.ListProofs(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *Server) handleListAllRechecks(w http.ResponseWriter, r *http.Request) {
	bs, err := s.app.ListAllRechecks(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, bs)
}

func (s *Server) handleStats(w http.ResponseWriter, r *http.Request) {
	st, err := s.app.ComputeStats(r.Context())
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, st)
}
