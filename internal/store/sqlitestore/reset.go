package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// resetSchema holds password reset tokens, one per account.
const resetSchema = `CREATE TABLE IF NOT EXISTS reset_tokens (
	user_id    TEXT PRIMARY KEY,
	hash       TEXT NOT NULL,
	expires_at INTEGER NOT NULL
)`

func (s *identityStore) PutResetToken(ctx context.Context, t identity.ResetToken) error {
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO reset_tokens (user_id, hash, expires_at) VALUES (?, ?, ?)
		 ON CONFLICT(user_id) DO UPDATE SET hash = excluded.hash, expires_at = excluded.expires_at`,
		t.UserID, t.Hash, t.ExpiresAt.Unix())
	if err != nil {
		return fmt.Errorf("put reset token: %w", err)
	}
	return nil
}

func (s *identityStore) TakeResetToken(ctx context.Context, hash string, now time.Time) (identity.ResetToken, error) {
	var user string
	var expires int64
	err := s.db.QueryRowContext(ctx,
		`DELETE FROM reset_tokens WHERE hash = ? AND expires_at > ? RETURNING user_id, expires_at`,
		hash, now.Unix()).Scan(&user, &expires)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.ResetToken{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.ResetToken{}, fmt.Errorf("take reset token: %w", err)
	}
	return identity.ResetToken{Hash: hash, UserID: user, ExpiresAt: time.Unix(expires, 0).UTC()}, nil
}

func (s *identityStore) DeleteResetTokens(ctx context.Context, userID string) error {
	if _, err := s.db.ExecContext(ctx, `DELETE FROM reset_tokens WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("delete reset tokens: %w", err)
	}
	return nil
}
