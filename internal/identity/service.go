package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"unicode/utf8"

	"github.com/guttenbergovitz/umlaut/internal/identity/password"
)

var (
	ErrAlreadyBootstrapped = errors.New("the first administrator already exists")
	ErrInvalidCredentials  = errors.New("invalid login or password")
	ErrUnauthenticated     = errors.New("missing, unknown or revoked credentials")
	ErrForbidden           = errors.New("permission denied")
	ErrLastAdmin           = errors.New("the last active administrator cannot be disabled or demoted")
	ErrUnknownRole         = errors.New("unknown role")
	ErrWeakPassword        = errors.New("password is too short")
)

// MinPasswordLength is the shortest accepted password, counted in characters.
const MinPasswordLength = 12

// Service applies the access rules of ADR 0012. Every check happens here, so REST,
// GraphQL and the admin UI cannot disagree.
type Service struct {
	repo Repository

	dummyOnce sync.Once
	dummy     string
}

// NewService returns a service over the given repository.
func NewService(repo Repository) *Service {
	return &Service{repo: repo}
}

// Bootstrap creates the first administrator. It works only while no user exists.
func (s *Service) Bootstrap(ctx context.Context, login, pw string) (User, error) {
	users, err := s.repo.ListUsers(ctx)
	if err != nil {
		return User{}, err
	}
	if len(users) > 0 {
		return User{}, ErrAlreadyBootstrapped
	}
	return s.create(ctx, login, pw, "admin")
}

// CreateUser adds a user. The actor must hold users.manage, checked against the stored row.
func (s *Service) CreateUser(ctx context.Context, actor User, login, pw, role string) (User, error) {
	if err := s.authorise(ctx, actor, PermUsersManage); err != nil {
		return User{}, err
	}
	return s.create(ctx, login, pw, role)
}

func (s *Service) create(ctx context.Context, login, pw, role string) (User, error) {
	if !knownRole(role) {
		return User{}, ErrUnknownRole
	}
	if utf8.RuneCountInString(pw) < MinPasswordLength {
		return User{}, ErrWeakPassword
	}
	hash, err := password.Hash(pw)
	if err != nil {
		return User{}, fmt.Errorf("hash password: %w", err)
	}
	return s.repo.CreateUser(ctx, User{
		Login: login, DisplayName: login, PasswordHash: hash, Role: role, Status: StatusActive,
	})
}

// SignIn checks a login and password. Every failure gives the same error, so a caller
// cannot learn which logins exist or which accounts are disabled.
func (s *Service) SignIn(ctx context.Context, login, pw string) (User, error) {
	u, err := s.repo.GetUserByLogin(ctx, login)
	if errors.Is(err, ErrNotFound) {
		// Spend the same time as a real check, so timing does not reveal the login.
		_, _ = password.Verify(pw, s.dummyHash())
		return User{}, ErrInvalidCredentials
	}
	if err != nil {
		return User{}, err
	}
	ok, err := password.Verify(pw, u.PasswordHash)
	if err != nil || !ok || u.Status != StatusActive {
		return User{}, ErrInvalidCredentials
	}
	return u, nil
}

func (s *Service) dummyHash() string {
	s.dummyOnce.Do(func() {
		s.dummy, _ = password.Hash("not-a-real-password")
	})
	return s.dummy
}

// SetStatus enables or disables a user. The actor must hold users.manage.
func (s *Service) SetStatus(ctx context.Context, actor User, userID string, status Status) error {
	if err := s.authorise(ctx, actor, PermUsersManage); err != nil {
		return err
	}
	target, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if status != StatusActive && s.isLastActiveAdmin(ctx, target) {
		return ErrLastAdmin
	}
	target.Status = status
	return s.repo.UpdateUser(ctx, target)
}

// SetRole changes a user's role. The actor must hold users.manage.
func (s *Service) SetRole(ctx context.Context, actor User, userID, role string) error {
	if err := s.authorise(ctx, actor, PermUsersManage); err != nil {
		return err
	}
	if !knownRole(role) {
		return ErrUnknownRole
	}
	target, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if role != "admin" && s.isLastActiveAdmin(ctx, target) {
		return ErrLastAdmin
	}
	target.Role = role
	return s.repo.UpdateUser(ctx, target)
}

func (s *Service) isLastActiveAdmin(ctx context.Context, u User) bool {
	if u.Role != "admin" || u.Status != StatusActive {
		return false
	}
	users, err := s.repo.ListUsers(ctx)
	if err != nil {
		return true // fail closed: refuse rather than risk locking out every administrator
	}
	admins := 0
	for _, x := range users {
		if x.Role == "admin" && x.Status == StatusActive {
			admins++
		}
	}
	return admins <= 1
}

// IssueToken creates a personal API token for an active user. The plain secret is
// returned once; only its SHA-256 digest is stored.
func (s *Service) IssueToken(ctx context.Context, u User) (string, error) {
	fresh, err := s.repo.GetUser(ctx, u.ID)
	if err != nil || fresh.Status != StatusActive {
		return "", ErrUnauthenticated
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("token: %w", err)
	}
	plain := base64.RawURLEncoding.EncodeToString(b)
	if _, err := s.repo.CreateToken(ctx, Token{UserID: fresh.ID, Hash: digest(plain)}); err != nil {
		return "", err
	}
	return plain, nil
}

// Authenticate returns the user behind a token. Revoked tokens and disabled users fail.
func (s *Service) Authenticate(ctx context.Context, plain string) (User, error) {
	tok, err := s.repo.TokenByHash(ctx, digest(plain))
	if err != nil || tok.RevokedAt != nil {
		return User{}, ErrUnauthenticated
	}
	u, err := s.repo.GetUser(ctx, tok.UserID)
	if err != nil || u.Status != StatusActive {
		return User{}, ErrUnauthenticated
	}
	return u, nil
}

// RevokeOwnToken revokes the token the caller presents.
func (s *Service) RevokeOwnToken(ctx context.Context, plain string) error {
	tok, err := s.repo.TokenByHash(ctx, digest(plain))
	if err != nil {
		return ErrUnauthenticated
	}
	return s.repo.RevokeToken(ctx, tok.ID)
}

// authorise re-reads the actor from storage, so a user disabled a moment ago loses the right.
func (s *Service) authorise(ctx context.Context, actor User, p Permission) error {
	fresh, err := s.repo.GetUser(ctx, actor.ID)
	if err != nil {
		return ErrForbidden
	}
	if !Can(fresh, p) {
		return ErrForbidden
	}
	return nil
}

func digest(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
