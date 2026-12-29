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
	"maps"
	"slices"
	"strings"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	_ "github.com/ncruces/go-sqlite3/driver"
)

const schema = `CREATE TABLE IF NOT EXISTS records (
	type       TEXT    NOT NULL,
	id         TEXT    NOT NULL,
	published  INTEGER NOT NULL,
	data       TEXT    NOT NULL,
	created_by TEXT    NOT NULL DEFAULT '',
	PRIMARY KEY (type, id)
)`

// appliedSchema holds the content model the database was last started with (ADR 0010).
const appliedSchema = `CREATE TABLE IF NOT EXISTS applied_model (
	id   INTEGER PRIMARY KEY CHECK (id = 1),
	body BLOB    NOT NULL
)`

// claimSchema holds one row per slug value a record claims. The primary key makes a value
// unique per type and field in storage, not only in one process (ADR 0039).
const claimSchema = `CREATE TABLE IF NOT EXISTS slug_claims (
	type      TEXT NOT NULL,
	field     TEXT NOT NULL,
	value     TEXT NOT NULL,
	record_id TEXT NOT NULL,
	PRIMARY KEY (type, field, value)
)`

const claimIndexSchema = `CREATE INDEX IF NOT EXISTS slug_claims_record ON slug_claims (type, record_id)`

// revisionSchema holds the history of every record (ADR 0011).
const revisionSchema = `CREATE TABLE IF NOT EXISTS revisions (
	type       TEXT    NOT NULL,
	id         TEXT    NOT NULL,
	seq        INTEGER NOT NULL,
	published   INTEGER NOT NULL,
	publication INTEGER NOT NULL,
	data        TEXT    NOT NULL,
	created_at  TEXT    NOT NULL,
	PRIMARY KEY (type, id, seq)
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
	if _, err := db.ExecContext(context.Background(), schema+";\n"+identitySchema+";\n"+linkSchema+";\n"+tokenSchema+";\n"+roleSchema+";\n"+grantSchema+";\n"+fieldSchema+";\n"+auditSchema+";\n"+sessionSchema+";\n"+totpSchema+";\n"+recoverySchema+";\n"+resetSchema+";\n"+publicSyncSchema+";\n"+webhookHistorySchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create schema: %w", err)
	}
	if err := addUserEmailColumn(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := addOwnerColumn(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := addLiveColumn(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := addLifecycleColumns(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := addTranslationsColumn(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	if _, err := db.ExecContext(context.Background(), appliedSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create applied model table: %w", err)
	}
	if _, err := db.ExecContext(context.Background(), revisionSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create revisions table: %w", err)
	}
	if _, err := db.ExecContext(context.Background(), submissionSchema); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("create submissions table: %w", err)
	}
	if err := addReadColumn(context.Background(), db); err != nil {
		_ = db.Close()
		return nil, err
	}
	for _, stmt := range []string{claimSchema, claimIndexSchema, scheduleTableSchema, scheduleIndexSchema} {
		if _, err := db.ExecContext(context.Background(), stmt); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("create slug claims: %w", err)
		}
	}
	// ADR 0056. No backfill: nothing wrote translations before these columns existed.
	for _, table := range []string{"records.live_translations", "revisions.translations", "revisions.author", "records.updated_at", "records.updated_by", "records.review", "records.schedule", "revisions.schedule"} {
		if err := addTextColumn(context.Background(), db, table); err != nil {
			_ = db.Close()
			return nil, err
		}
	}
	return &Store{db: db}, nil
}

// addTextColumn adds a nullable TEXT column, named "table.column", unless the table has it.
func addTextColumn(ctx context.Context, db *sql.DB, name string) error {
	table, column, _ := strings.Cut(name, ".")
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name = ?`, table, column).Scan(&n); err != nil {
		return fmt.Errorf("inspect %s: %w", table, err)
	}
	if n > 0 {
		return nil
	}
	// The names come from the list above, never from input.
	if _, err := db.ExecContext(ctx, "ALTER TABLE "+table+" ADD COLUMN "+column+" TEXT"); err != nil {
		return fmt.Errorf("add %s: %w", name, err)
	}
	return nil
}

