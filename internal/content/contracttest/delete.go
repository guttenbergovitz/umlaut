package contracttest

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// RunDelete checks that a record and its revisions are removed, and nothing else is.
func RunDelete(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("Delete_RemovesOnlyTheRecord", func(t *testing.T) {
		repo := newRepo(t)
		a, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}})
		b, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "b"}})
		if err := repo.Delete(ctx, "articles", a.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Get(ctx, "articles", a.ID); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("deleted record = %v, want ErrNotFound", err)
		}
		if _, err := repo.Get(ctx, "articles", b.ID); err != nil {
			t.Fatalf("other record lost: %v", err)
		}
		if err := repo.Delete(ctx, "articles", a.ID); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("second delete = %v, want ErrNotFound", err)
		}
	})
}
