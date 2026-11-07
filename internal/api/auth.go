package api

import (
	"errors"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/time/rate"

	"github.com/laidwin/fret/internal/auth"
	"github.com/laidwin/fret/internal/config"
)

const sessionCookie = "fret_session"

// requireAuth laisse passer une session valide (cookie) ou un jeton d'API (Authorization: Bearer).
func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.AuthMode == config.AuthNone {
			next.ServeHTTP(w, r)
			return
		}
		if token, ok := bearerToken(r); ok {
			if err := s.Auth.CheckAPIToken(r.Context(), token); err != nil {
				s.authFailure(w, r, err)
				return
			}
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			s.writeError(w, r, errUnauthorized)
			return
		}
		renewed, err := s.Auth.CheckSession(r.Context(), c.Value)
		if err != nil {
			s.authFailure(w, r, err)
			return
		}
		if !renewed.IsZero() {
			setSessionCookie(w, r, c.Value, renewed)
		}
		next.ServeHTTP(w, r)
	})
}

func (s *Server) authFailure(w http.ResponseWriter, r *http.Request, err error) {
	if errors.Is(err, auth.ErrNotFound) {
		s.writeError(w, r, errUnauthorized)
		return
	}
	s.writeError(w, r, err)
}

// authenticated indique si la requête porte une session ou un jeton valide, sans rien modifier.
func (s *Server) authenticated(r *http.Request) bool {
	if s.AuthMode == config.AuthNone {
		return true
	}
	if token, ok := bearerToken(r); ok {
		return s.Auth.CheckAPIToken(r.Context(), token) == nil
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return false
	}
	_, err = s.Auth.CheckSession(r.Context(), c.Value)
	return err == nil
}

func bearerToken(r *http.Request) (string, bool) {
	h := r.Header.Get("Authorization")
	scheme, token, ok := strings.Cut(h, " ")
	if !ok || !strings.EqualFold(scheme, "Bearer") || token == "" {
		return "", false
	}
	return strings.TrimSpace(token), true
}

// Secure dépend de la connexion : Fret est souvent servi en HTTP sur le réseau local.
func setSessionCookie(w http.ResponseWriter, r *http.Request, token string, expires time.Time) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // Secure est activé dès que la requête arrive en HTTPS
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(time.Until(expires).Seconds()),
		HttpOnly: true,
		Secure:   isHTTPS(r),
		SameSite: http.SameSiteLaxMode,
	})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{ //nolint:gosec // cookie d'effacement, sans valeur
		Name: sessionCookie, Path: "/", MaxAge: -1, HttpOnly: true, Secure: isHTTPS(r), SameSite: http.SameSiteLaxMode,
	})
}

// isHTTPS reconnaît une connexion TLS directe ou derrière un reverse proxy.
func isHTTPS(r *http.Request) bool {
	return r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
}

type authStateResponse struct {
	Mode          config.AuthMode `json:"mode"`
	SetupRequired bool            `json:"setupRequired"`
	Authenticated bool            `json:"authenticated"`
}

func (s *Server) authState(w http.ResponseWriter, r *http.Request) error {
	resp := authStateResponse{Mode: s.AuthMode, Authenticated: true}
	if s.AuthMode == config.AuthPassword {
		required, err := s.Auth.SetupRequired(r.Context())
		if err != nil {
			return err
		}
		resp.SetupRequired = required
		resp.Authenticated = !required && s.authenticated(r)
	}
	writeJSON(w, http.StatusOK, resp)
	return nil
}

type passwordRequest struct {
	Password string `json:"password"`
}

func (s *Server) authSetup(w http.ResponseWriter, r *http.Request) error {
	if s.AuthMode == config.AuthNone {
		return errorf(http.StatusConflict, "auth_disabled", "l'authentification est désactivée (FRET_AUTH=none)")
	}
	var req passwordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	sess, err := s.Auth.Setup(r.Context(), req.Password, r.UserAgent())
	switch {
	case errors.Is(err, auth.ErrAlreadySetUp):
		return errorf(http.StatusConflict, "already_set_up", "le mot de passe est déjà défini")
	case errors.Is(err, auth.ErrWeakPassword):
		return errorf(http.StatusBadRequest, "weak_password", "le mot de passe doit faire au moins %d caractères", auth.MinPasswordLen)
	case err != nil:
		return err
	}
	setSessionCookie(w, r, sess.Token, sess.ExpiresAt)
	s.log.Info("mot de passe défini au premier lancement")
	writeJSON(w, http.StatusCreated, authStateResponse{Mode: s.AuthMode, Authenticated: true})
	return nil
}

