package auth

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/laidwin/fret/internal/store"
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
		t.Fatalf("format inattendu : %s", h)
	}
	if ok, err := VerifyPassword(h, "correct horse"); !ok || err != nil {
		t.Errorf("bon mot de passe refusé : %v", err)
	}
	if ok, _ := VerifyPassword(h, "wrong horse"); ok {
		t.Error("mauvais mot de passe accepté")
	}
	if _, err := VerifyPassword("$bcrypt$x", "x"); err == nil {
		t.Error("hash illisible accepté")
	}
}

func TestSetupThenLogin(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	if req, _ := s.SetupRequired(ctx); !req {
		t.Fatal("premier lancement non détecté")
	}
	if _, err := s.Login(ctx, "peu importe", ""); !errors.Is(err, ErrNotSetUp) {
		t.Errorf("Login avant Setup = %v", err)
	}
	if _, err := s.Setup(ctx, "court", ""); !errors.Is(err, ErrWeakPassword) {
		t.Errorf("mot de passe trop court accepté : %v", err)
	}
	sess, err := s.Setup(ctx, "mot-de-passe", "test")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckSession(ctx, sess.Token); err != nil {
		t.Errorf("session de l'assistant invalide : %v", err)
	}
	if _, err := s.Setup(ctx, "autre-mot-de-passe", ""); !errors.Is(err, ErrAlreadySetUp) {
		t.Errorf("second Setup = %v", err)
	}
	if _, err := s.Login(ctx, "faux-mot-de-passe", ""); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("Login avec un faux mot de passe = %v", err)
	}
	if _, err := s.Login(ctx, "mot-de-passe", ""); err != nil {
		t.Errorf("Login = %v", err)
	}
}

func TestSessionLifecycle(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	now := time.Unix(1_800_000_000, 0)
	s.now = func() time.Time { return now }

	sess, err := s.Setup(ctx, "mot-de-passe", "")
	if err != nil {
		t.Fatal(err)
	}

	// Jeune session : pas de prolongation.
	if renewed, err := s.CheckSession(ctx, sess.Token); err != nil || !renewed.IsZero() {
		t.Errorf("CheckSession = %v, %v", renewed, err)
	}
	// Au-delà de la moitié de sa vie : prolongée.
	now = now.Add(20 * 24 * time.Hour)
	if renewed, err := s.CheckSession(ctx, sess.Token); err != nil || renewed.IsZero() {
		t.Errorf("la session aurait dû être prolongée : %v, %v", renewed, err)
	}
	// Expirée.
	now = now.Add(31 * 24 * time.Hour)
	if _, err := s.CheckSession(ctx, sess.Token); !errors.Is(err, ErrNotFound) {
		t.Errorf("session expirée acceptée : %v", err)
	}
}

func TestLogoutAndPasswordChange(t *testing.T) {
	ctx := context.Background()
	s := newService(t)
	a, _ := s.Setup(ctx, "mot-de-passe", "")
	b, _ := s.Login(ctx, "mot-de-passe", "")

	if err := s.Logout(ctx, a.Token); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckSession(ctx, a.Token); !errors.Is(err, ErrNotFound) {
		t.Error("session fermée encore valide")
	}

	if err := s.ChangePassword(ctx, "faux", "nouveau-mot-de-passe"); !errors.Is(err, ErrBadCredentials) {
		t.Errorf("ChangePassword avec un faux mot de passe = %v", err)
	}
	if err := s.ChangePassword(ctx, "mot-de-passe", "nouveau-mot-de-passe"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CheckSession(ctx, b.Token); !errors.Is(err, ErrNotFound) {
		t.Error("le changement de mot de passe doit fermer toutes les sessions")
	}
	if _, err := s.Login(ctx, "nouveau-mot-de-passe", ""); err != nil {
		t.Errorf("Login avec le nouveau mot de passe = %v", err)
	}
}

func TestAPITokens(t *testing.T) {
	ctx := context.Background()
	s := newService(t)

	tok, secret, err := s.CreateAPIToken(ctx, "  CLI du NAS  ")
	if err != nil {
		t.Fatal(err)
	}
	if tok.Name != "CLI du NAS" || !strings.HasPrefix(secret, "fret_") || !strings.HasPrefix(secret, tok.Prefix) {
		t.Errorf("jeton inattendu : %+v / %s", tok, secret)
	}
	if err := s.CheckAPIToken(ctx, secret); err != nil {
		t.Errorf("jeton valide refusé : %v", err)
	}
	if err := s.CheckAPIToken(ctx, "fret_inconnu"); !errors.Is(err, ErrNotFound) {
		t.Errorf("jeton inconnu = %v", err)
	}
	list, _ := s.ListAPITokens(ctx)
	if len(list) != 1 || list[0].LastUsedAt == nil {
		t.Errorf("ListAPITokens = %+v", list)
	}
	if err := s.DeleteAPIToken(ctx, tok.ID); err != nil {
		t.Fatal(err)
	}
	if err := s.CheckAPIToken(ctx, secret); !errors.Is(err, ErrNotFound) {
		t.Error("jeton révoqué encore valide")
	}
	if err := s.DeleteAPIToken(ctx, tok.ID); !errors.Is(err, ErrNotFound) {
		t.Errorf("double révocation = %v", err)
	}
	if _, _, err := s.CreateAPIToken(ctx, "   "); err == nil {
		t.Error("nom vide accepté")
	}
}
