package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// sessionSchema holds signed-in browser sessions.
const sessionSchema = `CREATE TABLE IF NOT EXISTS sessions (
	hash       TEXT PRIMARY KEY,
	user_id    TEXT NOT NULL,
	csrf       TEXT NOT NULL,
	expires_at TEXT NOT NULL
)`

func (s *identityStore) CreateSession(ctx context.Context, sess identity.Session) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO sessions (hash, user_id, csrf, expires_at) VALUES (?, ?, ?, ?)`,
		sess.Hash, sess.UserID, sess.CSRF, sess.ExpiresAt.Format(time.RFC3339Nano))
	if err != nil {
		return fmt.Errorf("create session: %w", err)
	}
	return nil
}

func (s *identityStore) SessionByHash(ctx context.Context, hash string, now time.Time) (identity.Session, error) {
	var sess identity.Session
	var expires string
	err := s.db.QueryRowContext(ctx,
		`SELECT user_id, csrf, expires_at FROM sessions WHERE hash = ?`, hash).Scan(&sess.UserID, &sess.CSRF, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Session{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Session{}, fmt.Errorf("session: %w", err)
	}
	t, err := time.Parse(time.RFC3339Nano, expires)
	if err != nil {
		return identity.Session{}, fmt.Errorf("session time: %w", err)
	}
	sess.Hash = hash
	sess.ExpiresAt = t
	if t.Before(now) {
		return identity.Session{}, identity.ErrNotFound
	}
	return sess, nil
}

func (s *identityStore) DeleteSession(ctx context.Context, hash string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE hash = ?`, hash); err != nil {
		return fmt.Errorf("delete session: %w", err)
	}
	return nil
}

func (s *identityStore) DeleteUserSessions(ctx context.Context, userID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM sessions WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("delete user sessions: %w", err)
	}
	return nil
}
