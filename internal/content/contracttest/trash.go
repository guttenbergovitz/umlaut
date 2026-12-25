package contracttest

import (
	"context"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// runTrash checks that a match can leave trashed records out while List still returns them.
func runTrash(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()
	t.Run("Trash_ListKeepsItAndMatchCanSkipIt", func(t *testing.T) {
		repo := newRepo(t)
		kept, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}})
		gone, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "b"}})
		at := time.Now().UTC()
		gone.DeletedAt = &at
		if err := repo.Update(ctx, gone); err != nil {
			t.Fatal(err)
		}
		all, err := repo.List(ctx, "articles")
		if err != nil || len(all) != 2 {
			t.Fatalf("List = %d records, %v; want both", len(all), err)
		}
		pr, ok := repo.(content.PatternRepository)
		if !ok {
			return
		}
		rows, err := pr.ListMatching(ctx, "articles", content.Match{SortField: "id", Limit: 10, SkipDeleted: true})
		if err != nil || len(rows) != 1 || rows[0].ID != kept.ID {
			t.Fatalf("ListMatching = %v, %v; want only the kept record", rows, err)
		}
	})
}
