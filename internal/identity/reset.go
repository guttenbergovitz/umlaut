package identity

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

// ResetTTL is how long a reset link works (ADR 0048).
const ResetTTL = 30 * time.Minute

// ResetGrant is a link to send: the account and the secret, which is not stored.
type ResetGrant struct {
	User  User
	Token string
}

// RequestReset makes a token for every account the text names, by login or e-mail address, that
// can be reset: active, with an address and with a password. An account that signs in only through
// a provider has no password and gets none. The caller must answer the same whatever comes back.
func (s *Service) RequestReset(ctx context.Context, who string) ([]ResetGrant, error) {
	who = strings.TrimSpace(who)
	if who == "" {
		return nil, nil
	}
	users, err := s.repo.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	var grants []ResetGrant
	for _, u := range users {
		if !strings.EqualFold(u.Login, who) && !strings.EqualFold(u.Email, who) {
			continue
		}
		if u.Status != StatusActive || u.Email == "" || u.PasswordHash == "" {
			continue
		}
		token, err := randomToken()
		if err != nil {
			return nil, err
		}
		if err := s.repo.PutResetToken(ctx, ResetToken{Hash: digest(token), UserID: u.ID, ExpiresAt: time.Now().UTC().Add(ResetTTL)}); err != nil {
			return nil, err
		}
		if err := s.Record(ctx, AuditEvent{Actor: "anonymous", Action: "password.reset_requested", Target: u.Login}); err != nil {
			return nil, err
		}
		grants = append(grants, ResetGrant{User: u, Token: token})
	}
	return grants, nil
}

// CompleteReset sets a new password with a reset token, which then stops working, and ends the
// account's sessions and tokens. A used, expired or unknown token is ErrNotFound. A second factor
// stays on.
func (s *Service) CompleteReset(ctx context.Context, token, pw string) error {
	// Checked first, so a password that is too short does not spend the link.
	if utf8.RuneCountInString(pw) < MinPasswordLength {
		return ErrWeakPassword
	}
	t, err := s.repo.TakeResetToken(ctx, digest(token), time.Now().UTC())
	if err != nil {
		return err
	}
	u, err := s.repo.GetUser(ctx, t.UserID)
	if errors.Is(err, ErrNotFound) || (err == nil && u.Status != StatusActive) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	hash, err := password.HashWith(pw, s.cost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	if err := s.replacePassword(ctx, u, hash); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: u.Login, Action: "password.reset", Target: u.Login})
}

// replacePassword stores a new hash and ends everything the old password gave: tokens, sessions
// and an unused reset link.
func (s *Service) replacePassword(ctx context.Context, u User, hash string) error {
	u.PasswordHash = hash
	if err := s.repo.UpdateUser(ctx, u); err != nil {
		return err
	}
	if err := s.repo.RevokeUserTokens(ctx, u.ID); err != nil {
		return err
	}
	if err := s.repo.DeleteUserSessions(ctx, u.ID); err != nil {
		return err
	}
	return s.repo.DeleteResetTokens(ctx, u.ID)
}
