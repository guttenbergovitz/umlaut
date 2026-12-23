package identity

import (
	"context"
	"errors"
	"fmt"
	"time"
	"unicode/utf8"

	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

// ownAccount re-reads the caller's own account. The caller needs no extra right for it, but the
// account must still exist and be active.
func (s *Service) ownAccount(ctx context.Context, actor User) (User, error) {
	if actor.bridge {
		return User{}, ErrForbidden
	}
	fresh, err := s.repo.GetUser(ctx, actor.ID)
	if err != nil || fresh.Status != StatusActive {
		return User{}, ErrUnauthenticated
	}
	return fresh, nil
}

// ChangeOwnPassword sets a new password for the caller. The current password must be given and
// correct. The account's tokens and sessions end, so the caller signs in again.
func (s *Service) ChangeOwnPassword(ctx context.Context, actor User, current, next string) error {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return err
	}
	ok, err := password.Verify(current, fresh.PasswordHash)
	if err != nil {
		return fmt.Errorf("verify password: %w", err)
	}
	if !ok {
		return ErrInvalidCredentials
	}
	if utf8.RuneCountInString(next) < MinPasswordLength {
		return ErrWeakPassword
	}
	hash, err := password.HashWith(next, s.cost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	fresh.PasswordHash = hash
	if err := s.repo.UpdateUser(ctx, fresh); err != nil {
		return err
	}
	if err := s.repo.RevokeUserTokens(ctx, fresh.ID); err != nil {
		return err
	}
	if err := s.repo.DeleteUserSessions(ctx, fresh.ID); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: fresh.Login, Action: "password.change", Target: fresh.Login})
}

// OwnTokens returns the caller's tokens. Their values are never returned.
func (s *Service) OwnTokens(ctx context.Context, actor User) ([]Token, error) {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return nil, err
	}
	return s.repo.ListUserTokens(ctx, fresh.ID)
}

// RevokeOwnTokenByID ends one of the caller's tokens. A token that belongs to another account is
// reported as not found, so the caller cannot tell it exists.
func (s *Service) RevokeOwnTokenByID(ctx context.Context, actor User, id string) error {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return err
	}
	tokens, err := s.repo.ListUserTokens(ctx, fresh.ID)
	if err != nil {
		return err
	}
	for _, tk := range tokens {
		if tk.ID == id {
			if err := s.repo.RevokeToken(ctx, id); err != nil {
				return err
			}
			return s.Record(ctx, AuditEvent{Actor: fresh.Login, Action: "token.revoke", Target: id})
		}
	}
	return ErrNotFound
}

// IssueOwnToken issues a new API token for the caller. The plain value is returned once; only its
// digest is stored. The caller needs no extra right for it.
func (s *Service) IssueOwnToken(ctx context.Context, actor User) (string, error) {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return "", err
	}
	return s.IssueToken(ctx, fresh)
}

// SecondFactorState says where the caller's second factor stands.
type SecondFactorState string

const (
	SecondFactorOff     SecondFactorState = "off"
	SecondFactorPending SecondFactorState = "pending"
	SecondFactorOn      SecondFactorState = "on"
)

// OwnSecondFactor reports the caller's second factor. The caller needs no extra right for it.
func (s *Service) OwnSecondFactor(ctx context.Context, actor User) (SecondFactorState, error) {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return "", err
	}
	cred, err := s.repo.GetTOTP(ctx, fresh.ID)
	switch {
	case errors.Is(err, ErrNotFound):
		return SecondFactorOff, nil
	case err != nil:
		return "", err
	case cred.Confirmed:
		return SecondFactorOn, nil
	default:
		return SecondFactorPending, nil
	}
}

// EnrolOwnTOTP starts the caller's second factor and returns its secret, shown once.
func (s *Service) EnrolOwnTOTP(ctx context.Context, actor User) (string, error) {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return "", err
	}
	return s.EnrolTOTP(ctx, fresh)
}

// ConfirmOwnTOTP confirms the caller's pending second factor with a code and returns the recovery codes.
func (s *Service) ConfirmOwnTOTP(ctx context.Context, actor User, code string) ([]string, error) {
	fresh, err := s.ownAccount(ctx, actor)
	if err != nil {
		return nil, err
	}
	return s.ConfirmTOTP(ctx, fresh, code, time.Now())
}
