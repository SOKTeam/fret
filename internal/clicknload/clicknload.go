// Package clicknload est la collecte : un serveur compatible Click'n'Load (port 9666) qui reçoit
// les liens envoyés par les sites et extensions de navigateur, comme JDownloader ou pyLoad.
//
// Points d'entrée : GET /jdcheck.js (détection), POST /flash/add (liens en clair),
// POST /flash/addcrypted2 (liens chiffrés AES-128-CBC, clé fournie par une fonction JavaScript « jk »).
package clicknload

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/laidwin/fret/internal/queue"
	"github.com/laidwin/fret/internal/store"
)

const settingsKey = "collecte.settings"

// Settings règlent la collecte.
type Settings struct {
	Enabled bool `json:"enabled"` // la collecte répond aux sites
	Confirm bool `json:"confirm"` // les envois collectés attendent une confirmation avant de partir
}

// DefaultSettings : collecte active, confirmation demandée (n'importe quelle page web peut envoyer des liens).
var DefaultSettings = Settings{Enabled: true, Confirm: true}

// Adder crée un envoi (le quai).
type Adder interface {
	AddPackage(ctx context.Context, in queue.NewPackage) (queue.PackageView, error)
}

// Server est la collecte.
type Server struct {
	st  *store.Store
	q   Adder
	log *slog.Logger

	mu       sync.Mutex
	settings Settings
}

// New crée la collecte et charge ses réglages.
func New(ctx context.Context, st *store.Store, q Adder, log *slog.Logger) (*Server, error) {
	s := &Server{st: st, q: q, log: log, settings: DefaultSettings}
	if _, err := st.LoadJSON(ctx, settingsKey, &s.settings); err != nil {
		return nil, err
	}
	return s, nil
}

// Settings renvoie les réglages.
func (s *Server) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// UpdateSettings enregistre les réglages ; ils s'appliquent à la requête suivante.
func (s *Server) UpdateSettings(ctx context.Context, in Settings) (Settings, error) {
	if err := s.st.SaveJSON(ctx, settingsKey, in); err != nil {
		return Settings{}, err
	}
	s.mu.Lock()
	s.settings = in
	s.mu.Unlock()
	return in, nil
}

// Run écoute sur addr jusqu'à l'annulation de ctx. Une adresse vide désactive la collecte.
func (s *Server) Run(ctx context.Context, addr string) error {
	if addr == "" {
		return nil
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("collecte : écoute sur %s : %w", addr, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	s.log.Info("collecte Click'n'Load à l'écoute", "addr", ln.Addr().String())
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()
	if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	return nil
}

// Handler renvoie le routeur de la collecte.
func (s *Server) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("/jdcheck.js", s.jdcheck)
	mux.HandleFunc("/crossdomain.xml", crossdomain)
	mux.HandleFunc("/flash/add", s.add)
	mux.HandleFunc("/flash/addcrypted2", s.addCrypted)
	mux.HandleFunc("/", hello)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !s.Settings().Enabled {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Access-Control-Allow-Origin", "*")
		r.Body = http.MaxBytesReader(w, r.Body, 1<<20)
		mux.ServeHTTP(w, r)
	})
}

// jdcheck permet aux sites de détecter un gestionnaire compatible.
func (s *Server) jdcheck(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
	_, _ = w.Write([]byte("jdownloader=true;\nvar version='fret';\n"))
}

func crossdomain(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/xml; charset=utf-8")
	_, _ = w.Write([]byte(`<?xml version="1.0"?>
<!DOCTYPE cross-domain-policy SYSTEM "http://www.macromedia.com/xml/dtds/cross-domain-policy.dtd">
<cross-domain-policy><allow-access-from domain="*" /></cross-domain-policy>
`))
}

func hello(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && strings.TrimSuffix(r.URL.Path, "/") != "/flash" {
		http.NotFound(w, r)
		return
	}
	_, _ = w.Write([]byte("JDownloader\r\n"))
}

func (s *Server) add(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "failed", http.StatusBadRequest)
		return
	}
	s.collect(w, r, strings.Split(r.Form.Get("urls"), "\n"))
}

func (s *Server) addCrypted(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseForm(); err != nil {
		http.Error(w, "failed", http.StatusBadRequest)
		return
	}
	links, err := Decrypt(r.Form.Get("jk"), r.Form.Get("crypted"))
	if err != nil {
		s.log.Warn("collecte : liens chiffrés illisibles", "err", err)
		http.Error(w, "failed "+err.Error(), http.StatusBadRequest)
		return
	}
	s.collect(w, r, links)
}

// collect crée l'envoi, bloqué jusqu'à confirmation si le réglage le demande.
func (s *Server) collect(w http.ResponseWriter, r *http.Request, links []string) {
	source := strings.TrimSpace(r.Form.Get("source"))
	name := strings.TrimSpace(r.Form.Get("package"))
	if name == "" {
		name = "Collecte"
		if u, err := url.Parse(source); err == nil && u.Hostname() != "" {
			name = "Collecte depuis " + strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	password := strings.TrimSpace(strings.SplitN(r.Form.Get("passwords"), "\n", 2)[0])

	p, err := s.q.AddPackage(r.Context(), queue.NewPackage{
		Name: name, Links: links, Password: password,
		Hold: s.Settings().Confirm, Source: "collecte",
	})
	if err != nil {
		s.log.Warn("collecte refusée", "source", source, "err", err)
		http.Error(w, "failed "+err.Error(), http.StatusBadRequest)
		return
	}
	s.log.Info("envoi collecté", "package", p.ID, "name", p.Name, "files", len(p.Files), "source", source)
	_, _ = w.Write([]byte("success\r\n"))
}

// jkKeyRe extrait la clé de la fonction « jk » : function f(){ return '31323334…'; }.
var jkKeyRe = regexp.MustCompile(`['"]([0-9a-fA-F]{32})['"]`)

// Decrypt déchiffre les liens d'un « addcrypted2 » : clé AES-128 tirée de jk (sans exécuter de JavaScript),
// vecteur d'initialisation égal à la clé, liens séparés par des retours à la ligne.
func Decrypt(jk, crypted string) ([]string, error) {
	m := jkKeyRe.FindStringSubmatch(jk)
	if m == nil {
		return nil, errors.New("clé introuvable dans jk")
	}
	key, err := hex.DecodeString(m[1])
	if err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.ReplaceAll(crypted, " ", "+")))
	if err != nil {
		return nil, fmt.Errorf("données chiffrées illisibles : %w", err)
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errors.New("taille des données chiffrées invalide")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, key).CryptBlocks(plain, data) //nolint:gosec // IV = clé : imposé par le protocole Click'n'Load
	text := strings.TrimRight(string(plain), "\x00")
	var links []string
	for _, l := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if l = strings.TrimSpace(l); l != "" {
			links = append(links, l)
		}
	}
	if len(links) == 0 {
		return nil, errors.New("aucun lien après déchiffrement")
	}
	return links, nil
}
