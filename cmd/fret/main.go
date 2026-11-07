// Commande fret : gestionnaire de téléchargements auto-hébergé.
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/signal"
	"runtime/debug"
	"syscall"
	"time"

	"github.com/laidwin/fret/internal/app"
	"github.com/laidwin/fret/internal/config"
	"github.com/laidwin/fret/web"
)

// version est injectée à la compilation : -ldflags "-X main.version=1.2.3".
var version = "dev"

const usage = `Fret - gestionnaire de téléchargements auto-hébergé

Usage :
  fret serve [options]   ouvre le quai (interface web et API)
  fret add <lien>…       crée un envoi sur un Fret en marche (fret add -h)
  fret status            affiche l'état du quai
  fret healthcheck       vérifie qu'un Fret local répond (pour Docker)
  fret version           affiche la version
  fret help              affiche cette aide

Options de « fret serve » : fret serve -h
« add » et « status » utilisent FRET_URL (défaut http://localhost:8080)
et FRET_TOKEN (jeton d'API créé dans Réglages).
`

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}

func run(args []string, stdout, stderr io.Writer) int {
	cmd := "serve"
	if len(args) > 0 {
		cmd, args = args[0], args[1:]
	}

	switch cmd {
	case "serve":
		return serve(args, stderr)
	case "add":
		return cmdAdd(args, os.Stdin, stdout, stderr)
	case "status":
		return cmdStatus(stdout, stderr)
	case "healthcheck":
		return healthcheck(args, stderr)
	case "version", "-v", "--version":
		fmt.Fprintln(stdout, "fret", resolvedVersion())
		return 0
	case "help", "-h", "--help":
		fmt.Fprint(stdout, usage)
		return 0
	default:
		fmt.Fprintf(stderr, "commande inconnue : %s\n\n%s", cmd, usage)
		return 2
	}
}

func serve(args []string, stderr io.Writer) int {
	cfg, err := config.Load(args, os.Getenv)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		fmt.Fprintln(stderr, "configuration :", err)
		return 2
	}
	log := cfg.Logger()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := app.Run(ctx, cfg, log, resolvedVersion(), web.FS()); err != nil {
		log.Error("arrêt sur erreur", "err", err)
		return 1
	}
	return 0
}

// healthcheck interroge /api/v1/health sur l'adresse d'écoute configurée (FRET_ADDR ou -addr).
func healthcheck(args []string, stderr io.Writer) int {
	cfg, err := config.Load(args, os.Getenv)
	if err != nil {
		fmt.Fprintln(stderr, "configuration :", err)
		return 2
	}
	host, port, err := net.SplitHostPort(cfg.Addr)
	if err != nil {
		fmt.Fprintln(stderr, "adresse invalide :", err)
		return 2
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "http://"+net.JoinHostPort(host, port)+"/api/v1/health", nil)
	if err != nil {
		fmt.Fprintln(stderr, err)
		return 2
	}
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		fmt.Fprintln(stderr, "Fret ne répond pas :", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(stderr, "Fret répond", resp.Status)
		return 1
	}
	return 0
}

// resolvedVersion complète « dev » avec le commit Git quand le binaire a été compilé depuis le dépôt.
func resolvedVersion() string {
	if version != "dev" {
		return version
	}
	info, ok := debug.ReadBuildInfo()
	if !ok {
		return version
	}
	var rev, dirty string
	for _, s := range info.Settings {
		switch s.Key {
		case "vcs.revision":
			rev = s.Value
		case "vcs.modified":
			if s.Value == "true" {
				dirty = "-modifié"
			}
		}
	}
	if len(rev) >= 7 {
		return "dev-" + rev[:7] + dirty
	}
	return version
}
