package store

import (
	"context"
	"database/sql"
	"errors"
	"testing"

	"github.com/laidwin/fret/internal/store/db"
)

func TestOpenMigratesAndReopens(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()

	s, err := Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetSetting(ctx, db.SetSettingParams{Key: "slots", Value: "4", UpdatedAt: 1}); err != nil {
		t.Fatal(err)
	}
	if err := s.Close(); err != nil {
		t.Fatal(err)
	}

	// Une seconde ouverture ne rejoue pas les migrations et retrouve les données.
	s, err = Open(ctx, dir)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	v, err := s.GetSetting(ctx, "slots")
	if err != nil || v != "4" {
		t.Fatalf("GetSetting = %q, %v", v, err)
	}

	var mode string
	if err := s.DB.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Errorf("journal_mode = %q, %v", mode, err)
	}
}

func TestForeignKeysCascade(t *testing.T) {
	ctx := context.Background()
	s, err := OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := s.DB.ExecContext(ctx, q, args...); err != nil {
			t.Fatal(err)
		}
	}
	exec(`INSERT INTO packages (id, name, dest_dir, created_at) VALUES (1, 'Envoi', '/downloads', 0)`)
	exec(`INSERT INTO files (id, package_id, url, created_at, updated_at) VALUES (42, 1, 'https://exemple.fr/a', 0, 0)`)
	exec(`INSERT INTO segments (file_id, idx, start, end) VALUES (42, 0, 0, 99)`)
	exec(`DELETE FROM packages WHERE id = 1`)

	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM segments`).Scan(&n); err != nil || n != 0 {
		t.Errorf("la suppression d'un envoi doit supprimer ses colis et segments (reste %d, %v)", n, err)
	}
}

func TestTxRollback(t *testing.T) {
	ctx := context.Background()
	s, err := OpenMemory(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()

	boom := errors.New("boom")
	err = s.Tx(ctx, func(q *db.Queries) error {
		if err := q.SetSetting(ctx, db.SetSettingParams{Key: "k", Value: "v", UpdatedAt: 1}); err != nil {
			return err
		}
		return boom
	})
	if !errors.Is(err, boom) {
		t.Fatalf("Tx = %v", err)
	}
	if _, err := s.GetSetting(ctx, "k"); !errors.Is(err, sql.ErrNoRows) {
		t.Errorf("la transaction aurait dû être annulée : %v", err)
	}
}
