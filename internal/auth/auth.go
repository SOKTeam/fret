// Package auth manages Fret's single password, browser sessions and API tokens.
// Tokens are never stored in clear: the database only holds their SHA-256 hash.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/sokteam/fret/internal/store"
	"github.com/sokteam/fret/internal/store/db"
)

const (
	passwordKey     = "auth.password_hash"
	MinPasswordLen  = 8
	SessionLifetime = 30 * 24 * time.Hour
	tokenPrefix     = "fret_"
)

var (
	ErrAlreadySetUp   = errors.New("the password is already set")
	ErrNotSetUp       = errors.New("no password set")
	ErrWeakPassword   = errors.New("the password must be at least 8 characters long")
	ErrBadCredentials = errors.New("wrong password")
	ErrNotFound       = errors.New("not found")
)

// Service groups the authentication operations.
type Service struct {
	store *store.Store
	now   func() time.Time
}

// New creates the service.
func New(s *store.Store) *Service {
	return &Service{store: s, now: time.Now}
}

// SetupRequired reports whether no password has been set yet (first run).
func (s *Service) SetupRequired(ctx context.Context) (bool, error) {
	_, err := s.passwordHash(ctx)
	if errors.Is(err, ErrNotSetUp) {
		return true, nil
	}
	return false, err
}

// Setup sets the password on first run and opens a session.
func (s *Service) Setup(ctx context.Context, password, userAgent string) (Session, error) {
	if err := checkPassword(password); err != nil {
		return Session{}, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return Session{}, err
	}
	err = s.store.Tx(ctx, func(q *db.Queries) error {
		// Checked inside the transaction: two setup wizards open at once cannot both succeed.
		if _, err := q.GetSetting(ctx, passwordKey); err == nil {
			return ErrAlreadySetUp
		} else if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return s.setPasswordHash(ctx, q, hash)
	})
	if err != nil {
		return Session{}, err
	}
	return s.newSession(ctx, userAgent)
}

// Login checks the password and opens a session.
func (s *Service) Login(ctx context.Context, password, userAgent string) (Session, error) {
	hash, err := s.passwordHash(ctx)
	if err != nil {
		return Session{}, err
	}
	ok, err := VerifyPassword(hash, password)
	if err != nil {
		return Session{}, err
	}
	if !ok {
		return Session{}, ErrBadCredentials
	}
	return s.newSession(ctx, userAgent)
}

// ChangePassword replaces the password and closes every open session.
func (s *Service) ChangePassword(ctx context.Context, current, next string) error {
	hash, err := s.passwordHash(ctx)
	if err != nil {
		return err
	}
	if ok, err := VerifyPassword(hash, current); err != nil {
		return err
	} else if !ok {
		return ErrBadCredentials
	}
	if err := checkPassword(next); err != nil {
		return err
	}
	newHash, err := HashPassword(next)
	if err != nil {
		return err
	}
	return s.store.Tx(ctx, func(q *db.Queries) error {
		if err := s.setPasswordHash(ctx, q, newHash); err != nil {
			return err
		}
		return q.DeleteAllSessions(ctx)
	})
}

// Session is a browser session. Token is only known at creation.
type Session struct {
	Token     string
	ExpiresAt time.Time
}

func (s *Service) newSession(ctx context.Context, userAgent string) (Session, error) {
	token, hash, err := newToken("")
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	expires := now.Add(SessionLifetime)
	if utf8.RuneCountInString(userAgent) > 200 {
		userAgent = string([]rune(userAgent)[:200])
	}
	err = s.store.CreateSession(ctx, db.CreateSessionParams{
		TokenHash: hash, CreatedAt: now.Unix(), ExpiresAt: expires.Unix(), UserAgent: userAgent,
	})
	if err != nil {
		return Session{}, err
	}
	return Session{Token: token, ExpiresAt: expires}, nil
}

// CheckSession validates a session token. A session used in the second half of its lifetime is extended;
// the new expiry is then returned (zero otherwise) so the caller can renew the cookie.
func (s *Service) CheckSession(ctx context.Context, token string) (renewed time.Time, err error) {
	if token == "" {
		return time.Time{}, ErrNotFound
	}
	hash := hashToken(token)
	now := s.now()
	sess, err := s.store.GetSession(ctx, db.GetSessionParams{TokenHash: hash, ExpiresAt: now.Unix()})
	if errors.Is(err, sql.ErrNoRows) {
		return time.Time{}, ErrNotFound
	}
	if err != nil {
		return time.Time{}, err
	}
	if time.Unix(sess.ExpiresAt, 0).Sub(now) < SessionLifetime/2 {
		renewed = now.Add(SessionLifetime)
		if err := s.store.ExtendSession(ctx, db.ExtendSessionParams{ExpiresAt: renewed.Unix(), TokenHash: hash}); err != nil {
			return time.Time{}, err
		}
	}
	return renewed, nil
}

