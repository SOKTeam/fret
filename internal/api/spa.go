package api

import (
	"errors"
	"io/fs"
	"net/http"
	"path"
	"strings"
)

// shellFile est la page générée par adapter-static (option fallback) : une coque vide que le routeur
// côté client (SvelteKit) remplit selon l'URL.
const shellFile = "200.html"

// spa sert l'interface compilée. Un chemin qui ne correspond à aucun fichier renvoie la coque.
func (s *Server) spa() http.HandlerFunc {
	if s.Web == nil {
		return missingUI
	}
	if _, err := fs.Stat(s.Web, shellFile); err != nil {
		return missingUI
	}
	files := http.FileServerFS(s.Web)

	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			w.Header().Set("Allow", "GET, HEAD")
			http.Error(w, "méthode non autorisée", http.StatusMethodNotAllowed)
			return
		}
		name := strings.TrimPrefix(path.Clean(r.URL.Path), "/")
		info, err := fs.Stat(s.Web, name)
		if name == "" || name == shellFile || errors.Is(err, fs.ErrNotExist) || (err == nil && info.IsDir()) {
			// Route de l'application (ex. /settings) : renvoyer la coque, jamais mise en cache
			// pour qu'une mise à jour de Fret soit visible au rechargement.
			serveShell(w, r, s.Web)
			return
		}
		if strings.HasPrefix(name, "_app/immutable/") {
			// Fichiers nommés d'après leur contenu : cache d'un an.
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		}
		files.ServeHTTP(w, r)
	}
}

func serveShell(w http.ResponseWriter, r *http.Request, web fs.FS) {
	body, err := fs.ReadFile(web, shellFile)
	if err != nil {
		http.Error(w, "interface illisible", http.StatusInternalServerError)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	if r.Method == http.MethodHead {
		return
	}
	_, _ = w.Write(body)
}

func missingUI(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusServiceUnavailable)
	_, _ = w.Write([]byte("Interface non compilée : lance « make web » puis recompile Fret.\nL'API reste disponible sous /api/v1.\n"))
}
