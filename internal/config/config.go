// Package config charge la configuration de démarrage depuis les flags et les variables FRET_*.
// Tout ce qui peut changer à chaud (portes de quai, gabarit, comptes…) vit en base, pas ici.
package config

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// AuthMode indique comment l'interface et l'API sont protégées.
type AuthMode string

const (
	AuthPassword AuthMode = "password" // mot de passe + sessions + jetons d'API
	AuthNone     AuthMode = "none"     // aucune protection : Fret est derrière un reverse proxy
)

// Config regroupe les réglages de démarrage.
type Config struct {
	Addr         string   // adresse HTTP de l'interface et de l'API
	CollecteAddr string   // adresse du serveur Click'n'Load, "" pour le couper
	DataDir      string   // base SQLite, clé secrète
	DownloadDir  string   // entrepôt par défaut
	Auth         AuthMode // mode d'authentification
	LogLevel     slog.Level
	LogFormat    string // text | json
	DevCORS      string // origine autorisée en développement (serveur Vite), vide en production
}

// Load lit les flags de args puis complète avec les variables d'environnement.
// Un flag explicite l'emporte sur la variable d'environnement, qui l'emporte sur la valeur par défaut.
func Load(args []string, getenv func(string) string) (Config, error) {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)

	env := func(key, def string) string {
		if v := strings.TrimSpace(getenv(key)); v != "" {
			return v
		}
		return def
	}

	var (
		cfg       Config
		auth      string
		logLevel  string
		logFormat string
	)
	fs.StringVar(&cfg.Addr, "addr", env("FRET_ADDR", ":8080"), "adresse HTTP de l'interface (FRET_ADDR)")
	// Collecte limitée à la machine par défaut ; l'image Docker l'ouvre (FRET_COLLECTE_ADDR=:9666).
	fs.StringVar(&cfg.CollecteAddr, "collecte-addr", env("FRET_COLLECTE_ADDR", "127.0.0.1:9666"), "adresse de la collecte Click'n'Load, « off » pour la couper (FRET_COLLECTE_ADDR)")
	fs.StringVar(&cfg.DataDir, "data-dir", env("FRET_DATA_DIR", "./data"), "dossier des données (FRET_DATA_DIR)")
	fs.StringVar(&cfg.DownloadDir, "download-dir", env("FRET_DOWNLOAD_DIR", "./downloads"), "entrepôt par défaut (FRET_DOWNLOAD_DIR)")
	fs.StringVar(&auth, "auth", env("FRET_AUTH", string(AuthPassword)), "authentification : password | none (FRET_AUTH)")
	fs.StringVar(&logLevel, "log-level", env("FRET_LOG_LEVEL", "info"), "niveau de logs : debug | info | warn | error (FRET_LOG_LEVEL)")
	fs.StringVar(&logFormat, "log-format", env("FRET_LOG_FORMAT", "text"), "format des logs : text | json (FRET_LOG_FORMAT)")
	fs.StringVar(&cfg.DevCORS, "dev-cors", env("FRET_DEV_CORS", ""), "origine autorisée en développement (FRET_DEV_CORS)")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if strings.EqualFold(cfg.CollecteAddr, "off") {
		cfg.CollecteAddr = ""
	}

	switch AuthMode(auth) {
	case AuthPassword, AuthNone:
		cfg.Auth = AuthMode(auth)
	default:
		return Config{}, fmt.Errorf("auth : valeur inconnue %q (attendu password ou none)", auth)
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(logLevel)); err != nil {
		return Config{}, fmt.Errorf("log-level : %w", err)
	}

	switch logFormat {
	case "text", "json":
		cfg.LogFormat = logFormat
	default:
		return Config{}, fmt.Errorf("log-format : valeur inconnue %q (attendu text ou json)", logFormat)
	}

	if cfg.DataDir == "" {
		return Config{}, errors.New("data-dir ne peut pas être vide")
	}
	return cfg, nil
}

// Logger construit le logger slog correspondant à la configuration.
func (c Config) Logger() *slog.Logger {
	opts := &slog.HandlerOptions{Level: c.LogLevel}
	if c.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}
