// Package api expose l'API REST (/api/v1), le flux d'événements SSE et l'interface web embarquée.
package api

import (
	"context"
	"io/fs"
	"log/slog"
	"net/http"
	"runtime/debug"
	"time"

	"github.com/laidwin/fret/internal/accounts"
	"github.com/laidwin/fret/internal/auth"
	"github.com/laidwin/fret/internal/carriers"
	"github.com/laidwin/fret/internal/clicknload"
	"github.com/laidwin/fret/internal/config"
	"github.com/laidwin/fret/internal/events"
	"github.com/laidwin/fret/internal/queue"
)

// Deps regroupe ce dont l'API a besoin.
type Deps struct {
	Auth         *auth.Service
	AuthMode     config.AuthMode
	Bus          *events.Bus
	Queue        *queue.Manager
	Accounts     *accounts.Service
	Carriers     *carriers.Resolver
	Collecte     *clicknload.Server
	CollecteAddr string // adresse d'écoute de la collecte, pour l'afficher
	Log          *slog.Logger
	Version      string
	Web          fs.FS  // interface compilée (contenu de web/build), peut être vide
	DevCORS      string // origine du serveur Vite en développement, vide sinon
}

// Server est le handler HTTP principal.
type Server struct {
	Deps
	log     *slog.Logger
	mux     *http.ServeMux
	limiter *loginLimiter
	root    http.Handler
}

// New construit le serveur et ses routes.
func New(d Deps) *Server {
	s := &Server{Deps: d, log: d.Log, mux: http.NewServeMux(), limiter: newLoginLimiter()}
	s.routes()

	// Protection CSRF de la bibliothèque standard : refuse les requêtes non sûres venant d'un autre site
	// (en-têtes Sec-Fetch-Site / Origin). Les clients hors navigateur (CLI, scripts) ne sont pas concernés.
	csrf := http.NewCrossOriginProtection()
	if d.DevCORS != "" {
		_ = csrf.AddTrustedOrigin(d.DevCORS)
	}
	s.root = s.recoverer(s.logRequests(securityHeaders(csrf.Handler(s.mux))))
	return s
}

func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.root.ServeHTTP(w, r)
}

func (s *Server) routes() {
	public := func(pattern string, h http.HandlerFunc) { s.mux.Handle(pattern, h) }
	private := func(pattern string, h http.HandlerFunc) { s.mux.Handle(pattern, s.requireAuth(h)) }

	public("GET /api/v1/health", s.handler(s.health))
	public("GET /api/v1/auth/state", s.handler(s.authState))
	public("POST /api/v1/auth/setup", s.handler(s.authSetup))
	public("POST /api/v1/auth/login", s.handler(s.authLogin))
	public("POST /api/v1/auth/logout", s.handler(s.authLogout))

	private("POST /api/v1/auth/password", s.handler(s.authChangePassword))
	private("GET /api/v1/tokens", s.handler(s.listTokens))
	private("POST /api/v1/tokens", s.handler(s.createToken))
	private("DELETE /api/v1/tokens/{id}", s.handler(s.deleteToken))
	private("GET /api/v1/events", s.handler(s.events))
	if s.Queue != nil {
		s.queueRoutes(private)
		s.postprocessRoutes(private)
	}
	if s.Queue != nil && s.Accounts != nil && s.Carriers != nil {
		s.carrierRoutes(private)
	}

	// Toute autre route d'API : 404 en JSON, jamais la page de l'interface.
	public("/api/", s.handler(func(http.ResponseWriter, *http.Request) error { return errNotFound }))
	public("/", s.spa())
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request) error {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok", "version": s.Version})
	return nil
}

// RunPurge supprime régulièrement les sessions expirées, jusqu'à l'annulation de ctx.
func (s *Server) RunPurge(ctx context.Context) {
	if s.AuthMode == config.AuthNone {
		return
	}
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		if err := s.Auth.PurgeExpired(ctx); err != nil && ctx.Err() == nil {
			s.log.Warn("purge des sessions", "err", err)
		}
		s.limiter.cleanup()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				if v == http.ErrAbortHandler { //nolint:errorlint // valeur passée à panic, pas une erreur enveloppée
					panic(v)
				}
				s.log.Error("panique dans un handler", "path", r.URL.Path, "panic", v, "stack", string(debug.Stack()))
				s.writeError(w, r, errorf(http.StatusInternalServerError, "internal", "erreur interne"))
			}
		}()
		next.ServeHTTP(w, r)
	})
}

func (s *Server) logRequests(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.log.Log(r.Context(), logLevelFor(rec.status), "requête",
			"method", r.Method, "path", r.URL.Path, "status", rec.status, "duration", time.Since(start).Round(time.Microsecond))
	})
}

func securityHeaders(next http.Handler) http.Handler {
	const csp = "default-src 'self'; script-src 'self' 'unsafe-inline'; style-src 'self' 'unsafe-inline'; " +
		"img-src 'self' data:; font-src 'self'; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'"
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Content-Security-Policy", csp)
		next.ServeHTTP(w, r)
	})
}
