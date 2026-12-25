package sqlitestore

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/forms"
)

// submissionSchema keeps form submissions apart from content (ADR 0044). The index lists one form by
// time without reading the others.
const submissionSchema = `CREATE TABLE IF NOT EXISTS submissions (
	id TEXT PRIMARY KEY, form TEXT NOT NULL, created_at INTEGER NOT NULL, data TEXT NOT NULL);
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
		`SELECT id, created_at, data FROM submissions WHERE form = ? ORDER BY created_at DESC, rowid DESC`, form)
	if err != nil {
		return nil, fmt.Errorf("list submissions: %w", err)
	}
	defer func() { _ = rows.Close() }()
	var out []forms.Submission
	for rows.Next() {
		sub := forms.Submission{Form: form}
		var at int64
		var data string
		if err := rows.Scan(&sub.ID, &at, &data); err != nil {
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
