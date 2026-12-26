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

// ErrIdentityLinked means an external identity already belongs to another user.
var ErrIdentityLinked = errors.New("external identity already linked to another user")

// Link ties an external identity (OpenID Connect issuer and subject, ADR 0047) to a user.
type Link struct {
	Issuer  string
	Subject string
	UserID  string
}

// ErrRoleExists is returned when a role slug is already taken, including by a built-in role.
var ErrRoleExists = errors.New("role already exists")

// Role is a custom role. The built-in roles admin, editor and viewer are fixed in code.
type Role struct {
	Slug        string
	Name        string
	Description string
	CreatedAt   time.Time
}

// Status says whether a user may sign in.
type Status string

const (
	StatusActive   Status = "active"
	StatusDisabled Status = "disabled"
)

// AuditEvent is one recorded change. Detail and Target never hold a password or a token.
type AuditEvent struct {
	At     time.Time
	Actor  string
	Action string
	Target string
	Detail string
}

// ResetToken lets its holder set a new password once (ADR 0048). Only the digest is stored.
type ResetToken struct {
	Hash      string
	UserID    string
	ExpiresAt time.Time
}

// User is an account. PasswordHash is an Argon2id encoding, never the password.
// Session is a signed-in browser session (ADR 0013). Only the digest of the
// session token is stored. The CSRF token is kept so the panel can read it again.
type Session struct {
	Hash      string
	UserID    string
	CSRF      string
	ExpiresAt time.Time
}

type User struct {
	ID           string
	Login        string
	DisplayName  string
	PasswordHash string
	// Email is the lower-case address used to link an external identity (ADR 0047). Empty when unset.
	Email     string
	Role      string
	Status    Status
	CreatedAt time.Time

	// bridge marks the static administrator token's actor (see StaticAdmin).
	bridge bool
}

// StaticAdmin is the actor for the static administrator token, which predates accounts
// (ADR 0012, bridge). It may manage users and roles and has no record of its own.
func StaticAdmin() User {
	return User{Login: "static-admin-token", Role: "admin", Status: StatusActive, bridge: true}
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
	// UserByEmail returns the user with this e-mail address, ignoring case, or ErrNotFound.
	UserByEmail(ctx context.Context, email string) (User, error)
	// LinkIdentity links an external identity (issuer and subject) to a user. It returns ErrIdentityLinked when
	// the identity already belongs to another user.
	LinkIdentity(ctx context.Context, l Link) error
	// UserByIdentity returns the user linked to an external identity, or ErrNotFound.
	UserByIdentity(ctx context.Context, issuer, subject string) (User, error)
	// CreateToken stores a token for a user, assigns its ID and returns the stored copy.
	CreateToken(ctx context.Context, t Token) (Token, error)
	// TokenByHash returns the token with this digest, revoked or not, or ErrNotFound.
	TokenByHash(ctx context.Context, hash string) (Token, error)
	// RevokeToken sets RevokedAt on a token. It returns ErrNotFound for an unknown ID.
	RevokeToken(ctx context.Context, id string) error
	// CreateRole stores a custom role. It returns ErrRoleExists for a taken slug.
	CreateRole(ctx context.Context, r Role) error
	// GetRole returns a custom role by slug, or ErrNotFound.
	GetRole(ctx context.Context, slug string) (Role, error)
	// ListRoles returns every custom role, ordered by slug.
	ListRoles(ctx context.Context) ([]Role, error)
	// DeleteRole removes a custom role and its grants. It returns ErrNotFound if unknown.
	DeleteRole(ctx context.Context, slug string) error
	// SetGrant sets the scope of one action on one content type for a role, replacing any
	// earlier grant for the same pair.
	SetGrant(ctx context.Context, role, typ string, act Action, scope Scope) error
	// Grants returns the grants of a role on one content type.
	Grants(ctx context.Context, role, typ string) (map[Action]Scope, error)
	// AppendAudit records an audit event. A zero At is set to now.
	AppendAudit(ctx context.Context, ev AuditEvent) error
	// ListAudit returns the newest events first, at most limit of them.
	ListAudit(ctx context.Context, limit int) ([]AuditEvent, error)
	// PutResetToken stores a password reset token, replacing any earlier one of the same user.
	PutResetToken(ctx context.Context, t ResetToken) error
	// TakeResetToken removes the token with this digest and returns it. Only one caller can take a
	// token. An unknown or expired token is ErrNotFound.
	TakeResetToken(ctx context.Context, hash string, now time.Time) (ResetToken, error)
	// DeleteResetTokens forgets the reset token of a user. Having none is not an error.
	DeleteResetTokens(ctx context.Context, userID string) error
	// CreateSession stores a signed-in session.
	CreateSession(ctx context.Context, sess Session) error
	// SessionByHash returns a session that has not expired at now, or ErrNotFound.
	SessionByHash(ctx context.Context, hash string, now time.Time) (Session, error)
	// DeleteSession ends a session. Ending a missing session is not an error.
	DeleteSession(ctx context.Context, hash string) error
	// ListUserTokens returns the tokens of one user, revoked ones included.
	ListUserTokens(ctx context.Context, userID string) ([]Token, error)
	// RevokeUserTokens revokes every live token of a user.
	RevokeUserTokens(ctx context.Context, userID string) error
	// DeleteUserSessions ends every session of a user.
	DeleteUserSessions(ctx context.Context, userID string) error
	// SetFieldRule sets the rule of one field for a role on one content type.
	SetFieldRule(ctx context.Context, role, typ, field string, rule FieldRule) error
	// FieldRules returns the rules of a role on one content type. Fields without a rule are editable.
	FieldRules(ctx context.Context, role, typ string) (map[string]FieldRule, error)
	// PutTOTP stores a second factor for a user, replacing a pending one. It returns ErrNotFound for an
	// unknown user and ErrTOTPAlreadyOn if the factor is already confirmed.
	PutTOTP(ctx context.Context, userID string, c TOTPCredential) error
	// GetTOTP returns the second factor of a user, or ErrNotFound.
	GetTOTP(ctx context.Context, userID string) (TOTPCredential, error)
	// RecordTOTPUse records that a code of this time step was accepted. It returns false when that step
	// or a later one was already used. The first accepted code confirms the factor. It returns
	// ErrNotFound if the user has no factor.
	RecordTOTPUse(ctx context.Context, userID string, step int64) (bool, error)
	// ReplaceRecoveryCodes replaces every recovery code of a user with these digests, all unused.
	ReplaceRecoveryCodes(ctx context.Context, userID string, digests []string) error
	// UseRecoveryCode marks an unused recovery code as used. It returns false if the digest is unknown
	// or already used.
	UseRecoveryCode(ctx context.Context, userID, digest string) (bool, error)
}
