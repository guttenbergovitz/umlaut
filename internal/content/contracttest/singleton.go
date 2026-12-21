package contracttest

import (
	"context"
	"errors"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// RunSingleton checks that a singleton type holds at most one record, enforced by storage.
func RunSingleton(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("Singleton_AtMostOneRecord", func(t *testing.T) {
		repo := newRepo(t)
		first, err := repo.InsertSingleton(ctx, content.Record{Type: "settings", Data: map[string]any{"title": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		_, err = repo.InsertSingleton(ctx, content.Record{Type: "settings", Data: map[string]any{"title": "b"}})
		if !errors.Is(err, content.ErrSingletonExists) {
			t.Fatalf("second singleton = %v, want ErrSingletonExists", err)
		}
		got, err := repo.List(ctx, "settings")
		if err != nil || len(got) != 1 || got[0].ID != first.ID {
			t.Fatalf("records = %+v, %v; want only the first", got, err)
		}
	})
}
