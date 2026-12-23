package sqlitestore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// identitySchema holds accounts (ADR 0012). login_key is the lower-cased login and is unique.
const identitySchema = `CREATE TABLE IF NOT EXISTS users (
	id            TEXT PRIMARY KEY,
	login_key     TEXT NOT NULL UNIQUE,
	login         TEXT NOT NULL,
	display_name  TEXT NOT NULL,
	password_hash TEXT NOT NULL,
	email         TEXT NOT NULL DEFAULT '',
	role          TEXT NOT NULL,
	status        TEXT NOT NULL,
	created_at    TEXT NOT NULL
)`

// linkSchema ties external identities (OpenID Connect issuer and subject, ADR 0047) to users.
const linkSchema = `CREATE TABLE IF NOT EXISTS identity_links (
	issuer  TEXT NOT NULL,
	subject TEXT NOT NULL,
	user_id TEXT NOT NULL REFERENCES users(id),
	PRIMARY KEY (issuer, subject)
)`

// tokenSchema holds personal API tokens as digests only (ADR 0012).
const tokenSchema = `CREATE TABLE IF NOT EXISTS user_tokens (
	id         TEXT PRIMARY KEY,
	user_id    TEXT NOT NULL REFERENCES users(id),
	hash       TEXT NOT NULL UNIQUE,
	created_at TEXT NOT NULL,
	revoked_at TEXT
)`

// identityStore is the identity.Repository on the same SQLite file as the records.
type identityStore struct {
	db *sql.DB
}

// Identity returns the account and token store that lives in this database.
func (s *Store) Identity() identity.Repository {
	return &identityStore{db: s.db}
}

func newIdentityID() string {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		panic(err) // ponytail: crypto/rand failure is not recoverable here
	}
	return hex.EncodeToString(b)
}

const timeLayout = time.RFC3339Nano

func (s *identityStore) CreateUser(ctx context.Context, u identity.User) (identity.User, error) {
	u.ID = newIdentityID()
	u.CreatedAt = time.Now().UTC()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return identity.User{}, fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	// The check and the insert share one transaction, so a second login cannot slip in between.
	var taken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM users WHERE login_key = ?`,
		strings.ToLower(u.Login)).Scan(&taken); err != nil {
		return identity.User{}, fmt.Errorf("check login: %w", err)
	}
	if taken > 0 {
		return identity.User{}, identity.ErrLoginTaken
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO users
		(id, login_key, login, display_name, password_hash, email, role, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, strings.ToLower(u.Login), u.Login, u.DisplayName, u.PasswordHash,
		strings.ToLower(u.Email), u.Role, string(u.Status), u.CreatedAt.Format(timeLayout)); err != nil {
		return identity.User{}, fmt.Errorf("insert user: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return identity.User{}, fmt.Errorf("commit: %w", err)
	}
	return u, nil
}

func (s *identityStore) UpdateUser(ctx context.Context, u identity.User) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users
		SET display_name = ?, password_hash = ?, email = ?, role = ?, status = ?
		WHERE id = ?`,
		u.DisplayName, u.PasswordHash, u.Email, u.Role, string(u.Status), u.ID)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return identity.ErrNotFound
	}
	return nil
}

const userColumns = `id, login, display_name, password_hash, email, role, status, created_at`

func scanUser(row interface{ Scan(...any) error }) (identity.User, error) {
	var u identity.User
	var status, created string
	if err := row.Scan(&u.ID, &u.Login, &u.DisplayName, &u.PasswordHash, &u.Email, &u.Role, &status, &created); err != nil {
		return identity.User{}, err
	}
	u.Status = identity.Status(status)
	t, err := time.Parse(timeLayout, created)
	if err != nil {
		return identity.User{}, fmt.Errorf("parse created_at: %w", err)
	}
	u.CreatedAt = t
	return u, nil
}

func (s *identityStore) GetUser(ctx context.Context, id string) (identity.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx, `SELECT `+userColumns+` FROM users WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	return u, err
}

func (s *identityStore) UserByEmail(ctx context.Context, email string) (identity.User, error) {
	if email == "" {
		return identity.User{}, identity.ErrNotFound
	}
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE email = ? AND email <> '' LIMIT 1`, strings.ToLower(email)))
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	return u, err
}

