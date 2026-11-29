// Package clicknload is the collection service: a Click'n'Load compatible server (port 9666) that receives
// links sent by websites and browser extensions, like JDownloader or pyLoad.
//
// Endpoints: GET /jdcheck.js (detection), POST /flash/add (plain links),
// POST /flash/addcrypted2 (AES-128-CBC encrypted links, key given by a JavaScript "jk" function).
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

	"github.com/sokteam/fret/internal/queue"
	"github.com/sokteam/fret/internal/store"
)

const settingsKey = "collect.settings"

// Settings configure the collection.
type Settings struct {
	Enabled bool `json:"enabled"` // collection answers websites
	Confirm bool `json:"confirm"` // collected packages wait for confirmation before leaving
}

// DefaultSettings: collection on, confirmation required (any web page can send links).
var DefaultSettings = Settings{Enabled: true, Confirm: true}

// Adder creates a package (the queue).
type Adder interface {
	AddPackage(ctx context.Context, in queue.NewPackage) (queue.PackageView, error)
}

// Server is the collection service.
type Server struct {
	st  *store.Store
	q   Adder
	log *slog.Logger

	mu       sync.Mutex
	settings Settings
}

// New creates the collection service and loads its settings.
func New(ctx context.Context, st *store.Store, q Adder, log *slog.Logger) (*Server, error) {
	s := &Server{st: st, q: q, log: log, settings: DefaultSettings}
	if _, err := st.LoadJSON(ctx, settingsKey, &s.settings); err != nil {
		return nil, err
	}
	return s, nil
}

// Settings returns the settings.
func (s *Server) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// UpdateSettings stores the settings; they apply from the next request.
func (s *Server) UpdateSettings(ctx context.Context, in Settings) (Settings, error) {
	if err := s.st.SaveJSON(ctx, settingsKey, in); err != nil {
		return Settings{}, err
	}
	s.mu.Lock()
	s.settings = in
	s.mu.Unlock()
	return in, nil
}

// Run listens on addr until ctx is cancelled. An empty address disables the collection.
func (s *Server) Run(ctx context.Context, addr string) error {
	if addr == "" {
		return nil
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("collection: listening on %s: %w", addr, err)
	}
	srv := &http.Server{
		Handler:           s.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      30 * time.Second,
	}
	s.log.Info("Click'n'Load collection listening", "addr", ln.Addr().String())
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

// Handler returns the collection router.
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

// jdcheck lets websites detect a compatible download manager.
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
		s.log.Warn("collection: unreadable encrypted links", "err", err)
		http.Error(w, "failed "+err.Error(), http.StatusBadRequest)
		return
	}
	s.collect(w, r, links)
}

// collect creates the package, held until confirmation if the setting asks for it.
func (s *Server) collect(w http.ResponseWriter, r *http.Request, links []string) {
	source := strings.TrimSpace(r.Form.Get("source"))
	name := strings.TrimSpace(r.Form.Get("package"))
	if name == "" {
		name = "Collection"
		if u, err := url.Parse(source); err == nil && u.Hostname() != "" {
			name = "Collected from " + strings.TrimPrefix(u.Hostname(), "www.")
		}
	}
	password := strings.TrimSpace(strings.SplitN(r.Form.Get("passwords"), "\n", 2)[0])

	p, err := s.q.AddPackage(r.Context(), queue.NewPackage{
		Name: name, Links: links, Password: password,
		Hold: s.Settings().Confirm, Source: "collect",
	})
	if err != nil {
		s.log.Warn("collection refused", "source", source, "err", err)
		http.Error(w, "failed "+err.Error(), http.StatusBadRequest)
		return
	}
	s.log.Info("package collected", "package", p.ID, "name", p.Name, "files", len(p.Files), "source", source)
	_, _ = w.Write([]byte("success\r\n"))
}

// jkKeyRe extracts the key from the "jk" function: function f(){ return '31323334…'; }.
var jkKeyRe = regexp.MustCompile(`['"]([0-9a-fA-F]{32})['"]`)

// Decrypt decrypts the links of an "addcrypted2": AES-128 key taken from jk (without running JavaScript),
// initialisation vector equal to the key, links separated by line breaks.
func Decrypt(jk, crypted string) ([]string, error) {
	m := jkKeyRe.FindStringSubmatch(jk)
	if m == nil {
		return nil, errors.New("key not found in jk")
	}
	key, err := hex.DecodeString(m[1])
	if err != nil {
		return nil, err
	}
	data, err := base64.StdEncoding.DecodeString(strings.TrimSpace(strings.ReplaceAll(crypted, " ", "+")))
	if err != nil {
		return nil, fmt.Errorf("unreadable encrypted data: %w", err)
	}
	if len(data) == 0 || len(data)%aes.BlockSize != 0 {
		return nil, errors.New("invalid encrypted data size")
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	plain := make([]byte, len(data))
	cipher.NewCBCDecrypter(block, key).CryptBlocks(plain, data) //nolint:gosec // IV = key: imposed by the Click'n'Load protocol
	text := strings.TrimRight(string(plain), "\x00")
	var links []string
	for _, l := range strings.FieldsFunc(text, func(r rune) bool { return r == '\n' || r == '\r' }) {
		if l = strings.TrimSpace(l); l != "" {
			links = append(links, l)
		}
	}
	if len(links) == 0 {
		return nil, errors.New("no link after decryption")
	}
	return links, nil
}
