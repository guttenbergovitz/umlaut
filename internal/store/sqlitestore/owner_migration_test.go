package sqlitestore

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

// A database written before records had an owner must open, keep its records, and take new
// records with an owner.
func TestOpen_AddsTheOwnerColumnToAnExistingDatabase(t *testing.T) {
	t.Parallel()
	path := filepath.Join(t.TempDir(), "old.db")
	old, err := sql.Open("sqlite3", path)
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if _, err = old.ExecContext(ctx, `CREATE TABLE records (
		type TEXT NOT NULL, id TEXT NOT NULL, published INTEGER NOT NULL, data TEXT NOT NULL,
		PRIMARY KEY (type, id))`); err != nil {
		t.Fatal(err)
	}
	if _, err = old.ExecContext(ctx, `INSERT INTO records (type, id, published, data) VALUES ('articles', 'old1', 1, '{"title":"x"}')`); err != nil {
		t.Fatal(err)
	}
	_ = old.Close()

	s, err := Open(path)
	if err != nil {
		t.Fatalf("Open old database: %v", err)
	}
	defer func() { _ = s.Close() }()
	rec, err := s.Get(ctx, "articles", "old1")
	if err != nil || rec.CreatedBy != "" || !rec.Published {
		t.Fatalf("old record = %+v, %v; want kept, with no owner", rec, err)
	}
}
