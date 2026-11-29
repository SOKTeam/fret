package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/sokteam/fret/internal/store"
)

func newService(t *testing.T) *Service {
	t.Helper()
	s, err := store.OpenMemory(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Close() })
	return New(s)
}

func TestPasswordHash(t *testing.T) {
	h, err := HashPassword("correct horse")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(h, "$argon2id$v=19$") {
		t.Fatalf("unexpected format: %s", h)
	}
	if ok, err := VerifyPassword(h, "correct horse"); !ok || err != nil {
		t.Errorf("right password refused: %v", err)
	}
	if ok, _ := VerifyPassword(h, "wrong horse"); ok {
		t.Error("wrong password accepted")
	}
	if _, err := VerifyPassword("$bcrypt$x", "x"); err == nil {
		t.Error("unreadable hash accepted")
	}
}

func TestSetupThenLogin(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	if req, _ := s.SetupRequired(ctx); !req {
		t.Fatal("first run not detected")
	}
	if _, err := s.Login(ctx, "whatever", ""); !errors.Is(err, ErrNotSetUp) {
		t.Errorf("Login before Setup = %v", err)
	}
	if _, err := s.Setup(ctx, "short", ""); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("password too short accepted: %v", err)
	}
	sess, err := s.Setup(ctx, "correct-horse", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckSession(ctx, sess.Token); err != nil {
		t.Errorf("setup session invalid: %v", err)
	}
	if _, err := s.Setup(ctx, "other-password", ""); !errors.Is(err, ErrAlreadySetUp) {
		t.Errorf("second Setup = %v", err)
	}
	if _, err := s.Login(ctx, "wrong-password", ""); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("Login with a wrong password = %v", err)
	}
	if _, err := s.Login(ctx, "correct-horse", ""); err != nil {
		t.Errorf("Login = %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	now := time.Unix(1_800_000_000, 0)
	s.now = func() time.Time { return now }

	sess, err := s.Setup(ctx, "correct-horse", "")
	if err != nil {
		t.Fatal(err)
	}

	// Young session: not extended.
	if renewed, err := s.CheckSession(ctx, sess.Token); err != nil || !renewed.IsZero() {
		t.Errorf("CheckSession = %v, %v", renewed, err)
	}
	// Past half of its lifetime: extended.
	now = now.Add(20 * 24 * time.Hour)
	if renewed, err := s.CheckSession(ctx, sess.Token); err != nil || renewed.IsZero() {
		t.Errorf("the session should have been extended: %v, %v", renewed, err)
	}
	// Expired.
	now = now.Add(31 * 24 * time.Hour)
	if _, err := s.CheckSession(ctx, sess.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("expired session accepted: %v", err)
	}
}

func TestLogoutAndPasswordChange(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	a, _ := s.Setup(ctx, "correct-horse", "")
	b, _ := s.Login(ctx, "correct-horse", "")

	if err := s.Logout(ctx, a.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckSession(ctx, a.Token); !errors.Is(err, ErrNotFound) {
		t.Error("closed session still valid")
	}

	if err := s.ChangePassword(ctx, "wrong", "new-password-1"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("ChangePassword with a wrong password = %v", err)
	}
	if err := s.ChangePassword(ctx, "correct-horse", "new-password-1"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckSession(ctx, b.Token); !errors.Is(err, ErrNotFound) {
		t.Error("changing the password must close every session")
	}
	if _, err := s.Login(ctx, "new-password-1", ""); err != nil {
		t.Errorf("Login with the new password = %v", err)
	}
}

func TestAPITokens(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	tok, secret, err := s.CreateAPIToken(ctx, "  NAS CLI  ")
	if err != nil {
		t.Fatal(err)
	}
	if tok.Name != "NAS CLI" || !strings.HasPrefix(secret, "fret_") || !strings.HasPrefix(secret, tok.Prefix) {
		t.Errorf("unexpected token: %+v / %s", tok, secret)
	}
	if err := s.CheckAPIToken(ctx, secret); err != nil {
		t.Errorf("valid token refused: %v", err)
	}
	if err := s.CheckAPIToken(ctx, "fret_unknown"); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown token = %v", err)
	}
	list, _ := s.ListAPITokens(ctx)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Errorf("ListAPITokens = %+v", list)
	}
	if err := s.DeleteAPIToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAPIToken(ctx, secret); !errors.Is(err, ErrNotFound) {
		t.Error("revoked token still valid")
	}
	if err := s.DeleteAPIToken(ctx, tok.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("double revocation = %v", err)
	}
	if _, _, err := s.CreateAPIToken(ctx, "   "); err == nil {
		t.Error("empty name accepted")
	}
}
