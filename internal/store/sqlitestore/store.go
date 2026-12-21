// Package sqlitestore is the durable record store on SQLite (ADR 0007). It uses the
// ncruces driver, which runs SQLite as WebAssembly, so the build does not need cgo.
package sqlitestore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/guttenbergovitz/umlaut/internal/content"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const schema = `CREATE TABLE IF NOT EXISTS records (
	type      TEXT    NOT NULL,
	id        TEXT    NOT NULL,
	published INTEGER NOT NULL,
	data      TEXT    NOT NULL,
	PRIMARY KEY (type, id)
)`

// appliedSchema holds the content model the database was last started with (ADR 0010).
const appliedSchema = `CREATE TABLE IF NOT EXISTS applied_model (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	body BLOB    NOT NULL
)`

// Store is a content.Repository backed by one SQLite file.
type Store struct {
	db *sql.DB
}

// Open opens or creates the database at path and makes sure the schema exists.
func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite3", path)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}
	// One connection serialises access, which SQLite needs for writes and keeps the
	// proof of concept simple. Raise it with a measurement, not a guess.
	db.SetMaxOpenConns(1)
	if _, err := db.ExecContext(context.Background(), schema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if _, err := db.ExecContext(context.Background(), appliedSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create applied model table: %w", err)
	}
	return &Store{db: db}, nil
}

// Close releases the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Insert implements content.Repository. IDs are random, so they stay unique across restarts.
func (s *Store) Insert(ctx context.Context, rec content.Record) (content.Record, error) {
	id, err := newID()
	if err != nil {
		return content.Record{}, err
	}
	data, err := json.Marshal(rec.Data)
	if err != nil {
		return content.Record{}, fmt.Errorf("encode data: %w", err)
	}
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO records (type, id, published, data) VALUES (?, ?, ?, ?)`,
		rec.Type, id, boolToInt(rec.Published), string(data)); err != nil {
		return content.Record{}, fmt.Errorf("insert record: %w", err)
	}
	rec.ID = id
	return rec, nil
}

// Update implements content.Repository.
func (s *Store) Update(ctx context.Context, rec content.Record) error {
	data, err := json.Marshal(rec.Data)
	if err != nil {
		return fmt.Errorf("encode data: %w", err)
	}
	res, err := s.db.ExecContext(ctx,
		`UPDATE records SET published = ?, data = ? WHERE type = ? AND id = ?`,
		boolToInt(rec.Published), string(data), rec.Type, rec.ID)
	if err != nil {
		return fmt.Errorf("update record: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("update record: %w", err)
	}
	if n == 0 {
		return content.ErrNotFound
	}
	return nil
}

// Get implements content.Repository.
func (s *Store) Get(ctx context.Context, typ, id string) (content.Record, error) {
	var published int
	var data string
	err := s.db.QueryRowContext(ctx,
		`SELECT published, data FROM records WHERE type = ? AND id = ?`, typ, id).Scan(&published, &data)
	if errors.Is(err, sql.ErrNoRows) {
		return content.Record{}, content.ErrNotFound
	}
	if err != nil {
		return content.Record{}, fmt.Errorf("get record: %w", err)
	}
	return decode(id, typ, published, data)
}

// List implements content.Repository.
func (s *Store) List(ctx context.Context, typ string) ([]content.Record, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, published, data FROM records WHERE type = ? ORDER BY id`, typ)
	if err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []content.Record
	for rows.Next() {
		var id, data string
		var published int
		if err := rows.Scan(&id, &published, &data); err != nil {
			return nil, fmt.Errorf("scan record: %w", err)
		}
		rec, err := decode(id, typ, published, data)
		if err != nil {
			return nil, err
		}
		out = append(out, rec)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	return out, nil
}

// decode turns a stored row into a record. Numbers come back as float64, the JSON default.
func decode(id, typ string, published int, data string) (content.Record, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return content.Record{}, fmt.Errorf("decode record %s: %w", id, err)
	}
	return content.Record{ID: id, Type: typ, Published: published != 0, Data: m}, nil
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func newID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", fmt.Errorf("generate id: %w", err)
	}
	return hex.EncodeToString(b[:]), nil
}

// AppliedModel returns the model saved by SaveAppliedModel, and false when none was saved.
func (s *Store) AppliedModel(ctx context.Context) ([]byte, bool, error) {
	var body []byte
	err := s.db.QueryRowContext(ctx, `SELECT body FROM applied_model WHERE id = 1`).Scan(&body)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, false, nil
	}
	if err != nil {
		return nil, false, fmt.Errorf("read applied model: %w", err)
	}
	return body, true, nil
}

// SaveAppliedModel records the model the database now runs with.
func (s *Store) SaveAppliedModel(ctx context.Context, body []byte) error {
	if _, err := s.db.ExecContext(ctx,
		`INSERT INTO applied_model (id, body) VALUES (1, ?)
		 ON CONFLICT(id) DO UPDATE SET body = excluded.body`, body); err != nil {
		return fmt.Errorf("save applied model: %w", err)
	}
	return nil
}
