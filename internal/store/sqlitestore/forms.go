package sqlitestore

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/forms"
)

// submissionSchema keeps form submissions apart from content (ADR 0044). The index lists one form by
// time without reading the others.
const submissionSchema = `CREATE TABLE IF NOT EXISTS submissions (
	id TEXT PRIMARY KEY, form TEXT NOT NULL, created_at INTEGER NOT NULL, data TEXT NOT NULL, read INTEGER NOT NULL DEFAULT 0);
CREATE INDEX IF NOT EXISTS submissions_by_form ON submissions (form, created_at)`

// Forms returns the submission store in the same database.
func (s *Store) Forms() forms.Store { return submissions{s} }

type submissions struct{ s *Store }

func (f submissions) Add(ctx context.Context, sub forms.Submission) (forms.Submission, error) {
	data, err := json.Marshal(sub.Data)
	if err != nil {
		return forms.Submission{}, fmt.Errorf("encode submission: %w", err)
	}
	sub.ID = rand.Text()
	if _, err := f.s.db.ExecContext(ctx, `INSERT INTO submissions (id, form, created_at, data) VALUES (?, ?, ?, ?)`,
		sub.ID, sub.Form, sub.CreatedAt.UnixNano(), string(data)); err != nil {
		return forms.Submission{}, fmt.Errorf("store submission: %w", err)
	}
	return sub, nil
}

func (f submissions) List(ctx context.Context, form string) ([]forms.Submission, error) {
	rows, err := f.s.db.QueryContext(ctx,
		`SELECT id, created_at, data, read FROM submissions WHERE form = ? ORDER BY created_at DESC, rowid DESC`, form)
	if err != nil {
		return nil, fmt.Errorf("list submissions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []forms.Submission
	for rows.Next() {
		sub := forms.Submission{Form: form}
		var at int64
		var data string
		if err := rows.Scan(&sub.ID, &at, &data, &sub.Read); err != nil {
			return nil, fmt.Errorf("read submission: %w", err)
		}
		sub.CreatedAt = time.Unix(0, at).UTC()
		if err := json.Unmarshal([]byte(data), &sub.Data); err != nil {
			return nil, fmt.Errorf("decode submission %s: %w", sub.ID, err)
		}
		out = append(out, sub)
	}
	return out, rows.Err()
}

func (f submissions) Purge(ctx context.Context, form string, before time.Time) error {
	if _, err := f.s.db.ExecContext(ctx, `DELETE FROM submissions WHERE form = ? AND created_at < ?`, form, before.UnixNano()); err != nil {
		return fmt.Errorf("remove old submissions: %w", err)
	}
	return nil
}

// addReadColumn brings a submissions table made by v0.26.0 up to date.
func addReadColumn(ctx context.Context, db *sql.DB) error {
	var n int
	if err := db.QueryRowContext(ctx, `SELECT COUNT(*) FROM pragma_table_info('submissions') WHERE name = 'read'`).Scan(&n); err != nil {
		return fmt.Errorf("inspect submissions: %w", err)
	}
	if n > 0 {
		return nil
	}
	if _, err := db.ExecContext(ctx, `ALTER TABLE submissions ADD COLUMN read INTEGER NOT NULL DEFAULT 0`); err != nil {
		return fmt.Errorf("add submissions.read: %w", err)
	}
	return nil
}

func (f submissions) SetRead(ctx context.Context, form, id string, read bool) error {
	return f.one(f.s.db.ExecContext(ctx, `UPDATE submissions SET read = ? WHERE form = ? AND id = ?`, read, form, id))
}

func (f submissions) Delete(ctx context.Context, form, id string) error {
	return f.one(f.s.db.ExecContext(ctx, `DELETE FROM submissions WHERE form = ? AND id = ?`, form, id))
}

// one reports a change that found no row.
func (submissions) one(res sql.Result, err error) error {
	if err != nil {
		return fmt.Errorf("change submission: %w", err)
	}
	if n, err := res.RowsAffected(); err != nil || n == 0 {
		return forms.ErrNotFound
	}
	return nil
}