// Logout closes a session.
func (s *Service) Logout(ctx context.Context, token string) error {
	return s.store.DeleteSession(ctx, hashToken(token))
}

// PurgeExpired deletes expired sessions.
func (s *Service) PurgeExpired(ctx context.Context) error {
	return s.store.DeleteExpiredSessions(ctx, s.now().Unix())
}

// APIToken describes an API token, without its secret value.
type APIToken struct {
	ID         int64      `json:"id"`
	Name       string     `json:"name"`
	Prefix     string     `json:"prefix"`
	CreatedAt  time.Time  `json:"createdAt"`
	LastUsedAt *time.Time `json:"lastUsedAt"`
}

func toAPIToken(id int64, name, prefix string, created, lastUsed int64) APIToken {
	t := APIToken{ID: id, Name: name, Prefix: prefix, CreatedAt: time.Unix(created, 0).UTC()}
	if lastUsed > 0 {
		lu := time.Unix(lastUsed, 0).UTC()
		t.LastUsedAt = &lu
	}
	return t
}

// CreateAPIToken creates a token and returns its clear value, which will never be shown again.
func (s *Service) CreateAPIToken(ctx context.Context, name string) (APIToken, string, error) {
	name = strings.TrimSpace(name)
	if name == "" || utf8.RuneCountInString(name) > 60 {
		return APIToken{}, "", errors.New("the token name must be 1 to 60 characters long")
	}
	token, hash, err := newToken(tokenPrefix)
	if err != nil {
		return APIToken{}, "", err
	}
	row, err := s.store.CreateAPIToken(ctx, db.CreateAPITokenParams{
		Name: name, TokenHash: hash, Prefix: token[:len(tokenPrefix)+6], CreatedAt: s.now().Unix(),
	})
	if err != nil {
		return APIToken{}, "", err
	}
	return toAPIToken(row.ID, row.Name, row.Prefix, row.CreatedAt, row.LastUsedAt), token, nil
}

// CheckAPIToken validates an API token and records its last use.
func (s *Service) CheckAPIToken(ctx context.Context, token string) error {
	if !strings.HasPrefix(token, tokenPrefix) {
		return ErrNotFound
	}
	row, err := s.store.GetAPITokenByHash(ctx, hashToken(token))
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	now := s.now().Unix()
	if now-row.LastUsedAt >= 60 { // avoid one write per request
		return s.store.TouchAPIToken(ctx, db.TouchAPITokenParams{LastUsedAt: now, ID: row.ID})
	}
	return nil
}

// ListAPITokens lists the API tokens.
func (s *Service) ListAPITokens(ctx context.Context) ([]APIToken, error) {
	rows, err := s.store.ListAPITokens(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]APIToken, 0, len(rows))
	for _, r := range rows {
		out = append(out, toAPIToken(r.ID, r.Name, r.Prefix, r.CreatedAt, r.LastUsedAt))
	}
	return out, nil
}

// DeleteAPIToken revokes a token.
func (s *Service) DeleteAPIToken(ctx context.Context, id int64) error {
	n, err := s.store.DeleteAPIToken(ctx, id)
	if err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) passwordHash(ctx context.Context) (string, error) {
	raw, err := s.store.GetSetting(ctx, passwordKey)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotSetUp
	}
	if err != nil {
		return "", err
	}
	var hash string
	if err := json.Unmarshal([]byte(raw), &hash); err != nil {
		return "", err
	}
	return hash, nil
}

func (s *Service) setPasswordHash(ctx context.Context, q *db.Queries, hash string) error {
	raw, err := json.Marshal(hash)
	if err != nil {
		return err
	}
	return q.SetSetting(ctx, db.SetSettingParams{Key: passwordKey, Value: string(raw), UpdatedAt: s.now().Unix()})
}

func checkPassword(p string) error {
	if utf8.RuneCountInString(p) < MinPasswordLen {
		return ErrWeakPassword
	}
	return nil
}

// newToken generates 32 random bytes encoded as URL-safe base64, with a prefix, and their hash.
func newToken(prefix string) (token string, hash []byte, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", nil, err
	}
	token = prefix + base64.RawURLEncoding.EncodeToString(b)
	return token, hashToken(token), nil
}

func hashToken(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}
