package contracttest

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// runAtomicClaims checks that slug claims are stored with their record. A refused claim must leave no record and
// no change behind, and concurrent creates with one claim must store exactly one record.
func runAtomicClaims(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("AtomicClaims_RefusedInsertStoresNothing", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}, Claims: map[string]string{"slug": "a"}}); err != nil {
			t.Fatal(err)
		}
		_, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}, Claims: map[string]string{"slug": "a"}})
		if !errors.Is(err, content.ErrSlugClaimed) {
			t.Fatalf("second insert error = %v, want ErrSlugClaimed", err)
		}
		recs, err := repo.List(ctx, "articles")
		if err != nil {
			t.Fatal(err)
		}
		if len(recs) != 1 {
			t.Fatalf("refused insert left %d records, want 1", len(recs))
		}
	})

	t.Run("AtomicClaims_RefusedUpdateChangesNothing", func(t *testing.T) {
		repo := newRepo(t)
		held, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}, Claims: map[string]string{"slug": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		_ = held
		mine, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "b"}, Claims: map[string]string{"slug": "b"}})
		if err != nil {
			t.Fatal(err)
		}
		mine.Data = map[string]any{"slug": "a"}
		mine.Claims = map[string]string{"slug": "a"}
		if err = repo.Update(ctx, mine); !errors.Is(err, content.ErrSlugClaimed) {
			t.Fatalf("update error = %v, want ErrSlugClaimed", err)
		}
		got, err := repo.Get(ctx, "articles", mine.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Data["slug"] != "b" {
			t.Fatalf("refused update changed the record to %v", got.Data["slug"])
		}
		// "b" must still be held by this record: a new record cannot take it.
		_, err = repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "b"}, Claims: map[string]string{"slug": "b"}})
		if !errors.Is(err, content.ErrSlugClaimed) {
			t.Fatalf("claim on b after refused update: insert error = %v, want ErrSlugClaimed", err)
		}
	})

	t.Run("AtomicClaims_ConcurrentCreatesStoreOneRecord", func(t *testing.T) {
		repo := newRepo(t)
		const n = 8
		var wg sync.WaitGroup
		var mu sync.Mutex
		won := 0
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				_, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "same"}, Claims: map[string]string{"slug": "same"}})
				if err == nil {
					mu.Lock()
					won++
					mu.Unlock()
				} else if !errors.Is(err, content.ErrSlugClaimed) {
					t.Errorf("insert error = %v, want nil or ErrSlugClaimed", err)
				}
			}()
		}
		wg.Wait()
		recs, err := repo.List(ctx, "articles")
		if err != nil {
			t.Fatal(err)
		}
		if won != 1 || len(recs) != 1 {
			t.Fatalf("winners = %d, stored records = %d; want exactly one of each", won, len(recs))
		}
	})
}
