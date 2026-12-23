package identity

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"fmt"
	"time"
)

// SessionTTL is how long a browser session lasts from sign-in.
const SessionTTL = 12 * time.Hour

// Started is a new session. The token goes in the cookie, the CSRF token in the response body.
type Started struct {
	Token string
	CSRF  string
	User  User
}

func randomToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// StartSession checks a login and password and, when the account has a second factor, the code
// (a TOTP code or a recovery code). It then opens a session for the account. A missing code for an
// account with a second factor is ErrSecondFactorRequired; a wrong one is ErrInvalidCode.
func (s *Service) StartSession(ctx context.Context, login, pw, code string) (Started, error) {
	u, err := s.SignIn(ctx, login, pw)
	if err != nil {
		return Started{}, err
	}
	if err = s.CheckSecondFactor(ctx, u, code); err != nil {
		return Started{}, err
	}
	return s.openSession(ctx, u, AuditEvent{Actor: u.Login, Action: "session.start", Target: u.Login})
}

// openSession stores a new session for u and records ev. The caller has checked the account.
func (s *Service) openSession(ctx context.Context, u User, ev AuditEvent) (Started, error) {
	token, err := randomToken()
	if err != nil {
		return Started{}, err
	}
	csrf, err := randomToken()
	if err != nil {
		return Started{}, err
	}
	sess := Session{Hash: digest(token), UserID: u.ID, CSRF: csrf, ExpiresAt: time.Now().UTC().Add(SessionTTL)}
	if err := s.repo.CreateSession(ctx, sess); err != nil {
		return Started{}, err
	}
	if err := s.Record(ctx, ev); err != nil {
		return Started{}, err
	}
	return Started{Token: token, CSRF: csrf, User: u}, nil
}

// SessionUser returns the account behind a session. An expired or ended session, or one of
// a disabled account, is ErrUnauthenticated.
func (s *Service) SessionUser(ctx context.Context, token string) (User, error) {
	sess, err := s.repo.SessionByHash(ctx, digest(token), time.Now().UTC())
	if err != nil {
		return User{}, ErrUnauthenticated
	}
	u, err := s.repo.GetUser(ctx, sess.UserID)
	if err != nil || u.Status != StatusActive {
		return User{}, ErrUnauthenticated
	}
	return u, nil
}

// SessionCSRF returns the CSRF token of a live session.
func (s *Service) SessionCSRF(ctx context.Context, token string) (string, error) {
	if _, err := s.SessionUser(ctx, token); err != nil {
		return "", err
	}
	sess, err := s.repo.SessionByHash(ctx, digest(token), time.Now().UTC())
	if err != nil {
		return "", ErrUnauthenticated
	}
	return sess.CSRF, nil
}

// VerifyCSRF checks a write made with a session cookie. A missing or wrong token is
// ErrForbidden; a dead session is ErrUnauthenticated.
func (s *Service) VerifyCSRF(ctx context.Context, token, csrf string) error {
	want, err := s.SessionCSRF(ctx, token)
	if err != nil {
		return err
	}
	if csrf == "" || subtle.ConstantTimeCompare([]byte(want), []byte(csrf)) != 1 {
		return ErrForbidden
	}
	return nil
}

// EndSession ends a session. The audit event names the account when it still exists.
func (s *Service) EndSession(ctx context.Context, token string) error {
	if u, err := s.SessionUser(ctx, token); err == nil {
		if err := s.Record(ctx, AuditEvent{Actor: u.Login, Action: "session.end", Target: u.Login}); err != nil {
			return err
		}
	}
	return s.repo.DeleteSession(ctx, digest(token))
}