// Close releases the database.
func (s *Store) Close() error {
	return s.db.Close()
}

// Insert implements content.Repository. IDs are random, so they stay unique across restarts.
func (s *Store) Insert(ctx context.Context, rec content.Record) (content.Record, error) {
	return s.insert(ctx, rec, false)
}

// InsertSingleton implements content.Repository. The count and the insert share a transaction.
func (s *Store) InsertSingleton(ctx context.Context, rec content.Record) (content.Record, error) {
	return s.insert(ctx, rec, true)
}

func (s *Store) insert(ctx context.Context, rec content.Record, singleton bool) (content.Record, error) {
	content.Stamp(ctx, &rec)
	id, err := newID()
	if err != nil {
		return content.Record{}, err
	}
	data, err := json.Marshal(rec.Data)
	if err != nil {
		return content.Record{}, fmt.Errorf("encode data: %w", err)
	}
	live, err := liveJSON(rec.Live)
	if err != nil {
		return content.Record{}, err
	}
	translations, err := nullTranslations(rec.Translations)
	if err != nil {
		return content.Record{}, err
	}
	liveTr, err := nullTranslations(rec.LiveTranslations)
	if err != nil {
		return content.Record{}, err
	}
	scheduleStr, schErr := scheduleJSON(rec.Schedule)
	if schErr != nil {
		return content.Record{}, schErr
	}
	review, err := reviewJSON(rec.Review)
	if err != nil {
		return content.Record{}, err
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return content.Record{}, fmt.Errorf("begin insert: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if singleton {
		var n int
		if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM records WHERE type = ?`, rec.Type).Scan(&n); err != nil {
			return content.Record{}, fmt.Errorf("count singleton: %w", err)
		}
		if n > 0 {
			return content.Record{}, content.ErrSingletonExists
		}
	}
	rec.ID = id
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO records (type, id, published, data, created_by, live, first_published_at, last_published_at, deleted_at, translations, live_translations, updated_at, updated_by, review, schedule) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		rec.Type, id, boolToInt(rec.Published), string(data), rec.CreatedBy, live,
		nullTime(rec.FirstPublishedAt), nullTime(rec.LastPublishedAt), nullTime(rec.DeletedAt), translations, liveTr, nullTime(rec.UpdatedAt), rec.UpdatedBy, review, scheduleStr); err != nil {
		return content.Record{}, fmt.Errorf("insert record: %w", err)
	}
	if err := claimRows(ctx, tx, rec.Type, id, rec.Claims); err != nil {
		return content.Record{}, err
	}
	if err := appendRevision(ctx, tx, rec.Type, id, 1, rec.Published, rec.Published, string(data), translations, scheduleStr); err != nil {
		return content.Record{}, err
	}
	if err := syncScheduleTx(ctx, tx, rec); err != nil {
		return content.Record{}, err
	}
	if rec.PublicSync != nil {
		if err := putPublicSyncTx(ctx, tx, *rec.PublicSync); err != nil {
			return content.Record{}, fmt.Errorf("record public sync job: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return content.Record{}, fmt.Errorf("commit insert: %w", err)
	}
	rec.ID = id
	rec.PublicSync = nil
	return rec, nil
}

// Update implements content.Repository. It appends a revision in the same transaction.
func (s *Store) Update(ctx context.Context, rec content.Record) error {
	content.Stamp(ctx, &rec)
	data, err := json.Marshal(rec.Data)
	if err != nil {
		return fmt.Errorf("encode data: %w", err)
	}
	live, err := liveJSON(rec.Live)
	if err != nil {
		return err
	}
	translations, err := nullTranslations(rec.Translations)
	if err != nil {
		return err
	}
	liveTr, err := nullTranslations(rec.LiveTranslations)
	if err != nil {
		return err
	}
	review, err := reviewJSON(rec.Review)
	if err != nil {
		return err
	}
	scheduleStr, schErr := scheduleJSON(rec.Schedule)
	if schErr != nil {
		return schErr
	}
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin update: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	var wasLive int
	var lastPub sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT published, last_published_at FROM records WHERE type = ? AND id = ?`,
		rec.Type, rec.ID).Scan(&wasLive, &lastPub)
	if errors.Is(err, sql.ErrNoRows) {
		return content.ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("read record before update: %w", err)
	}
	prev := content.Record{Published: wasLive != 0, LastPublishedAt: parseNullTime(lastPub)}
	res, err := tx.ExecContext(ctx,
		`UPDATE records SET published = ?, data = ?, live = ?, first_published_at = ?, last_published_at = ?, deleted_at = ?, translations = ?, live_translations = ?, updated_at = ?, updated_by = ?, review = ?, schedule = ? WHERE type = ? AND id = ?`,
		boolToInt(rec.Published), string(data), live,
		nullTime(rec.FirstPublishedAt), nullTime(rec.LastPublishedAt), nullTime(rec.DeletedAt),
		translations, liveTr, nullTime(rec.UpdatedAt), rec.UpdatedBy, review, scheduleStr, rec.Type, rec.ID)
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
	if rec.Claims != nil {
		if _, derr := tx.ExecContext(ctx, `DELETE FROM slug_claims WHERE type = ? AND record_id = ?`, rec.Type, rec.ID); derr != nil {
			return fmt.Errorf("release slug claims: %w", derr)
		}
		if err = claimRows(ctx, tx, rec.Type, rec.ID, rec.Claims); err != nil {
			return err
		}
	}
	var last int
	err = tx.QueryRowContext(ctx, `SELECT MAX(seq) FROM revisions WHERE type = ? AND id = ?`, rec.Type, rec.ID).Scan(&last)
	if err != nil {
		return fmt.Errorf("read latest revision: %w", err)
	}
	publication := content.Publishes(prev, rec)
	if err := appendRevision(ctx, tx, rec.Type, rec.ID, last+1, rec.Published, publication, string(data), translations, scheduleStr); err != nil {
		return err
	}
	if err := syncScheduleTx(ctx, tx, rec); err != nil {
		return err
	}
	if rec.PublicSync != nil {
		if err := putPublicSyncTx(ctx, tx, *rec.PublicSync); err != nil {
			return fmt.Errorf("record public sync job: %w", err)
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit update: %w", err)
	}
	return nil
}

// Get implements content.Repository.
func (s *Store) Get(ctx context.Context, typ, id string) (content.Record, error) {
	var published int
	var data, owner string
	var live, firstPub, lastPub, deleted, translations, liveTr, updated, updatedBy, review, schedule sql.NullString
	err := s.db.QueryRowContext(ctx,
		`SELECT published, data, created_by, live, first_published_at, last_published_at, deleted_at, translations, live_translations, updated_at, updated_by, review, schedule FROM records WHERE type = ? AND id = ?`, typ, id).
		Scan(&published, &data, &owner, &live, &firstPub, &lastPub, &deleted, &translations, &liveTr, &updated, &updatedBy, &review, &schedule)
	if errors.Is(err, sql.ErrNoRows) {
		return content.Record{}, content.ErrNotFound
	}
	if err != nil {
		return content.Record{}, fmt.Errorf("get record: %w", err)
	}
	rec, err := decode(id, typ, published, data, owner, live, firstPub, lastPub, deleted, translations, liveTr)
	rec.UpdatedAt, rec.UpdatedBy = parseNullTime(updated), updatedBy.String
	if err == nil {
		rec.Review, err = parseReview(review)
	}
	if err == nil {
		rec.Schedule, err = parseScheduleJSON(schedule)
	}
	return rec, err
}

// List implements content.Repository.
func (s *Store) List(ctx context.Context, typ string) ([]content.Record, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, published, data, created_by, live, first_published_at, last_published_at, deleted_at, translations, live_translations, updated_at, updated_by, review, schedule FROM records WHERE type = ? ORDER BY id`, typ)
	if err != nil {
		return nil, fmt.Errorf("list records: %w", err)
	}
	return scanRecords(rows, typ)
}

// decode turns a stored row into a record. Numbers come back as float64, the JSON default.
func decode(id, typ string, published int, data, owner string, live, firstPub, lastPub, deleted, translations, liveTr sql.NullString) (content.Record, error) {
	var m map[string]any
	if err := json.Unmarshal([]byte(data), &m); err != nil {
		return content.Record{}, fmt.Errorf("decode record %s: %w", id, err)
	}
	rec := content.Record{
		ID:               id,
		Type:             typ,
		Published:        published != 0,
		Data:             m,
		CreatedBy:        owner,
		FirstPublishedAt: parseNullTime(firstPub),
		LastPublishedAt:  parseNullTime(lastPub),
		DeletedAt:        parseNullTime(deleted),
	}
	if live.Valid {
		if err := json.Unmarshal([]byte(live.String), &rec.Live); err != nil {
			return content.Record{}, fmt.Errorf("decode live version of %s: %w", id, err)
		}
	}
	if translations.Valid && translations.String != "" {
		if err := json.Unmarshal([]byte(translations.String), &rec.Translations); err != nil {
			return content.Record{}, fmt.Errorf("decode translations of %s: %w", id, err)
		}
	}
	if liveTr.Valid && liveTr.String != "" {
		if err := json.Unmarshal([]byte(liveTr.String), &rec.LiveTranslations); err != nil {
			return content.Record{}, fmt.Errorf("decode live translations of %s: %w", id, err)
		}
	}
	return rec, nil
}

func nullTranslations(tr map[string]map[string]any) (sql.NullString, error) {
	if len(tr) == 0 {
		return sql.NullString{}, nil
	}
	b, err := json.Marshal(tr)
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode translations: %w", err)
	}
	return sql.NullString{String: string(b), Valid: true}, nil
}

func addTranslationsColumn(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('records') WHERE name = 'translations'`).Scan(&n); err != nil {
		return fmt.Errorf("inspect records for translations: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE records ADD COLUMN translations TEXT`); err != nil {
		return fmt.Errorf("add translations: %w", err)
	}
	return nil
}

func nullTime(t *time.Time) sql.NullString {
	if t == nil {
		return sql.NullString{}
	}
	return sql.NullString{String: t.UTC().Format(time.RFC3339Nano), Valid: true}
}

func parseNullTime(ns sql.NullString) *time.Time {
	if !ns.Valid || ns.String == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, ns.String)
	if err != nil {
		return nil
	}
	u := t.UTC()
	return &u
}

// addLifecycleColumns adds publication and soft-delete timestamps to existing databases.
func addLifecycleColumns(ctx context.Context, db *sql.DB) error {
	for _, col := range []string{"first_published_at", "last_published_at", "deleted_at"} {
		var n int
		if err := db.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM pragma_table_info('records') WHERE name = ?`, col).Scan(&n); err != nil {
			return fmt.Errorf("inspect records for %s: %w", col, err)
		}
		if n > 0 {
			continue
		}
		if _, err := db.ExecContext(ctx, `ALTER TABLE records ADD COLUMN `+col+` TEXT`); err != nil {
			return fmt.Errorf("add %s: %w", col, err)
		}
	}
	return nil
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

// Revisions implements content.Repository.
func (s *Store) Revisions(ctx context.Context, typ, id string) ([]content.Revision, error) {
	var exists int
	err := s.db.QueryRowContext(ctx, `SELECT 1 FROM records WHERE type = ? AND id = ?`, typ, id).Scan(&exists)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, content.ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("check record: %w", err)
	}
	rows, err := s.db.QueryContext(ctx,
		`SELECT seq, published, publication, data, created_at, translations, author, schedule FROM revisions WHERE type = ? AND id = ? ORDER BY seq`, typ, id)
	if err != nil {
		return nil, fmt.Errorf("list revisions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []content.Revision
	for rows.Next() {
		var rv content.Revision
		var published, publication int
		var data, created string
		var tr, author, schedule sql.NullString
		if err := rows.Scan(&rv.Seq, &published, &publication, &data, &created, &tr, &author, &schedule); err != nil {
			return nil, fmt.Errorf("scan revision: %w", err)
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(data), &m); err != nil {
			return nil, fmt.Errorf("decode revision %d: %w", rv.Seq, err)
		}
		if tr.Valid {
			if err := json.Unmarshal([]byte(tr.String), &rv.Translations); err != nil {
				return nil, fmt.Errorf("decode translations of revision %d: %w", rv.Seq, err)
			}
		}
		at, err := time.Parse(time.RFC3339Nano, created)
		if err != nil {
			return nil, fmt.Errorf("parse revision time: %w", err)
		}
		rv.Published, rv.Publication, rv.Data, rv.CreatedAt = published != 0, publication != 0, m, at
		rv.Author = author.String
		if rv.Schedule, err = parseScheduleJSON(schedule); err != nil {
			return nil, err
		}
		out = append(out, rv)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list revisions: %w", err)
	}
	return out, nil
}

// appendRevision writes one revision and then applies the retention bound (ADR 0011).
func appendRevision(ctx context.Context, tx *sql.Tx, typ, id string, seq int, published, publication bool, data string, translations, schedule sql.NullString) error {
	if _, err := tx.ExecContext(ctx,
		`INSERT INTO revisions (type, id, seq, published, publication, data, created_at, translations, author, schedule) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		typ, id, seq, boolToInt(published), boolToInt(publication), data, time.Now().UTC().Format(time.RFC3339Nano), translations, content.Actor(ctx), schedule); err != nil {
		return fmt.Errorf("insert revision: %w", err)
	}
	return pruneRevisions(ctx, tx, typ, id)
}

func pruneRevisions(ctx context.Context, tx *sql.Tx, typ, id string) error {
	rows, err := tx.QueryContext(ctx, `SELECT seq, publication FROM revisions WHERE type = ? AND id = ? ORDER BY seq`, typ, id)
	if err != nil {
		return fmt.Errorf("list revisions for pruning: %w", err)
	}
	var seqs []int
	var published []bool
	for rows.Next() {
		var seq, publication int
		if err := rows.Scan(&seq, &publication); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan revision for pruning: %w", err)
		}
		seqs = append(seqs, seq)
		published = append(published, publication != 0)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("list revisions for pruning: %w", err)
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close revision rows: %w", err)
	}
	for _, i := range content.PrunePlan(published) {
		if _, err := tx.ExecContext(ctx,
			`DELETE FROM revisions WHERE type = ? AND id = ? AND seq = ?`, typ, id, seqs[i]); err != nil {
			return fmt.Errorf("prune revision: %w", err)
		}
	}
	return nil
}

