package identity

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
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
	ErrInvalidRole         = errors.New("role slug must be lower-case letters, digits or underscores")
	ErrBuiltinRole         = errors.New("built-in roles cannot be deleted")
	ErrRoleInUse           = errors.New("the role still has users")
	ErrAdminFixed          = errors.New("the administrator's access is fixed")
	ErrUnknownAction       = errors.New("unknown action")
	ErrUnknownScope        = errors.New("unknown scope")
	ErrUnknownType         = errors.New("content type is required")
	ErrUnknownField        = errors.New("field name is required")
	ErrUnknownFieldRule    = errors.New("unknown field rule")
)

var roleSlug = regexp.MustCompile(`^[a-z][a-z0-9_]{1,39}$`)

// MinPasswordLength is the shortest accepted password, counted in characters.
const MinPasswordLength = 12

// Service applies the access rules of ADR 0012. Every check happens here, so REST,
// GraphQL and the admin UI cannot disagree.
type Service struct {
	repo    Repository
	cost    password.Cost
	totpKey []byte // seals TOTP secrets; see WithTOTPKey

	dummyOnce sync.Once
	dummy     string
}

// NewService returns a service over the given repository.
func NewService(repo Repository, opts ...Option) *Service {
	s := &Service{repo: repo, cost: password.Default}
	for _, o := range opts {
		o(s)
	}
	return s
}

// Option configures the identity service.
type Option func(*Service)

// WithPasswordCost sets the Argon2id work factor for new hashes. Production keeps the default;
// tests pass password.Minimal through internal/identity/identitytest.
func WithPasswordCost(c password.Cost) Option {
	return func(s *Service) { s.cost = c }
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
	if err := s.authorise(ctx, actor); err != nil {
		return User{}, err
	}
	u, err := s.create(ctx, login, pw, role)
	if err != nil {
		return User{}, err
	}
	return u, s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "user.create", Target: login, Detail: "role=" + role})
}

func (s *Service) create(ctx context.Context, login, pw, role string) (User, error) {
	if err := s.checkRole(ctx, role); err != nil {
		return User{}, err
	}
	if utf8.RuneCountInString(pw) < MinPasswordLength {
		return User{}, ErrWeakPassword
	}
	hash, err := password.HashWith(pw, s.cost)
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
		s.dummy, _ = password.HashWith("not-a-real-password", s.cost)
	})
	return s.dummy
}

// SetStatus enables or disables a user. The actor must hold users.manage.
func (s *Service) SetStatus(ctx context.Context, actor User, userID string, status Status) error {
	if err := s.authorise(ctx, actor); err != nil {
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
	if err := s.repo.UpdateUser(ctx, target); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "user.status", Target: target.Login, Detail: string(status)})
}

// SetRole changes a user's role. The actor must hold users.manage.
func (s *Service) SetRole(ctx context.Context, actor User, userID, role string) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	if err := s.checkRole(ctx, role); err != nil {
		return err
	}
	target, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	if role != "admin" && s.isLastActiveAdmin(ctx, target) {
		return ErrLastAdmin
	}
	target.Role = role
	if err := s.repo.UpdateUser(ctx, target); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "user.role", Target: target.Login, Detail: "role=" + role})
}

// checkRole accepts a built-in role or a stored custom role.
func (s *Service) checkRole(ctx context.Context, role string) error {
	if isBuiltin(role) {
		return nil
	}
	if _, err := s.repo.GetRole(ctx, role); err != nil {
		return ErrUnknownRole
	}
	return nil
}

// CreateRole adds a custom role with no grants, so it denies everything until granted.
func (s *Service) CreateRole(ctx context.Context, actor User, slug, name, description string) (Role, error) {
	if err := s.authorise(ctx, actor); err != nil {
		return Role{}, err
	}
	if !roleSlug.MatchString(slug) {
		return Role{}, ErrInvalidRole
	}
	if isBuiltin(slug) {
		return Role{}, ErrRoleExists
	}
	r := Role{Slug: slug, Name: name, Description: description}
	if err := s.repo.CreateRole(ctx, r); err != nil {
		return Role{}, err
	}
	if err := s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "role.create", Target: slug}); err != nil {
		return Role{}, err
	}
	return s.repo.GetRole(ctx, slug)
}

