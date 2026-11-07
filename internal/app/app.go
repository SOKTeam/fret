// Package app assemble les composants de Fret et gère leur cycle de vie.
package app

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/laidwin/fret/internal/api"
	"github.com/laidwin/fret/internal/auth"
	"github.com/laidwin/fret/internal/config"
	"github.com/laidwin/fret/internal/events"
	"github.com/laidwin/fret/internal/secret"
	"github.com/laidwin/fret/internal/store"
)

const shutdownTimeout = 10 * time.Second

// Run démarre Fret et bloque jusqu'à l'annulation de ctx, puis s'arrête proprement.
func Run(ctx context.Context, cfg config.Config, log *slog.Logger, version string, web fs.FS) error {
	for _, dir := range []string{cfg.DataDir, cfg.DownloadDir} {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return fmt.Errorf("création de %s : %w", dir, err)
		}
	}

	// Clé de chiffrement des identifiants de comptes : créée au premier démarrage.
	if _, err := secret.LoadOrCreate(filepath.Join(cfg.DataDir, "secret.key")); err != nil {
		return err
	}

	st, err := store.Open(ctx, cfg.DataDir)
	if err != nil {
		return err
	}
	defer func() { _ = st.Close() }()

	bus := events.New()
	srv := api.New(api.Deps{
		Auth:     auth.New(st),
		AuthMode: cfg.Auth,
		Bus:      bus,
		Log:      log,
		Version:  version,
		Web:      web,
		DevCORS:  cfg.DevCORS,
	})

	httpSrv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           srv,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		WriteTimeout:      60 * time.Second, // le flux SSE lève cette limite pour lui-même
		IdleTimeout:       120 * time.Second,
		ErrorLog:          slog.NewLogLogger(log.Handler(), slog.LevelWarn),
	}
	var lc net.ListenConfig
	ln, err := lc.Listen(ctx, "tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("écoute sur %s : %w", cfg.Addr, err)
	}

	purgeCtx, stopPurge := context.WithCancel(ctx)
	defer stopPurge()
	go srv.RunPurge(purgeCtx)

	if cfg.Auth == config.AuthNone {
		log.Warn("authentification désactivée (FRET_AUTH=none) : ne pas exposer Fret sans protection devant")
	}
	log.Info("Fret ouvre le quai", "version", version, "addr", displayAddr(ln.Addr()), "data", cfg.DataDir, "entrepot", cfg.DownloadDir)

	serveErr := make(chan error, 1)
	go func() { serveErr <- httpSrv.Serve(ln) }()

	select {
	case err := <-serveErr:
		return err
	case <-ctx.Done():
	}

	log.Info("fermeture du quai…")
	bus.Close() // termine les flux SSE en cours, sinon Shutdown les attendrait
	shutdownCtx, cancel := context.WithTimeout(context.Background(), shutdownTimeout)
	defer cancel()
	if err := httpSrv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("arrêt du serveur HTTP : %w", err)
	}
	if err := <-serveErr; err != nil && !errors.Is(err, http.ErrServerClosed) {
		return err
	}
	log.Info("quai fermé")
	return nil
}

func displayAddr(a net.Addr) string {
	tcp, ok := a.(*net.TCPAddr)
	if ok && tcp.IP.IsUnspecified() {
		return fmt.Sprintf("http://localhost:%d", tcp.Port)
	}
	return "http://" + a.String()
}