// addUserEmailColumn adds the e-mail column to databases created before ADR 0047. Existing users have none.
func addUserEmailColumn(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name = 'email'`).Scan(&n); err != nil {
		return fmt.Errorf("inspect users: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE users ADD COLUMN email TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add email: %w", err)
	}
	return nil
}

// addLiveColumn adds records.live to databases created before it existed. Rows already published
// are backfilled with their data: that is what the public saw before the live version existed.
func addLiveColumn(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('records') WHERE name = 'live'`).Scan(&n); err != nil {
		return fmt.Errorf("inspect records: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE records ADD COLUMN live TEXT`); err != nil {
		return fmt.Errorf("add live: %w", err)
	}
	if _, err := db.ExecContext(ctx, `UPDATE records SET live = data WHERE published = 1 AND live IS NULL`); err != nil {
		return fmt.Errorf("backfill live versions: %w", err)
	}
	return nil
}

// liveJSON encodes a live version for storage. A nil version is stored as NULL, which means not public.
func liveJSON(m map[string]any) (sql.NullString, error) {
	if m == nil {
		return sql.NullString{}, nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode live version: %w", err)
	}
	return sql.NullString{String: string(b), Valid: true}, nil
}

// addOwnerColumn adds records.created_by to databases created before it existed.
func addOwnerColumn(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx,
		`SELECT COUNT(*) FROM pragma_table_info('records') WHERE name = 'created_by'`).Scan(&n); err != nil {
		return fmt.Errorf("inspect records: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE records ADD COLUMN created_by TEXT NOT NULL DEFAULT ''`); err != nil {
		return fmt.Errorf("add created_by: %w", err)
	}
	return nil
}

