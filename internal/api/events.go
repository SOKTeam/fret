package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"
)

const sseHeartbeat = 25 * time.Second

// events diffuse le bus interne en Server-Sent Events.
// Le client reçoit d'abord « hello », puis chaque événement sous son type ; un commentaire « ping »
// toutes les 25 s garde la connexion ouverte à travers les proxys.
func (s *Server) events(w http.ResponseWriter, r *http.Request) error {
	rc := http.NewResponseController(w)
	// Pas de délai d'écriture pour un flux qui dure.
	if err := rc.SetWriteDeadline(time.Time{}); err != nil && !isUnsupported(err) {
		return err
	}

	sub := s.Bus.Subscribe(256)
	defer sub.Close()

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache")
	h.Set("Connection", "keep-alive")
	h.Set("X-Accel-Buffering", "no") // nginx : ne pas mettre le flux en tampon
	w.WriteHeader(http.StatusOK)

	if err := writeSSE(w, "hello", 0, map[string]string{"version": s.Version}); err != nil {
		return nil
	}
	if _, err := fmt.Fprint(w, "retry: 3000\n\n"); err != nil {
		return nil
	}
	if err := rc.Flush(); err != nil {
		return nil
	}

	ping := time.NewTicker(sseHeartbeat)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return nil
		case ev, ok := <-sub.C:
			if !ok {
				return nil // arrêt du serveur
			}
			if err := writeSSE(w, ev.Type, ev.ID, ev); err != nil {
				return nil
			}
		case <-ping.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return nil
			}
		}
		if err := rc.Flush(); err != nil {
			return nil
		}
	}
}

func writeSSE(w http.ResponseWriter, event string, id uint64, data any) error {
	b, err := json.Marshal(data)
	if err != nil {
		return err
	}
	if id > 0 {
		if _, err := fmt.Fprintf(w, "id: %d\n", id); err != nil {
			return err
		}
	}
	_, err = fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b)
	return err
}

func isUnsupported(err error) bool {
	return errors.Is(err, http.ErrNotSupported)
}
