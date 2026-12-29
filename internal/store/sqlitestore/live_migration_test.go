package sqlitestore

import (
	"path/filepath"
	"testing"
)

// A database written before the live column existed gets it on open. Rows that were published
// are backfilled with their data, because that is what the public saw; drafts get no live version.
func TestOpen_BackfillsLiveVersionsOfPublishedRecords(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	path := filepath.Join(t.TempDir(), "umlaut.db")

	s, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.db.ExecContext(ctx, `ALTER TABLE records DROP COLUMN live`); err != nil {
		t.Fatal(err)
	}
	for _, row := range []string{
		`INSERT INTO records (type, id, published, data, created_by) VALUES ('articles', 'pub', 1, '{"title":"Old"}', '')`,
		`INSERT INTO records (type, id, published, data, created_by) VALUES ('articles', 'draft', 0, '{"title":"Draft"}', '')`,
	} {
		if _, err = s.db.ExecContext(ctx, row); err != nil {
			t.Fatal(err)
		}
	}
	if err = s.Close(); err != nil {
		t.Fatal(err)
	}

	reopened, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = reopened.Close() }()

	pub, err := reopened.Get(ctx, "articles", "pub")
	if err != nil {
		t.Fatal(err)
	}
	if pub.Live["title"] != "Old" {
		t.Errorf("published row live = %v, want its data backfilled", pub.Live)
	}
	draft, err := reopened.Get(ctx, "articles", "draft")
	if err != nil {
		t.Fatal(err)
	}
	if draft.Live != nil {
		t.Errorf("draft row live = %v, want none", draft.Live)
	}
}