// Delete implements content.Repository. The record and its revisions go in one transaction.
func (s *Store) Delete(ctx context.Context, typ, id string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin delete: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	res, err := tx.ExecContext(ctx, `DELETE FROM records WHERE type = ? AND id = ?`, typ, id)
	if err != nil {
		return fmt.Errorf("delete record: %w", err)
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return content.ErrNotFound
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM revisions WHERE type = ? AND id = ?`, typ, id); err != nil {
		return fmt.Errorf("delete revisions: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM slug_claims WHERE type = ? AND record_id = ?`, typ, id); err != nil {
		return fmt.Errorf("release slug claims: %w", err)
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM schedules WHERE type = ? AND id = ?`, typ, id); err != nil {
		return fmt.Errorf("delete schedule index row: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit delete: %w", err)
	}
	return nil
}

// SetSlugClaims implements content.Repository. The old claims are replaced in one transaction.
// Each new claim is an insert that does nothing when the value is held, and a held value rolls
// the whole change back, so the record keeps the claims it had.
func (s *Store) SetSlugClaims(ctx context.Context, typ, id string, claims map[string]string) error {
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin slug claims: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `DELETE FROM slug_claims WHERE type = ? AND record_id = ?`, typ, id); err != nil {
		return fmt.Errorf("release slug claims: %w", err)
	}
	for field, value := range claims {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO slug_claims (type, field, value, record_id) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			typ, field, value, id)
		if err != nil {
			return fmt.Errorf("claim slug: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return &content.SlugClaimedError{Field: field}
		}
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit slug claims: %w", err)
	}
	return nil
}

// SlugOwner implements content.Repository.
func (s *Store) SlugOwner(ctx context.Context, typ, field, value string) (string, error) {
	var id string
	err := s.db.QueryRowContext(ctx, `SELECT record_id FROM slug_claims WHERE type = ? AND field = ? AND value = ?`, typ, field, value).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", content.ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find slug owner: %w", err)
	}
	return id, nil
}

// claimRows inserts the claims of record id inside tx. A value another record holds makes the claim fail with
// a SlugClaimedError, and the caller's transaction then rolls back with the record write.
func claimRows(ctx context.Context, tx *sql.Tx, typ, id string, claims map[string]string) error {
	for _, field := range slices.Sorted(maps.Keys(claims)) {
		res, err := tx.ExecContext(ctx,
			`INSERT INTO slug_claims (type, field, value, record_id) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			typ, field, claims[field], id)
		if err != nil {
			return fmt.Errorf("claim slug: %w", err)
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return &content.SlugClaimedError{Field: field}
		}
	}
	return nil
}

// reviewJSON stores a review as text, or nothing when the record has none.
func reviewJSON(r *content.Review) (sql.NullString, error) {
	if r == nil {
		return sql.NullString{}, nil
	}
	body, err := json.Marshal(r)
	if err != nil {
		return sql.NullString{}, fmt.Errorf("encode review: %w", err)
	}
	return sql.NullString{String: string(body), Valid: true}, nil
}

func parseReview(text sql.NullString) (*content.Review, error) {
	if !text.Valid {
		return nil, nil
	}
	var r content.Review
	if err := json.Unmarshal([]byte(text.String), &r); err != nil {
		return nil, fmt.Errorf("decode review: %w", err)
	}
	return &r, nil
}
