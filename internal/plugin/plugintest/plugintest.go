// Package plugintest helps testing carriers against a fake service.
package plugintest

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// Reply is a canned answer.
type Reply struct {
	Status int               // 200 if 0
	Body   string            // body as is
	Header map[string]string // extra headers
}

// Server is a fake service: routes are "METHOD /path" (query ignored) or "METHOD /path?query" (exact).
type Server struct {
	*httptest.Server
	mu       sync.Mutex
	routes   map[string]http.HandlerFunc
	Requests []*http.Request // received requests, in order (bodies already read for forms)
}

// New starts a fake service, closed at the end of the test.
func New(t *testing.T) *Server {
	t.Helper()
	s := &Server{routes: map[string]http.HandlerFunc{}}
	s.Server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		s.mu.Lock()
		s.Requests = append(s.Requests, r)
		h, ok := s.routes[r.Method+" "+r.URL.Path+"?"+r.URL.RawQuery]
		if !ok {
			h, ok = s.routes[r.Method+" "+r.URL.Path]
		}
		s.mu.Unlock()
		if !ok {
			http.NotFound(w, r)
			return
		}
		h(w, r)
	}))
	t.Cleanup(s.Close)
	return s
}

// Handle sets a handler for a route.
func (s *Server) Handle(route string, h http.HandlerFunc) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.routes[route] = h
}

// Reply sets a canned answer for a route; "{{base}}" in the body becomes the server URL.
func (s *Server) Reply(route string, rep Reply) {
	s.Handle(route, func(w http.ResponseWriter, _ *http.Request) {
		for k, v := range rep.Header {
			w.Header().Set(k, strings.ReplaceAll(v, "{{base}}", s.URL))
		}
		if rep.Status != 0 {
			w.WriteHeader(rep.Status)
		}
		_, _ = w.Write([]byte(strings.ReplaceAll(rep.Body, "{{base}}", s.URL)))
	})
}

// Last returns the last request received on a path, or nil.
func (s *Server) Last(path string) *http.Request {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := len(s.Requests) - 1; i >= 0; i-- {
		if s.Requests[i].URL.Path == path {
			return s.Requests[i]
		}
	}
	return nil
}
