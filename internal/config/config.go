// Package config loads the startup configuration from flags and FRET_* environment variables.
// Everything that can change at runtime (dock doors, gauge, accounts…) lives in the database, not here.
package config

import (
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"strings"
)

// AuthMode says how the UI and the API are protected.
type AuthMode string

const (
	AuthPassword AuthMode = "password" // password + sessions + API tokens
	AuthNone     AuthMode = "none"     // no protection: Fret sits behind a reverse proxy
)

// Config groups the startup settings.
type Config struct {
	Addr        string   // HTTP address of the UI and the API
	CollectAddr string   // Click'n'Load server address, "" to turn it off
	DataDir     string   // SQLite database, secret key
	DownloadDir string   // default warehouse (download root)
	Auth        AuthMode // authentication mode
	LogLevel    slog.Level
	LogFormat   string // text | json
	DevCORS     string // origin allowed in development (Vite server), empty in production
}

// Load reads flags from args, then falls back to environment variables.
// An explicit flag wins over the environment variable, which wins over the default value.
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
	fs.StringVar(&cfg.Addr, "addr", env("FRET_ADDR", ":8080"), "HTTP address of the UI (FRET_ADDR)")
	// Collection is limited to the local machine by default; the Docker image opens it (FRET_COLLECT_ADDR=:9666).
	fs.StringVar(&cfg.CollectAddr, "collect-addr", env("FRET_COLLECT_ADDR", "127.0.0.1:9666"), "Click'n'Load collection address, \"off\" to disable it (FRET_COLLECT_ADDR)")
	fs.StringVar(&cfg.DataDir, "data-dir", env("FRET_DATA_DIR", "./data"), "data directory (FRET_DATA_DIR)")
	fs.StringVar(&cfg.DownloadDir, "download-dir", env("FRET_DOWNLOAD_DIR", "./downloads"), "default warehouse (FRET_DOWNLOAD_DIR)")
	fs.StringVar(&auth, "auth", env("FRET_AUTH", string(AuthPassword)), "authentication: password | none (FRET_AUTH)")
	fs.StringVar(&logLevel, "log-level", env("FRET_LOG_LEVEL", "info"), "log level: debug | info | warn | error (FRET_LOG_LEVEL)")
	fs.StringVar(&logFormat, "log-format", env("FRET_LOG_FORMAT", "text"), "log format: text | json (FRET_LOG_FORMAT)")
	fs.StringVar(&cfg.DevCORS, "dev-cors", env("FRET_DEV_CORS", ""), "origin allowed in development (FRET_DEV_CORS)")

	if err := fs.Parse(args); err != nil {
		return Config{}, err
	}

	if strings.EqualFold(cfg.CollectAddr, "off") {
		cfg.CollectAddr = ""
	}

	switch AuthMode(auth) {
	case AuthPassword, AuthNone:
		cfg.Auth = AuthMode(auth)
	default:
		return Config{}, fmt.Errorf("auth: unknown value %q (expected password or none)", auth)
	}

	if err := cfg.LogLevel.UnmarshalText([]byte(logLevel)); err != nil {
		return Config{}, fmt.Errorf("log-level: %w", err)
	}

	switch logFormat {
	case "text", "json":
		cfg.LogFormat = logFormat
	default:
		return Config{}, fmt.Errorf("log-format: unknown value %q (expected text or json)", logFormat)
	}

	if cfg.DataDir == "" {
		return Config{}, errors.New("data-dir cannot be empty")
	}
	return cfg, nil
}

// Logger builds the slog logger matching the configuration.
func (c Config) Logger() *slog.Logger {
	opts := &slog.HandlerOptions{Level: c.LogLevel}
	if c.LogFormat == "json" {
		return slog.New(slog.NewJSONHandler(os.Stderr, opts))
	}
	return slog.New(slog.NewTextHandler(os.Stderr, opts))
}
