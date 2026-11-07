package api

import (
	"net/http"

	"github.com/laidwin/fret/internal/clicknload"
)

func (s *Server) postprocessRoutes(private func(string, http.HandlerFunc)) {
	private("GET /api/v1/settings/unpack", s.handler(s.getUnpackSettings))
	private("PUT /api/v1/settings/unpack", s.handler(s.putUnpackSettings))
	private("POST /api/v1/packages/{id}/confirm", s.handler(s.packageAction(s.Queue.ConfirmPackage)))
	private("POST /api/v1/packages/{id}/unpack", s.handler(s.unpackPackage))
	if s.Collecte != nil {
		private("GET /api/v1/settings/collecte", s.handler(s.getCollecteSettings))
		private("PUT /api/v1/settings/collecte", s.handler(s.putCollecteSettings))
	}
}

func (s *Server) getUnpackSettings(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, http.StatusOK, s.Queue.UnpackSettings())
	return nil
}

func (s *Server) putUnpackSettings(w http.ResponseWriter, r *http.Request) error {
	in := s.Queue.UnpackSettings()
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := s.Queue.UpdateUnpackSettings(r.Context(), in)
	if err != nil {
		return queueError(err)
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

func (s *Server) unpackPackage(w http.ResponseWriter, r *http.Request) error {
	id, err := pathID(r)
	if err != nil {
		return err
	}
	var in struct {
		Password *string `json:"password"`
	}
	if r.ContentLength != 0 {
		if err := decodeJSON(w, r, &in); err != nil {
			return err
		}
	}
	if err := s.Queue.UnpackPackage(r.Context(), id, in.Password); err != nil {
		return queueError(err)
	}
	w.WriteHeader(http.StatusAccepted)
	return nil
}

type collecteView struct {
	clicknload.Settings
	Addr string `json:"addr"` // adresse d'écoute, "" si la collecte n'écoute pas
}

func (s *Server) getCollecteSettings(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, http.StatusOK, collecteView{Settings: s.Collecte.Settings(), Addr: s.CollecteAddr})
	return nil
}

func (s *Server) putCollecteSettings(w http.ResponseWriter, r *http.Request) error {
	in := s.Collecte.Settings()
	if err := decodeJSON(w, r, &in); err != nil {
		return err
	}
	out, err := s.Collecte.UpdateSettings(r.Context(), in)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, collecteView{Settings: out, Addr: s.CollecteAddr})
	return nil
}
