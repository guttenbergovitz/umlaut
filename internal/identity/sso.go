package identity

import (
	"context"
	"errors"
	"strings"
)

// ErrNotLinked refuses an external sign-in that maps to no account. Every refusal gives this one
// error, so a caller cannot learn which addresses have accounts (ADR 0047).
var ErrNotLinked = errors.New("this identity is not linked to an account")

// ErrInvalidEmail is a malformed address.
var ErrInvalidEmail = errors.New("e-mail address is not valid")

// SSOPolicy sets how an external sign-in creates accounts (ADR 0047). AutoProvision is off by default.
type SSOPolicy struct {
	AutoProvision bool
	// DefaultRole is the role of a provisioned account. It cannot be the administrator role.
	DefaultRole string
}

// NormaliseEmail returns the lower-case, trimmed address, or ErrInvalidEmail.
func NormaliseEmail(email string) (string, error) {
	e := strings.ToLower(strings.TrimSpace(email))
	at := strings.LastIndex(e, "@")
	if at <= 0 || at == len(e)-1 || strings.ContainsAny(e, " \t\r\n") {
		return "", ErrInvalidEmail
	}
	return e, nil
}

// SetEmail sets the address used to link an external identity to this account. The actor must hold
// users.manage.
func (s *Service) SetEmail(ctx context.Context, actor User, userID, email string) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	e, err := NormaliseEmail(email)
	if err != nil {
		return err
	}
	target, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	target.Email = e
	if err := s.repo.UpdateUser(ctx, target); err != nil {
		return err
	}
	// A link sent to the old address must not work.
	if err := s.repo.DeleteResetTokens(ctx, target.ID); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "user.email", Target: target.Login})
}

// SetEmailByLogin sets an account's address from the command line, which has direct access to the store
// (ADR 0047). The address is what a verified provider claim links to.
func (s *Service) SetEmailByLogin(ctx context.Context, login, email string) error {
	e, err := NormaliseEmail(email)
	if err != nil {
		return err
	}
	u, err := s.repo.GetUserByLogin(ctx, login)
	if err != nil {
		return err
	}
	u.Email = e
	if err := s.repo.UpdateUser(ctx, u); err != nil {
		return err
	}
	if err := s.repo.DeleteResetTokens(ctx, u.ID); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: "operator", Action: "user.email", Target: u.Login})
}

// SignInSSO opens a session for a verified external identity. An identity already linked signs in as its
// account. Otherwise a verified e-mail address links it to the account with that address, and with
// AutoProvision a new account is created in DefaultRole. A subject alone never matches an account, and
// every other case is ErrNotLinked. The provider handles second factors.
func (s *Service) SignInSSO(ctx context.Context, p SSOPolicy, issuer, subject, email string, verified bool) (Started, error) {
	u, err := s.repo.UserByIdentity(ctx, issuer, subject)
	switch {
	case err == nil:
	case errors.Is(err, ErrNotFound):
		if u, err = s.linkOrProvision(ctx, p, issuer, subject, email, verified); err != nil {
			return Started{}, err
		}
	default:
		return Started{}, err
	}
	if u.Status != StatusActive {
		return Started{}, ErrNotLinked
	}
	return s.openSession(ctx, u, AuditEvent{
		Actor: u.Login, Action: "sso.session.start", Target: issuer, Detail: "role=" + u.Role,
	})
}

func (s *Service) linkOrProvision(ctx context.Context, p SSOPolicy, issuer, subject, email string, verified bool) (User, error) {
	if !verified {
		return User{}, ErrNotLinked
	}
	e, err := NormaliseEmail(email)
	if err != nil {
		return User{}, ErrNotLinked
	}
	u, err := s.repo.UserByEmail(ctx, e)
	switch {
	case err == nil:
	case errors.Is(err, ErrNotFound):
		if !p.AutoProvision {
			return User{}, ErrNotLinked
		}
		if u, err = s.provision(ctx, p, e); err != nil {
			return User{}, err
		}
	default:
		return User{}, err
	}
	if err := s.repo.LinkIdentity(ctx, Link{Issuer: issuer, Subject: subject, UserID: u.ID}); err != nil {
		if errors.Is(err, ErrIdentityLinked) {
			return User{}, ErrNotLinked
		}
		return User{}, err
	}
	if err := s.Record(ctx, AuditEvent{Actor: u.Login, Action: "sso.linked", Target: issuer, Detail: "role=" + u.Role}); err != nil {
		return User{}, err
	}
	return u, nil
}

// provision creates an account for a new external identity. Its password is random and never shown,
// so the account signs in only through the provider or a password reset by an administrator.
func (s *Service) provision(ctx context.Context, p SSOPolicy, email string) (User, error) {
	if p.DefaultRole == "" || p.DefaultRole == "admin" {
		return User{}, ErrNotLinked
	}
	pw, err := randomToken()
	if err != nil {
		return User{}, err
	}
	u, err := s.create(ctx, email, pw, p.DefaultRole)
	if errors.Is(err, ErrLoginTaken) {
		return User{}, ErrNotLinked
	}
	if err != nil {
		return User{}, err
	}
	u.Email = email
	if err := s.repo.UpdateUser(ctx, u); err != nil {
		return User{}, err
	}
	if err := s.Record(ctx, AuditEvent{Actor: "sso", Action: "sso.provisioned", Target: email, Detail: "role=" + u.Role}); err != nil {
		return User{}, err
	}
	return u, nil
}
