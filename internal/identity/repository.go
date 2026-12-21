// Package identity holds user accounts, roles and API tokens (ADR 0012).
package identity

import (
	"context"
	"errors"
	"time"
)

// ErrNotFound is returned when a user or token does not exist.
var ErrNotFound = errors.New("not found")

// ErrLoginTaken is returned when a login is already used, ignoring case.
var ErrLoginTaken = errors.New("login already taken")

// Status says whether a user may sign in.
type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

// User is an account. PasswordHash is an Argon2id encoding, never the password.
type User struct {
	ID           string
	Login        string
	DisplayName  string
	PasswordHash string
	Role         string
	Status       Status
	CreatedAt    time.Time
}

// Token is a personal API token. Only the SHA-256 digest of the secret is stored.
type Token struct {
	ID        string
	UserID    string
	Hash      string
	CreatedAt time.Time
	RevokedAt *time.Time
}

// Repository stores users and tokens. Implementations must be safe for concurrent use
// and must not hand out references to their internal data. The contract is shared by
// every backend (see contracttest).
type Repository interface {
	// CreateUser stores a new user, assigns its ID and returns the stored copy.
	// It returns ErrLoginTaken if the login matches another user, ignoring case.
	CreateUser(ctx context.Context, u User) (User, error)
	// UpdateUser replaces a stored user. It returns ErrNotFound for an unknown ID.
	UpdateUser(ctx context.Context, u User) error
	// GetUser returns one user by ID, or ErrNotFound.
	GetUser(ctx context.Context, id string) (User, error)
	// GetUserByLogin returns one user by login, ignoring case, or ErrNotFound.
	GetUserByLogin(ctx context.Context, login string) (User, error)
	// ListUsers returns every user, ordered by login.
	ListUsers(ctx context.Context) ([]User, error)
	// CreateToken stores a token for a user, assigns its ID and returns the stored copy.
	CreateToken(ctx context.Context, t Token) (Token, error)
	// TokenByHash returns the token with this digest, revoked or not, or ErrNotFound.
	TokenByHash(ctx context.Context, hash string) (Token, error)
	// RevokeToken sets RevokedAt on a token. It returns ErrNotFound for an unknown ID.
	RevokeToken(ctx context.Context, id string) error
}
