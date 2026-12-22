package sqlitestore

import (
	"context"
	"database/sql"
	"errors"
	"fmt"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// totpSchema holds each user's second factor: the sealed secret, whether it is confirmed, and the last
// time step a code was accepted for (ADR 0048).
const totpSchema = `CREATE TABLE IF NOT EXISTS user_totp (
	user_id   TEXT PRIMARY KEY REFERENCES users(id),
	sealed    TEXT NOT NULL,
	confirmed INTEGER NOT NULL DEFAULT 0,
	last_step INTEGER NOT NULL DEFAULT 0
)`

// recoverySchema holds recovery codes as digests. A code is used once.
const recoverySchema = `CREATE TABLE IF NOT EXISTS recovery_codes (
	user_id TEXT NOT NULL REFERENCES users(id),
	hash    TEXT NOT NULL,
	used    INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (user_id, hash)
)`

func (s *identityStore) PutTOTP(ctx context.Context, userID string, c identity.TOTPCredential) error {
	var exists int
	if err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, userID).Scan(&exists); err != nil {
		return fmt.Errorf("put totp: %w", err)
	}
	if exists == 0 {
		return identity.ErrNotFound
	}
	res, err := s.db.ExecContext(ctx, `INSERT INTO user_totp (user_id, sealed, confirmed, last_step) VALUES (?, ?, 0, 0)
		ON CONFLICT(user_id) DO UPDATE SET sealed = excluded.sealed, confirmed = 0, last_step = 0
		WHERE user_totp.confirmed = 0`, userID, c.Sealed)
	if err != nil {
		return fmt.Errorf("put totp: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return identity.ErrTOTPAlreadyOn
	}
	return nil
}

func (s *identityStore) GetTOTP(ctx context.Context, userID string) (identity.TOTPCredential, error) {
	var c identity.TOTPCredential
	err := s.db.QueryRowContext(ctx, `SELECT sealed, confirmed, last_step FROM user_totp WHERE user_id = ?`, userID).
		Scan(&c.Sealed, &c.Confirmed, &c.LastStep)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.TOTPCredential{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.TOTPCredential{}, fmt.Errorf("get totp: %w", err)
	}
	return c, nil
}

func (s *identityStore) RecordTOTPUse(ctx context.Context, userID string, step int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE user_totp SET last_step = ?, confirmed = 1
		WHERE user_id = ? AND last_step < ?`, step, userID, step)
	if err != nil {
		return false, fmt.Errorf("record totp use: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 1 {
		return true, nil
	}
	if _, err := s.GetTOTP(ctx, userID); err != nil {
		return false, err
	}
	return false, nil
}

func (s *identityStore) ReplaceRecoveryCodes(ctx context.Context, userID string, digests []string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("replace recovery codes: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var exists int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE id = ?`, userID).Scan(&exists); err != nil {
		return fmt.Errorf("replace recovery codes: %w", err)
	}
	if exists == 0 {
		return identity.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM recovery_codes WHERE user_id = ?`, userID); err != nil {
		return fmt.Errorf("replace recovery codes: %w", err)
	}
	for _, d := range digests {
		if _, err := tx.ExecContext(ctx, `INSERT INTO recovery_codes (user_id, hash, used) VALUES (?, ?, 0)`, userID, d); err != nil {
			return fmt.Errorf("replace recovery codes: %w", err)
		}
	}
	return tx.Commit()
}

func (s *identityStore) UseRecoveryCode(ctx context.Context, userID, digest string) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE recovery_codes SET used = 1 WHERE user_id = ? AND hash = ? AND used = 0`,
		userID, digest)
	if err != nil {
		return false, fmt.Errorf("use recovery code: %w", err)
	}
	n, _ := res.RowsAffected()
	return n == 1, nil
}
