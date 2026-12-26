// Package memory is an in-process identity.Repository for tests and development.
package memory

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// Repo is an in-memory identity.Repository.
type Repo struct {
	mu       sync.Mutex
	totp     map[string]identity.TOTPCredential
	codes    map[string]map[string]bool // user ID -> recovery digest -> used
	users    map[string]identity.User
	logins   map[string]string // lower-case login -> user ID
	links    map[string]string // issuer + NUL + subject -> user ID
	tokens   map[string]identity.Token
	byHash   map[string]string // digest -> token ID
	roles    map[string]identity.Role
	grants   map[string]map[string]map[identity.Action]identity.Scope // role -> type -> action
	fields   map[string]map[string]map[string]identity.FieldRule      // role -> type -> field
	audit    []identity.AuditEvent
	sessions map[string]identity.Session
	resets   map[string]identity.ResetToken
}

// New returns an empty repository.
func New() *Repo {
	return &Repo{
		users:    map[string]identity.User{},
		totp:     map[string]identity.TOTPCredential{},
		codes:    map[string]map[string]bool{},
		logins:   map[string]string{},
		links:    map[string]string{},
		tokens:   map[string]identity.Token{},
		byHash:   map[string]string{},
		roles:    map[string]identity.Role{},
		grants:   map[string]map[string]map[identity.Action]identity.Scope{},
		fields:   map[string]map[string]map[string]identity.FieldRule{},
		sessions: map[string]identity.Session{},
		resets:   map[string]identity.ResetToken{},
	}
}

func (r *Repo) CreateRole(_ context.Context, role identity.Role) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.roles[role.Slug]; ok {
		return identity.ErrRoleExists
	}
	role.CreatedAt = time.Now().UTC()
	r.roles[role.Slug] = role
	return nil
}

func (r *Repo) GetRole(_ context.Context, slug string) (identity.Role, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	role, ok := r.roles[slug]
	if !ok {
		return identity.Role{}, identity.ErrNotFound
	}
	return role, nil
}

func (r *Repo) ListRoles(_ context.Context) ([]identity.Role, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]identity.Role, 0, len(r.roles))
	for _, role := range r.roles {
		out = append(out, role)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Slug < out[j].Slug })
	return out, nil
}

func (r *Repo) DeleteRole(_ context.Context, slug string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.roles[slug]; !ok {
		return identity.ErrNotFound
	}
	delete(r.roles, slug)
	delete(r.grants, slug)
	delete(r.fields, slug)
	return nil
}

func (r *Repo) SetGrant(_ context.Context, role, typ string, act identity.Action, scope identity.Scope) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.grants[role] == nil {
		r.grants[role] = map[string]map[identity.Action]identity.Scope{}
	}
	if r.grants[role][typ] == nil {
		r.grants[role][typ] = map[identity.Action]identity.Scope{}
	}
	r.grants[role][typ][act] = scope
	return nil
}

func (r *Repo) Grants(_ context.Context, role, typ string) (map[identity.Action]identity.Scope, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[identity.Action]identity.Scope{}
	for a, s := range r.grants[role][typ] {
		out[a] = s
	}
	return out, nil
}

func newID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // ponytail: crypto/rand failure is not recoverable here
	}
	return hex.EncodeToString(b)
}

func cloneToken(t identity.Token) identity.Token {
	if t.RevokedAt != nil {
		at := *t.RevokedAt
		t.RevokedAt = &at
	}
	return t
}

func (r *Repo) CreateUser(_ context.Context, u identity.User) (identity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	key := strings.ToLower(u.Login)
	if _, taken := r.logins[key]; taken {
		return identity.User{}, identity.ErrLoginTaken
	}
	u.ID = newID()
	u.CreatedAt = time.Now().UTC()
	r.users[u.ID] = u
	r.logins[key] = u.ID
	return u, nil
}

func (r *Repo) UpdateUser(_ context.Context, u identity.User) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	old, ok := r.users[u.ID]
	if !ok {
		return identity.ErrNotFound
	}
	u.CreatedAt = old.CreatedAt
	r.users[u.ID] = u
	return nil
}

func (r *Repo) GetUser(_ context.Context, id string) (identity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	u, ok := r.users[id]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	return u, nil
}

func (r *Repo) UserByEmail(_ context.Context, email string) (identity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if email == "" {
		return identity.User{}, identity.ErrNotFound
	}
	for _, u := range r.users {
		if strings.EqualFold(u.Email, email) {
			return u, nil
		}
	}
	return identity.User{}, identity.ErrNotFound
}

func (r *Repo) LinkIdentity(_ context.Context, l identity.Link) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[l.UserID]; !ok {
		return identity.ErrNotFound
	}
	key := l.Issuer + "\x00" + l.Subject
	if owner, ok := r.links[key]; ok && owner != l.UserID {
		return identity.ErrIdentityLinked
	}
	r.links[key] = l.UserID
	return nil
}

func (r *Repo) UserByIdentity(_ context.Context, issuer, subject string) (identity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.links[issuer+"\x00"+subject]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	return r.users[id], nil
}

func (r *Repo) GetUserByLogin(_ context.Context, login string) (identity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.logins[strings.ToLower(login)]
	if !ok {
		return identity.User{}, identity.ErrNotFound
	}
	return r.users[id], nil
}

func (r *Repo) ListUsers(_ context.Context) ([]identity.User, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := make([]identity.User, 0, len(r.users))
	for _, u := range r.users {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Login < out[j].Login })
	return out, nil
}