func (s *identityStore) LinkIdentity(ctx context.Context, l identity.Link) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO identity_links (issuer, subject, user_id) VALUES (?, ?, ?)
		ON CONFLICT (issuer, subject) DO NOTHING`, l.Issuer, l.Subject, l.UserID)
	if err != nil {
		return fmt.Errorf("link identity: %w", err)
	}
	var owner string
	if err := s.db.QueryRowContext(ctx,
		`SELECT user_id FROM identity_links WHERE issuer = ? AND subject = ?`, l.Issuer, l.Subject).Scan(&owner); err != nil {
		return fmt.Errorf("read link: %w", err)
	}
	if owner != l.UserID {
		return identity.ErrIdentityLinked
	}
	return nil
}

func (s *identityStore) UserByIdentity(ctx context.Context, issuer, subject string) (identity.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE id = (SELECT user_id FROM identity_links WHERE issuer = ? AND subject = ?)`,
		issuer, subject))
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	return u, err
}

func (s *identityStore) GetUserByLogin(ctx context.Context, login string) (identity.User, error) {
	u, err := scanUser(s.db.QueryRowContext(ctx,
		`SELECT `+userColumns+` FROM users WHERE login_key = ?`, strings.ToLower(login)))
	if errors.Is(err, sql.ErrNoRows) {
		return identity.User{}, identity.ErrNotFound
	}
	return u, err
}