func (s *Server) authLogin(w http.ResponseWriter, r *http.Request) error {
	if s.AuthMode == config.AuthNone {
		writeJSON(w, http.StatusOK, authStateResponse{Mode: s.AuthMode, Authenticated: true})
		return nil
	}
	ip := clientIP(r)
	if !s.limiter.allow(ip) {
		w.Header().Set("Retry-After", "60")
		return errorf(http.StatusTooManyRequests, "too_many_attempts", "trop de tentatives, réessaie dans une minute")
	}
	var req passwordRequest
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	sess, err := s.Auth.Login(r.Context(), req.Password, r.UserAgent())
	switch {
	case errors.Is(err, auth.ErrNotSetUp):
		return errorf(http.StatusConflict, "setup_required", "aucun mot de passe défini : termine d'abord le premier lancement")
	case errors.Is(err, auth.ErrBadCredentials):
		s.log.Warn("échec de connexion", "ip", ip)
		return errorf(http.StatusUnauthorized, "bad_credentials", "mot de passe incorrect")
	case err != nil:
		return err
	}
	setSessionCookie(w, r, sess.Token, sess.ExpiresAt)
	writeJSON(w, http.StatusOK, authStateResponse{Mode: s.AuthMode, Authenticated: true})
	return nil
}

func (s *Server) authLogout(w http.ResponseWriter, r *http.Request) error {
	if c, err := r.Cookie(sessionCookie); err == nil && s.AuthMode == config.AuthPassword {
		if err := s.Auth.Logout(r.Context(), c.Value); err != nil {
			return err
		}
	}
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) authChangePassword(w http.ResponseWriter, r *http.Request) error {
	if s.AuthMode == config.AuthNone {
		return errorf(http.StatusConflict, "auth_disabled", "l'authentification est désactivée (FRET_AUTH=none)")
	}
	var req struct {
		Current string `json:"current"`
		Next    string `json:"next"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	err := s.Auth.ChangePassword(r.Context(), req.Current, req.Next)
	switch {
	case errors.Is(err, auth.ErrBadCredentials):
		return errorf(http.StatusUnauthorized, "bad_credentials", "mot de passe actuel incorrect")
	case errors.Is(err, auth.ErrWeakPassword):
		return errorf(http.StatusBadRequest, "weak_password", "le mot de passe doit faire au moins %d caractères", auth.MinPasswordLen)
	case err != nil:
		return err
	}
	// Toutes les sessions sont fermées, y compris celle-ci.
	clearSessionCookie(w, r)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) listTokens(w http.ResponseWriter, r *http.Request) error {
	tokens, err := s.Auth.ListAPITokens(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, map[string]any{"tokens": tokens})
	return nil
}

func (s *Server) createToken(w http.ResponseWriter, r *http.Request) error {
	var req struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(w, r, &req); err != nil {
		return err
	}
	tok, secret, err := s.Auth.CreateAPIToken(r.Context(), req.Name)
	if err != nil {
		return errorf(http.StatusBadRequest, "invalid_name", "%s", err.Error())
	}
	writeJSON(w, http.StatusCreated, map[string]any{"token": tok, "secret": secret})
	return nil
}

func (s *Server) deleteToken(w http.ResponseWriter, r *http.Request) error {
	id, err := strconv.ParseInt(r.PathValue("id"), 10, 64)
	if err != nil {
		return errNotFound
	}
	if err := s.Auth.DeleteAPIToken(r.Context(), id); errors.Is(err, auth.ErrNotFound) {
		return errNotFound
	} else if err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// loginLimiter limite les tentatives de connexion par adresse IP : 5 d'affilée, puis 1 par minute.
type loginLimiter struct {
	mu       sync.Mutex
	limiters map[string]*limiterEntry
}

type limiterEntry struct {
	lim  *rate.Limiter
	seen time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{limiters: make(map[string]*limiterEntry)}
}

func (l *loginLimiter) allow(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	e, ok := l.limiters[ip]
	if !ok {
		e = &limiterEntry{lim: rate.NewLimiter(rate.Every(time.Minute), 5)}
		l.limiters[ip] = e
	}
	e.seen = time.Now()
	return e.lim.Allow()
}

// cleanup oublie les adresses inactives depuis plus d'une heure.
func (l *loginLimiter) cleanup() {
	l.mu.Lock()
	defer l.mu.Unlock()
	for ip, e := range l.limiters {
		if time.Since(e.seen) > time.Hour {
			delete(l.limiters, ip)
		}
	}
}

// clientIP renvoie l'adresse de la connexion. X-Forwarded-For n'est pas pris en compte :
// il est falsifiable par le client si aucun proxy de confiance ne le réécrit.
func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}