// DeleteRole removes a custom role. Built-in roles and roles that still have users stay.
func (s *Service) DeleteRole(ctx context.Context, actor User, slug string) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	if isBuiltin(slug) {
		return ErrBuiltinRole
	}
	users, err := s.repo.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range users {
		if u.Role == slug {
			return ErrRoleInUse
		}
	}
	if err := s.repo.DeleteRole(ctx, slug); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "role.delete", Target: slug})
}

// SetGrant sets what a role may do with one content type. The administrator's access is fixed.
func (s *Service) SetGrant(ctx context.Context, actor User, role, typ string, act Action, scope Scope) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	if role == "admin" {
		return ErrAdminFixed
	}
	if err := s.checkRole(ctx, role); err != nil {
		return err
	}
	if typ == "" {
		return ErrUnknownType
	}
	if !act.valid() {
		return ErrUnknownAction
	}
	if !scope.valid() {
		return ErrUnknownScope
	}
	if err := s.repo.SetGrant(ctx, role, typ, act, scope); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "grant.set", Target: role + "/" + typ, Detail: string(act) + "=" + string(scope)})
}

// SetFieldRule sets what a role may do with one field of a content type. The administrator
// must hold users.manage, and the administrator's own rules are fixed.
func (s *Service) SetFieldRule(ctx context.Context, actor User, role, typ, field string, rule FieldRule) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	if role == "admin" {
		return ErrAdminFixed
	}
	if err := s.checkRole(ctx, role); err != nil {
		return err
	}
	if typ == "" {
		return ErrUnknownType
	}
	if field == "" {
		return ErrUnknownField
	}
	if !rule.valid() {
		return ErrUnknownFieldRule
	}
	if err := s.repo.SetFieldRule(ctx, role, typ, field, rule); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "field.set", Target: role + "/" + typ + "/" + field, Detail: string(rule)})
}

// ListUsers returns every account. Password hashes stay in the store; callers see the
// fields in User without the hash.
func (s *Service) ListUsers(ctx context.Context, actor User) ([]User, error) {
	if err := s.authorise(ctx, actor); err != nil {
		return nil, err
	}
	return s.repo.ListUsers(ctx)
}

// ListRoles returns the custom roles. The built-in roles are fixed and listed separately.
func (s *Service) ListRoles(ctx context.Context, actor User) ([]Role, error) {
	if err := s.authorise(ctx, actor); err != nil {
		return nil, err
	}
	return s.repo.ListRoles(ctx)
}

// RoleType returns the grants and field rules of one role on one content type. A role
// that does not exist is ErrUnknownRole.
func (s *Service) RoleType(ctx context.Context, actor User, role, typ string) (map[Action]Scope, map[string]FieldRule, error) {
	if err := s.authorise(ctx, actor); err != nil {
		return nil, nil, err
	}
	if err := s.checkRole(ctx, role); err != nil {
		return nil, nil, err
	}
	grants, err := s.repo.Grants(ctx, role, typ)
	if err != nil {
		return nil, nil, err
	}
	rules, err := s.repo.FieldRules(ctx, role, typ)
	if err != nil {
		return nil, nil, err
	}
	return grants, rules, nil
}

// FieldRules returns the field rules that apply to a user on a content type. The
// administrator and anonymous callers have none: every field is editable for them.
func (s *Service) FieldRules(ctx context.Context, u User, typ string) (map[string]FieldRule, error) {
	if u.ID == "" {
		return map[string]FieldRule{}, nil
	}
	fresh, err := s.repo.GetUser(ctx, u.ID)
	if errors.Is(err, ErrNotFound) || (err == nil && (fresh.Status != StatusActive || fresh.Role == "admin")) {
		return map[string]FieldRule{}, nil
	}
	if err != nil {
		return nil, err
	}
	return s.repo.FieldRules(ctx, fresh.Role, typ)
}