func (s *identityStore) ListUsers(ctx context.Context) ([]identity.User, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+userColumns+` FROM users ORDER BY login_key`)
	if err != nil {
		return nil, fmt.Errorf("list users: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []identity.User
	for rows.Next() {
		u, err := scanUser(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *identityStore) CreateToken(ctx context.Context, t identity.Token) (identity.Token, error) {
	t.ID = newIdentityID()
	t.CreatedAt = time.Now().UTC()
	t.RevokedAt = nil
	if _, err := s.db.ExecContext(ctx, `INSERT INTO user_tokens (id, user_id, hash, created_at)
		VALUES (?, ?, ?, ?)`, t.ID, t.UserID, t.Hash, t.CreatedAt.Format(timeLayout)); err != nil {
		return identity.Token{}, fmt.Errorf("insert token: %w", err)
	}
	return t, nil
}

func (s *identityStore) TokenByHash(ctx context.Context, hash string) (identity.Token, error) {
	var t identity.Token
	var created string
	var revoked sql.NullString
	err := s.db.QueryRowContext(ctx, `SELECT id, user_id, hash, created_at, revoked_at
		FROM user_tokens WHERE hash = ?`, hash).Scan(&t.ID, &t.UserID, &t.Hash, &created, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Token{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Token{}, fmt.Errorf("token by hash: %w", err)
	}
	if t.CreatedAt, err = time.Parse(timeLayout, created); err != nil {
		return identity.Token{}, fmt.Errorf("parse created_at: %w", err)
	}
	if revoked.Valid {
		at, err := time.Parse(timeLayout, revoked.String)
		if err != nil {
			return identity.Token{}, fmt.Errorf("parse revoked_at: %w", err)
		}
		t.RevokedAt = &at
	}
	return t, nil
}

func (s *identityStore) RevokeToken(ctx context.Context, id string) error {
	res, err := s.db.ExecContext(ctx, `UPDATE user_tokens SET revoked_at = ? WHERE id = ?`,
		time.Now().UTC().Format(timeLayout), id)
	if err != nil {
		return fmt.Errorf("revoke token: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return identity.ErrNotFound
	}
	return nil
}

// roleSchema holds custom roles (ADR 0012). Built-in roles are not stored.
const roleSchema = `CREATE TABLE IF NOT EXISTS roles (
	slug        TEXT PRIMARY KEY,
	name        TEXT NOT NULL,
	description TEXT NOT NULL,
	created_at  TEXT NOT NULL
)`

// grantSchema holds one row per role, content type and action (ADR 0012).
const grantSchema = `CREATE TABLE IF NOT EXISTS role_grants (
	role   TEXT NOT NULL,
	type   TEXT NOT NULL,
	action TEXT NOT NULL,
	scope  TEXT NOT NULL,
	PRIMARY KEY (role, type, action)
)`

func (s *identityStore) CreateRole(ctx context.Context, r identity.Role) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var taken int
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM roles WHERE slug = ?`, r.Slug).Scan(&taken); err != nil {
		return fmt.Errorf("check role: %w", err)
	}
	if taken > 0 {
		return identity.ErrRoleExists
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO roles (slug, name, description, created_at) VALUES (?, ?, ?, ?)`,
		r.Slug, r.Name, r.Description, time.Now().UTC().Format(timeLayout)); err != nil {
		return fmt.Errorf("insert role: %w", err)
	}
	return tx.Commit()
}

func (s *identityStore) GetRole(ctx context.Context, slug string) (identity.Role, error) {
	var r identity.Role
	var created string
	err := s.db.QueryRowContext(ctx, `SELECT slug, name, description, created_at FROM roles WHERE slug = ?`, slug).
		Scan(&r.Slug, &r.Name, &r.Description, &created)
	if errors.Is(err, sql.ErrNoRows) {
		return identity.Role{}, identity.ErrNotFound
	}
	if err != nil {
		return identity.Role{}, fmt.Errorf("get role: %w", err)
	}
	if r.CreatedAt, err = time.Parse(timeLayout, created); err != nil {
		return identity.Role{}, fmt.Errorf("parse created_at: %w", err)
	}
	return r, nil
}

func (s *identityStore) ListRoles(ctx context.Context) ([]identity.Role, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT slug, name, description, created_at FROM roles ORDER BY slug`)
	if err != nil {
		return nil, fmt.Errorf("list roles: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []identity.Role
	for rows.Next() {
		var r identity.Role
		var created string
		if err = rows.Scan(&r.Slug, &r.Name, &r.Description, &created); err != nil {
			return nil, err
		}
		if r.CreatedAt, err = time.Parse(timeLayout, created); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

func (s *identityStore) DeleteRole(ctx context.Context, slug string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM roles WHERE slug = ?`, slug)
	if err != nil {
		return fmt.Errorf("delete role: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return identity.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM role_grants WHERE role = ?`, slug); err != nil {
		return fmt.Errorf("delete grants: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM role_field_rules WHERE role = ?`, slug); err != nil {
		return fmt.Errorf("delete field rules: %w", err)
	}
	return tx.Commit()
}

func (s *identityStore) SetGrant(ctx context.Context, role, typ string, act identity.Action, scope identity.Scope) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO role_grants (role, type, action, scope) VALUES (?, ?, ?, ?)
		ON CONFLICT(role, type, action) DO UPDATE SET scope = excluded.scope`,
		role, typ, string(act), string(scope))
	if err != nil {
		return fmt.Errorf("set grant: %w", err)
	}
	return nil
}

func (s *identityStore) Grants(ctx context.Context, role, typ string) (map[identity.Action]identity.Scope, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT action, scope FROM role_grants WHERE role = ? AND type = ?`, role, typ)
	if err != nil {
		return nil, fmt.Errorf("grants: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[identity.Action]identity.Scope{}
	for rows.Next() {
		var a, sc string
		if err := rows.Scan(&a, &sc); err != nil {
			return nil, err
		}
		out[identity.Action(a)] = identity.Scope(sc)
	}
	return out, rows.Err()
}

// fieldSchema holds per-field rules for a role and content type (ADR 0012).
const fieldSchema = `CREATE TABLE IF NOT EXISTS role_field_rules (
	role  TEXT NOT NULL,
	type  TEXT NOT NULL,
	field TEXT NOT NULL,
	rule  TEXT NOT NULL,
	PRIMARY KEY (role, type, field)
)`

func (s *identityStore) SetFieldRule(ctx context.Context, role, typ, field string, rule identity.FieldRule) error {
	_, err := s.db.ExecContext(ctx, `INSERT INTO role_field_rules (role, type, field, rule) VALUES (?, ?, ?, ?)
		ON CONFLICT(role, type, field) DO UPDATE SET rule = excluded.rule`,
		role, typ, field, string(rule))
	if err != nil {
		return fmt.Errorf("set field rule: %w", err)
	}
	return nil
}

func (s *identityStore) FieldRules(ctx context.Context, role, typ string) (map[string]identity.FieldRule, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT field, rule FROM role_field_rules WHERE role = ? AND type = ?`, role, typ)
	if err != nil {
		return nil, fmt.Errorf("field rules: %w", err)
	}
	defer func() { _ = rows.Close() }()
	out := map[string]identity.FieldRule{}
	for rows.Next() {
		var f, rule string
		if err := rows.Scan(&f, &rule); err != nil {
			return nil, err
		}
		out[f] = identity.FieldRule(rule)
	}
	return out, rows.Err()
}

// auditSchema holds the audit trail (ADR 0012).
const auditSchema = `CREATE TABLE IF NOT EXISTS audit_events (
	id     INTEGER PRIMARY KEY AUTOINCREMENT,
	at     TEXT NOT NULL,
	actor  TEXT NOT NULL,
	action TEXT NOT NULL,
	target TEXT NOT NULL,
	detail TEXT NOT NULL
)`

func (s *identityStore) AppendAudit(ctx context.Context, ev identity.AuditEvent) error {
	if ev.At.IsZero() {
		ev.At = time.Now().UTC()
	}
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO audit_events (at, actor, action, target, detail) VALUES (?, ?, ?, ?, ?)`,
		ev.At.Format(time.RFC3339Nano), ev.Actor, ev.Action, ev.Target, ev.Detail)
	if err != nil {
		return fmt.Errorf("append audit: %w", err)
	}
	return nil
}

func (s *identityStore) ListAudit(ctx context.Context, limit int) ([]identity.AuditEvent, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT at, actor, action, target, detail FROM audit_events ORDER BY id DESC LIMIT ?`, limit)
	if err != nil {
		return nil, fmt.Errorf("list audit: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []identity.AuditEvent
	for rows.Next() {
		var at string
		var ev identity.AuditEvent
		if err := rows.Scan(&at, &ev.Actor, &ev.Action, &ev.Target, &ev.Detail); err != nil {
			return nil, err
		}
		t, err := time.Parse(time.RFC3339Nano, at)
		if err != nil {
			return nil, fmt.Errorf("audit time: %w", err)
		}
		ev.At = t
		out = append(out, ev)
	}
	return out, rows.Err()
}

func (s *identityStore) RevokeUserTokens(ctx context.Context, userID string) error {
	if _, err := s.db.ExecContext(ctx,
		`UPDATE user_tokens SET revoked_at = ? WHERE user_id = ? AND revoked_at IS NULL`,
		time.Now().UTC().Format(timeLayout), userID); err != nil {
		return fmt.Errorf("revoke user tokens: %w", err)
	}
	return nil
}

func (s *identityStore) ListUserTokens(ctx context.Context, userID string) ([]identity.Token, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, user_id, hash, created_at, revoked_at
		FROM user_tokens WHERE user_id = ? ORDER BY created_at`, userID)
	if err != nil {
		return nil, fmt.Errorf("list tokens: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []identity.Token
	for rows.Next() {
		var t identity.Token
		var created string
		var revoked sql.NullString
		if err = rows.Scan(&t.ID, &t.UserID, &t.Hash, &created, &revoked); err != nil {
			return nil, err
		}
		if t.CreatedAt, err = time.Parse(timeLayout, created); err != nil {
			return nil, fmt.Errorf("parse created_at: %w", err)
		}
		if revoked.Valid {
			at, perr := time.Parse(timeLayout, revoked.String)
			if perr != nil {
				return nil, fmt.Errorf("parse revoked_at: %w", perr)
			}
			t.RevokedAt = &at
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
