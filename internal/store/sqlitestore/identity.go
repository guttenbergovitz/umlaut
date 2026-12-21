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
	role          TEXT NOT NULL,
	status        TEXT NOT NULL,
	created_at    TEXT NOT NULL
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
		(id, login_key, login, display_name, password_hash, role, status, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		u.ID, strings.ToLower(u.Login), u.Login, u.DisplayName, u.PasswordHash,
		u.Role, string(u.Status), u.CreatedAt.Format(timeLayout)); err != nil {
		return identity.User{}, fmt.Errorf("insert user: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return identity.User{}, fmt.Errorf("commit: %w", err)
	}
	return u, nil
}

func (s *identityStore) UpdateUser(ctx context.Context, u identity.User) error {
	res, err := s.db.ExecContext(ctx, `UPDATE users
		SET display_name = ?, password_hash = ?, role = ?, status = ?
		WHERE id = ?`,
		u.DisplayName, u.PasswordHash, u.Role, string(u.Status), u.ID)
	if err != nil {
		return fmt.Errorf("update user: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return identity.ErrNotFound
	}
	return nil
}

const userColumns = `id, login, display_name, password_hash, role, status, created_at`

func scanUser(row interface{ Scan(...any) error }) (identity.User, error) {
	var u identity.User
	var status, created string
	if err := row.Scan(&u.ID, &u.Login, &u.DisplayName, &u.PasswordHash, &u.Role, &status, &created); err != nil {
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