// Scope says which records of a type a user may act on. It reads the user from storage,
// so a disabled user has none, and an anonymous caller (zero user) has none.
// The administrator has all. A built-in role uses its defaults unless a grant overrides
// them. A custom role has only what it is granted.
func (s *Service) Scope(ctx context.Context, u User, typ string, act Action) (Scope, error) {
	if u.ID == "" {
		return ScopeNone, nil
	}
	fresh, err := s.repo.GetUser(ctx, u.ID)
	if errors.Is(err, ErrNotFound) {
		return ScopeNone, nil
	}
	if err != nil {
		return ScopeNone, err
	}
	if fresh.Status != StatusActive {
		return ScopeNone, nil
	}
	if fresh.Role == "admin" {
		return ScopeAll, nil
	}
	grants, err := s.repo.Grants(ctx, fresh.Role, typ)
	if err != nil {
		return ScopeNone, err
	}
	if sc, ok := grants[act]; ok {
		return sc, nil
	}
	if sc, ok := builtinDefaults[fresh.Role][act]; ok {
		return sc, nil
	}
	return ScopeNone, nil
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
	return plain, s.Record(ctx, AuditEvent{Actor: fresh.Login, Action: "token.issue", Target: fresh.Login})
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
func (s *Service) authorise(ctx context.Context, actor User) error {
	if actor.bridge {
		return nil
	}
	fresh, err := s.repo.GetUser(ctx, actor.ID)
	if err != nil {
		return ErrForbidden
	}
	if !Can(fresh, PermUsersManage) {
		return ErrForbidden
	}
	return nil
}

func digest(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}

// Record writes an audit event. Events say who did what to what, never a password or a token.
func (s *Service) Record(ctx context.Context, ev AuditEvent) error {
	return s.repo.AppendAudit(ctx, ev)
}

// Audit returns the newest audit events. Only users.manage may read them; the limit is
// kept between 1 and 200, with 50 by default.
func (s *Service) Audit(ctx context.Context, actor User, limit int) ([]AuditEvent, error) {
	if err := s.authorise(ctx, actor); err != nil {
		return nil, err
	}
	if limit < 1 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}
	return s.repo.ListAudit(ctx, limit)
}

// SetPassword sets a new password for another account, as an administrator does from the panel.
// The account's tokens and sessions end, and the change is audited. The actor must hold users.manage.
func (s *Service) SetPassword(ctx context.Context, actor User, userID, pw string) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	if utf8.RuneCountInString(pw) < MinPasswordLength {
		return ErrWeakPassword
	}
	target, err := s.repo.GetUser(ctx, userID)
	if err != nil {
		return err
	}
	hash, err := password.HashWith(pw, s.cost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
	target.PasswordHash = hash
	if err := s.repo.UpdateUser(ctx, target); err != nil {
		return err
	}
	if err := s.repo.RevokeUserTokens(ctx, target.ID); err != nil {
		return err
	}
	if err := s.repo.DeleteUserSessions(ctx, target.ID); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "password.set", Target: target.Login})
}

// ResetPassword sets a new password for an account and ends its tokens and sessions. The
// operator calls it from the command line, which has direct access to the store.
func (s *Service) ResetPassword(ctx context.Context, login, pw string) error {
	if utf8.RuneCountInString(pw) < MinPasswordLength {
		return ErrWeakPassword
	}
	u, err := s.repo.GetUserByLogin(ctx, login)
	if err != nil {
		return err
	}
	hash, err := password.HashWith(pw, s.cost)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}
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
	return s.Record(ctx, AuditEvent{Actor: "cli", Action: "password.reset", Target: login})
}

// ListTokens returns a user's tokens. The values are not in Token, only their digests, so
// the list cannot be used to sign in. Only users.manage may read it.
func (s *Service) ListTokens(ctx context.Context, actor User, userID string) ([]Token, error) {
	if err := s.authorise(ctx, actor); err != nil {
		return nil, err
	}
	return s.repo.ListUserTokens(ctx, userID)
}

// RevokeToken ends one token by its ID. Only users.manage may revoke.
func (s *Service) RevokeToken(ctx context.Context, actor User, id string) error {
	if err := s.authorise(ctx, actor); err != nil {
		return err
	}
	if err := s.repo.RevokeToken(ctx, id); err != nil {
		return err
	}
	return s.Record(ctx, AuditEvent{Actor: actor.Login, Action: "token.revoke", Target: id})
}
