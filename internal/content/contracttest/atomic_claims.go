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

	t.Run("AtomicClaims_ConcurrentUpdatesOnlyOneWinner", func(t *testing.T) {
		runConcurrentUpdateClaims(t, newRepo(t))
	})
	t.Run("AtomicClaims_EmptyClaimsReleasePreviousClaims", func(t *testing.T) {
		runEmptyClaimsRelease(t, newRepo(t))
	})
}

// Concurrent updates moving distinct records onto one slug store exactly one winner: the losers keep
// both their previous data and their previous claims.
func runConcurrentUpdateClaims(t *testing.T, repo content.Repository) {
	t.Helper()
	ctx := context.Background()
	const n = 8
	recs := make([]content.Record, n)
	for i := 0; i < n; i++ {
		slug := string(rune('a'+i)) + "-orig"
		r, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": slug}, Claims: map[string]string{"slug": slug}})
		if err != nil {
			t.Fatal(err)
		}
		recs[i] = r
	}
	var wg sync.WaitGroup
	results := make([]error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			r := recs[i]
			r.Data = map[string]any{"slug": "contested"}
			r.Claims = map[string]string{"slug": "contested"}
			results[i] = repo.Update(ctx, r)
		}(i)
	}
	wg.Wait()
	won := 0
	for i, err := range results {
		if err == nil {
			won++
			got, gerr := repo.Get(ctx, "articles", recs[i].ID)
			if gerr != nil || got.Data["slug"] != "contested" {
				t.Errorf("winner %d record not updated: %v %v", i, got.Data, gerr)
			}
			continue
		}
		if !errors.Is(err, content.ErrSlugClaimed) {
			t.Errorf("loser %d update error = %v, want ErrSlugClaimed", i, err)
		}
		wantOrig := string(rune('a'+i)) + "-orig"
		got, gerr := repo.Get(ctx, "articles", recs[i].ID)
		if gerr != nil || got.Data["slug"] != wantOrig {
			t.Errorf("loser %d record changed: %v %v", i, got.Data, gerr)
		}
		// Loser's original claim must still be held by it.
		_, ierr := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": wantOrig}, Claims: map[string]string{"slug": wantOrig}})
		if !errors.Is(ierr, content.ErrSlugClaimed) {
			t.Errorf("loser %d lost its original claim %s: insert err = %v", i, wantOrig, ierr)
		}
	}
	if won != 1 {
		t.Fatalf("winners = %d, want exactly 1", won)
	}
}

func runEmptyClaimsRelease(t *testing.T, repo content.Repository) {
	t.Helper()
	ctx := context.Background()
	a, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "held"}, Claims: map[string]string{"slug": "held"}})
	if err != nil {
		t.Fatal(err)
	}
	a.Data = map[string]any{"slug": ""}
	a.Claims = map[string]string{}
	if err = repo.Update(ctx, a); err != nil {
		t.Fatalf("update clearing claims: %v", err)
	}
	if _, err = repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "held"}, Claims: map[string]string{"slug": "held"}}); err != nil {
		t.Fatalf("claim of a released value after empty claims update = %v, want free", err)
	}
}

func init() {
}
