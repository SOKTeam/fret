// Package store ouvre la base SQLite, applique les migrations et expose les requêtes générées par sqlc.
package store

import (
	"context"
	"database/sql"
	"embed"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/laidwin/fret/internal/store/db"

	_ "modernc.org/sqlite" // pilote SQLite pur Go (sans CGO)
)

//go:embed migrations/*.sql
var migrations embed.FS

// Store regroupe la connexion et les requêtes typées.
type Store struct {
	DB *sql.DB
	*db.Queries
}

// Open ouvre (ou crée) la base dans dir/fret.db et applique les migrations manquantes.
func Open(ctx context.Context, dir string) (*Store, error) {
	return open(ctx, filepath.Join(dir, "fret.db"))
}

// OpenMemory ouvre une base en mémoire, pour les tests.
func OpenMemory(ctx context.Context) (*Store, error) {
	return open(ctx, ":memory:")
}

func open(ctx context.Context, path string) (*Store, error) {
	q := url.Values{}
	for _, p := range []string{
		"journal_mode(WAL)",   // lectures pendant les écritures
		"busy_timeout(5000)",  // attendre plutôt qu'échouer si la base est occupée
		"foreign_keys(ON)",    // cascades envoi → colis → segments
		"synchronous(NORMAL)", // sûr en WAL, bien plus rapide que FULL
	} {
		q.Add("_pragma", p)
	}
	q.Set("_txlock", "immediate") // éviter les erreurs « database is locked » en milieu de transaction
	dsn := "file:" + path + "?" + q.Encode()

	conn, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	if path == ":memory:" {
		// Chaque connexion aurait sa propre base en mémoire.
		conn.SetMaxOpenConns(1)
	}
	if err := conn.PingContext(ctx); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("ouverture de la base : %w", err)
	}
	if err := migrate(ctx, conn); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return &Store{DB: conn, Queries: db.New(conn)}, nil
}

// Close ferme la base.
func (s *Store) Close() error { return s.DB.Close() }

// Tx exécute fn dans une transaction, annulée si fn renvoie une erreur.
func (s *Store) Tx(ctx context.Context, fn func(q *db.Queries) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(s.WithTx(tx)); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// migrate applique, dans l'ordre et chacune dans sa transaction, les migrations pas encore appliquées.
// Les fichiers s'appellent NNNN_description.sql ; NNNN est le numéro de version.
func migrate(ctx context.Context, conn *sql.DB) error {
	if _, err := conn.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS schema_migrations (
		version    INTEGER PRIMARY KEY,
		applied_at INTEGER NOT NULL
	)`); err != nil {
		return fmt.Errorf("migrations : %w", err)
	}

	var current int
	if err := conn.QueryRowContext(ctx, `SELECT COALESCE(MAX(version), 0) FROM schema_migrations`).Scan(&current); err != nil {
		return fmt.Errorf("migrations : %w", err)
	}

	names, err := fs.Glob(migrations, "migrations/*.sql")
	if err != nil {
		return err
	}
	sort.Strings(names)

	for _, name := range names {
		version, err := strconv.Atoi(strings.SplitN(filepath.Base(name), "_", 2)[0])
		if err != nil {
			return fmt.Errorf("migration %s : nom invalide", name)
		}
		if version <= current {
			continue
		}
		body, err := migrations.ReadFile(name)
		if err != nil {
			return err
		}
		if err := applyMigration(ctx, conn, version, string(body)); err != nil {
			return fmt.Errorf("migration %s : %w", name, err)
		}
	}
	return nil
}

func applyMigration(ctx context.Context, conn *sql.DB, version int, body string) error {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, body); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
		version, time.Now().Unix()); err != nil {
		return err
	}
	return tx.Commit()
}

// LoadJSON lit un réglage JSON dans v ; renvoie false s'il n'existe pas encore.
func (s *Store) LoadJSON(ctx context.Context, key string, v any) (bool, error) {
	raw, err := s.GetSetting(ctx, key)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, err
	}
	if err := json.Unmarshal([]byte(raw), v); err != nil {
		return false, fmt.Errorf("réglage %s illisible : %w", key, err)
	}
	return true, nil
}

// SaveJSON enregistre un réglage JSON.
func (s *Store) SaveJSON(ctx context.Context, key string, v any) error {
	raw, err := json.Marshal(v)
	if err != nil {
		return err
	}
	return s.SetSetting(ctx, db.SetSettingParams{Key: key, Value: string(raw), UpdatedAt: time.Now().Unix()})
}