func (r *Repo) CreateToken(_ context.Context, t identity.Token) (identity.Token, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t.ID = newID()
	t.CreatedAt = time.Now().UTC()
	r.tokens[t.ID] = cloneToken(t)
	r.byHash[t.Hash] = t.ID
	return cloneToken(t), nil
}

func (r *Repo) TokenByHash(_ context.Context, hash string) (identity.Token, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	id, ok := r.byHash[hash]
	if !ok {
		return identity.Token{}, identity.ErrNotFound
	}
	return cloneToken(r.tokens[id]), nil
}

func (r *Repo) RevokeToken(_ context.Context, id string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	t, ok := r.tokens[id]
	if !ok {
		return identity.ErrNotFound
	}
	now := time.Now().UTC()
	t.RevokedAt = &now
	r.tokens[id] = t
	return nil
}

func (r *Repo) SetFieldRule(_ context.Context, role, typ, field string, rule identity.FieldRule) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.fields[role] == nil {
		r.fields[role] = map[string]map[string]identity.FieldRule{}
	}
	if r.fields[role][typ] == nil {
		r.fields[role][typ] = map[string]identity.FieldRule{}
	}
	r.fields[role][typ][field] = rule
	return nil
}

func (r *Repo) FieldRules(_ context.Context, role, typ string) (map[string]identity.FieldRule, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := map[string]identity.FieldRule{}
	for f, rule := range r.fields[role][typ] {
		out[f] = rule
	}
	return out, nil
}

func (r *Repo) AppendAudit(_ context.Context, ev identity.AuditEvent) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	r.audit = append(r.audit, ev)
	return nil
}

func (r *Repo) ListAudit(_ context.Context, limit int) ([]identity.AuditEvent, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []identity.AuditEvent
	for i := len(r.audit) - 1; i >= 0 && len(out) < limit; i-- {
		out = append(out, r.audit[i])
	}
	return out, nil
}

func (r *Repo) PutResetToken(_ context.Context, t identity.ResetToken) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resets[t.UserID] = t
	return nil
}

func (r *Repo) TakeResetToken(_ context.Context, hash string, now time.Time) (identity.ResetToken, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for user, t := range r.resets {
		if t.Hash == hash && t.ExpiresAt.After(now) {
			delete(r.resets, user)
			return t, nil
		}
	}
	return identity.ResetToken{}, identity.ErrNotFound
}

func (r *Repo) DeleteResetTokens(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.resets, userID)
	return nil
}

func (r *Repo) CreateSession(_ context.Context, sess identity.Session) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.sessions[sess.Hash] = sess
	return nil
}

func (r *Repo) SessionByHash(_ context.Context, hash string, now time.Time) (identity.Session, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	sess, ok := r.sessions[hash]
	if !ok || sess.ExpiresAt.Before(now) {
		return identity.Session{}, identity.ErrNotFound
	}
	return sess, nil
}

func (r *Repo) DeleteSession(_ context.Context, hash string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.sessions, hash)
	return nil
}

func (r *Repo) RevokeUserTokens(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	now := time.Now().UTC()
	for id, t := range r.tokens {
		if t.UserID == userID && t.RevokedAt == nil {
			t.RevokedAt = &now
			r.tokens[id] = t
		}
	}
	return nil
}

func (r *Repo) DeleteUserSessions(_ context.Context, userID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for hash, sess := range r.sessions {
		if sess.UserID == userID {
			delete(r.sessions, hash)
		}
	}
	return nil
}

func (r *Repo) ListUserTokens(_ context.Context, userID string) ([]identity.Token, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var out []identity.Token
	for _, t := range r.tokens {
		if t.UserID == userID {
			out = append(out, t)
		}
	}
	return out, nil
}

// PutTOTP stores a pending second factor, or refuses when the user's factor is confirmed.
func (r *Repo) PutTOTP(_ context.Context, userID string, c identity.TOTPCredential) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[userID]; !ok {
		return identity.ErrNotFound
	}
	if prev, ok := r.totp[userID]; ok && prev.Confirmed {
		return identity.ErrTOTPAlreadyOn
	}
	r.totp[userID] = c
	return nil
}

// GetTOTP returns the second factor of a user.
func (r *Repo) GetTOTP(_ context.Context, userID string) (identity.TOTPCredential, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.totp[userID]
	if !ok {
		return identity.TOTPCredential{}, identity.ErrNotFound
	}
	return c, nil
}

// RecordTOTPUse accepts a step later than the last one used and confirms the factor.
func (r *Repo) RecordTOTPUse(_ context.Context, userID string, step int64) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.totp[userID]
	if !ok {
		return false, identity.ErrNotFound
	}
	if step <= c.LastStep {
		return false, nil
	}
	c.LastStep, c.Confirmed = step, true
	r.totp[userID] = c
	return true, nil
}

// ReplaceRecoveryCodes replaces the recovery codes of a user with unused ones.
func (r *Repo) ReplaceRecoveryCodes(_ context.Context, userID string, digests []string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.users[userID]; !ok {
		return identity.ErrNotFound
	}
	set := make(map[string]bool, len(digests))
	for _, d := range digests {
		set[d] = false
	}
	r.codes[userID] = set
	return nil
}

// UseRecoveryCode spends an unused recovery code.
func (r *Repo) UseRecoveryCode(_ context.Context, userID, digest string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	used, ok := r.codes[userID][digest]
	if !ok || used {
		return false, nil
	}
	r.codes[userID][digest] = true
	return true, nil
}
