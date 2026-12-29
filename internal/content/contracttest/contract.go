// Package contracttest holds the tests that every content.Repository must pass (ADR 0005).
// Each backend calls Run with a constructor for a fresh, empty repository.
package contracttest

import (
	"context"
	"errors"
	"reflect"
	"sync"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// Run checks the repository contract against repositories returned by newRepo.
func Run(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()

	runAtomicClaims(t, newRepo)
	runTrash(t, newRepo)
	runBySlug(t, newRepo)

	t.Run("Insert_AssignsAnIDAndReturnsTheRecord", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Hi"}})
		if err != nil {
			t.Fatalf("Insert error = %v", err)
		}
		if rec.ID == "" || rec.Type != "articles" || rec.Published {
			t.Fatalf("Insert returned %+v, want an ID, the type, and an unpublished record", rec)
		}
	})

	t.Run("Update_RoundTripsTheLiveVersion", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Draft"}})
		if err != nil {
			t.Fatal(err)
		}
		rec.Published = true
		rec.Live = map[string]any{"title": "Live"}
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Live["title"] != "Live" || got.Data["title"] != "Draft" {
			t.Fatalf("Get returned live %v and draft %v, want Live and Draft", got.Live, got.Data)
		}
		rec.Published = false
		rec.Live = nil
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		got, err = repo.Get(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Live != nil {
			t.Fatalf("Get after unpublish returned live %v, want none", got.Live)
		}
	})

	t.Run("Translations_RoundTripWithLiveCopyAndRevisions", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(ctx, content.Record{
			Type: "articles", Data: map[string]any{"title": "Draft"},
			Translations: map[string]map[string]any{"pl": {"title": "Szkic"}},
		})
		if err != nil {
			t.Fatal(err)
		}
		rec.Published = true
		rec.Live = map[string]any{"title": "Live"}
		rec.LiveTranslations = map[string]map[string]any{"pl": {"title": "Publiczny"}}
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Translations["pl"]["title"] != "Szkic" || got.LiveTranslations["pl"]["title"] != "Publiczny" {
			t.Fatalf("Get returned draft %v and live %v translations", got.Translations, got.LiveTranslations)
		}
		revs, err := repo.Revisions(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(revs) != 2 || revs[0].Translations["pl"]["title"] != "Szkic" || revs[1].Translations["pl"]["title"] != "Szkic" {
			t.Fatalf("revisions do not hold the draft translations: %+v", revs)
		}
	})

	t.Run("Record_CarriesItsLastChange", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(content.WithActor(ctx, "mara"), content.Record{Type: "articles", Data: map[string]any{"title": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		first, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil || first.UpdatedAt == nil || first.UpdatedBy != "mara" {
			t.Fatalf("after insert: %v %q %v", first.UpdatedAt, first.UpdatedBy, err)
		}
		first.Data = map[string]any{"title": "b"}
		if err = repo.Update(content.WithActor(ctx, "rita"), first); err != nil {
			t.Fatal(err)
		}
		list, err := repo.List(ctx, "articles")
		if err != nil || len(list) != 1 || list[0].UpdatedBy != "rita" || list[0].UpdatedAt == nil || list[0].UpdatedAt.Before(*first.UpdatedAt) {
			t.Errorf("after update: %+v %v", list, err)
		}
	})

	t.Run("Record_CarriesItsReview", func(t *testing.T) {
		repo := newRepo(t)
		review := &content.Review{State: content.ReviewRejected, Digest: "d", RequestedBy: []string{"mara"}, DecidedBy: "rita", Note: "why", At: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)}
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}, Review: review})
		if err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil || !reflect.DeepEqual(got.Review, review) {
			t.Fatalf("after insert: %+v %v", got.Review, err)
		}
		got.Review = nil
		if err = repo.Update(ctx, got); err != nil {
			t.Fatal(err)
		}
		list, err := repo.List(ctx, "articles")
		if err != nil || len(list) != 1 || list[0].Review != nil {
			t.Errorf("after clearing: %+v %v", list, err)
		}
	})

	t.Run("Revisions_NameWhoWrote", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(content.WithActor(ctx, "mara"), content.Record{Type: "articles", Data: map[string]any{"title": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		rec.Data = map[string]any{"title": "b"}
		if err = repo.Update(content.WithActor(ctx, "rita"), rec); err != nil {
			t.Fatal(err)
		}
		rec.Data = map[string]any{"title": "c"}
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		revs, err := repo.Revisions(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(revs) != 3 || revs[0].Author != "mara" || revs[1].Author != "rita" || revs[2].Author != "" {
			t.Errorf("authors are wrong: %+v", revs)
		}
	})

	t.Run("Revisions_EveryPublishIsAPublication", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Draft"}})
		if err != nil {
			t.Fatal(err)
		}
		rec.Published = true
		for i := range 2 {
			at := time.Date(2026, 1, 1, i, 0, 0, 0, time.UTC)
			rec.LastPublishedAt = &at
			if err = repo.Update(ctx, rec); err != nil {
				t.Fatal(err)
			}
		}
		// A save of a published record is not a publish.
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		revs, err := repo.Revisions(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(revs) != 4 || !revs[1].Publication || !revs[2].Publication || revs[3].Publication {
			t.Fatalf("publication marks are wrong: %+v", revs)
		}
	})

	t.Run("Insert_IDsAreUnique", func(t *testing.T) {
		repo := newRepo(t)
		seen := map[string]bool{}
		for i := 0; i < 20; i++ {
			rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "x"}})
			if err != nil {
				t.Fatal(err)
			}
			if seen[rec.ID] {
				t.Fatalf("ID %q assigned twice", rec.ID)
			}
			seen[rec.ID] = true
		}
	})

	t.Run("Get_MissingRecordIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Get(ctx, "articles", "missing"); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("Get(missing) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Get_ReturnsTheInsertedRecord", func(t *testing.T) {
		repo := newRepo(t)
		ins, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Hi", "rating": 4.5}})
		got, err := repo.Get(ctx, "articles", ins.ID)
		if err != nil {
			t.Fatalf("Get error = %v", err)
		}
		if got.ID != ins.ID || got.Data["title"] != "Hi" || got.Data["rating"] != 4.5 {
			t.Fatalf("Get = %+v, want the inserted record", got)
		}
	})

	t.Run("Get_IsScopedByType", func(t *testing.T) {
		repo := newRepo(t)
		ins, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Hi"}})
		if _, err := repo.Get(ctx, "pages", ins.ID); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("Get under another type error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Update_ChangesTheStoredRecord", func(t *testing.T) {
		repo := newRepo(t)
		ins, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Old"}})
		ins.Published = true
		ins.Data["title"] = "New"
		if err := repo.Update(ctx, ins); err != nil {
			t.Fatalf("Update error = %v", err)
		}
		got, _ := repo.Get(ctx, "articles", ins.ID)
		if !got.Published || got.Data["title"] != "New" {
			t.Fatalf("after Update, Get = %+v, want published with the new title", got)
		}
	})

	t.Run("Update_MissingRecordIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		err := repo.Update(ctx, content.Record{ID: "missing", Type: "articles", Data: map[string]any{}})
		if !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("Update(missing) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("List_ReturnsOnlyTheRequestedType", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}}); err != nil {
			t.Fatal(err)
		}
		if _, err := repo.Insert(ctx, content.Record{Type: "pages", Data: map[string]any{"title": "p"}}); err != nil {
			t.Fatal(err)
		}
		got, err := repo.List(ctx, "articles")
		if err != nil {
			t.Fatalf("List error = %v", err)
		}
		if len(got) != 1 || got[0].Type != "articles" {
			t.Fatalf("List(articles) = %+v, want one article", got)
		}
	})

	t.Run("List_OrdersByID", func(t *testing.T) {
		repo := newRepo(t)
		for i := 0; i < 5; i++ {
			if _, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "x"}}); err != nil {
				t.Fatal(err)
			}
		}
		got, _ := repo.List(ctx, "articles")
		for i := 1; i < len(got); i++ {
			if got[i-1].ID >= got[i].ID {
				t.Fatalf("List not ordered by ID: %q before %q", got[i-1].ID, got[i].ID)
			}
		}
	})

	t.Run("Get_ReturnsACopy", func(t *testing.T) {
		repo := newRepo(t)
		ins, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "Original"}})
		got, _ := repo.Get(ctx, "articles", ins.ID)
		got.Data["title"] = "Changed by caller"
		again, _ := repo.Get(ctx, "articles", ins.ID)
		if again.Data["title"] != "Original" {
			t.Fatalf("stored title changed after the caller edited a returned map: %v", again.Data["title"])
		}
	})

	t.Run("Revisions_InsertWritesTheFirstRevision", func(t *testing.T) {
		repo := newRepo(t)
		ins, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "First"}})
		if err != nil {
			t.Fatal(err)
		}
		revs, err := repo.Revisions(ctx, "articles", ins.ID)
		if err != nil {
			t.Fatalf("Revisions error = %v", err)
		}
		if len(revs) != 1 || revs[0].Seq != 1 || revs[0].Data["title"] != "First" {
			t.Fatalf("Revisions after Insert = %+v, want one revision with seq 1", revs)
		}
	})

	t.Run("Revisions_UpdateAppendsAndNeverRewrites", func(t *testing.T) {
		repo := newRepo(t)
		ins, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "One"}})
		if err != nil {
			t.Fatal(err)
		}
		ins.Data["title"] = "Two"
		if err = repo.Update(ctx, ins); err != nil {
			t.Fatal(err)
		}
		revs, err := repo.Revisions(ctx, "articles", ins.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(revs) != 2 || revs[0].Data["title"] != "One" || revs[1].Data["title"] != "Two" {
			t.Fatalf("Revisions = %+v, want the old and the new title in order", revs)
		}
		if revs[0].Seq >= revs[1].Seq {
			t.Fatalf("sequence numbers not increasing: %d then %d", revs[0].Seq, revs[1].Seq)
		}
	})

	t.Run("Revisions_UnknownRecordIsNotFound", func(t *testing.T) {
		repo := newRepo(t)
		if _, err := repo.Revisions(ctx, "articles", "missing"); !errors.Is(err, content.ErrNotFound) {
			t.Fatalf("Revisions(missing) error = %v, want ErrNotFound", err)
		}
	})

	t.Run("Revisions_AreBoundedAndKeepTheLatestPublished", func(t *testing.T) {
		repo := newRepo(t)
		ins, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"n": 0.0}})
		if err != nil {
			t.Fatal(err)
		}
		ins.Published = true
		if err = repo.Update(ctx, ins); err != nil {
			t.Fatal(err)
		}
		for i := 1; i <= content.MaxRevisions+5; i++ {
			cur, gerr := repo.Get(ctx, "articles", ins.ID)
			if gerr != nil {
				t.Fatal(gerr)
			}
			cur.Published = false
			cur.Data["n"] = float64(i)
			if err = repo.Update(ctx, cur); err != nil {
				t.Fatal(err)
			}
		}
		revs, err := repo.Revisions(ctx, "articles", ins.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(revs) > content.MaxRevisions+1 {
			t.Fatalf("%d revisions kept, want at most %d", len(revs), content.MaxRevisions+1)
		}
		kept := false
		for _, r := range revs {
			if r.Published {
				kept = true
			}
		}
		if !kept {
			t.Fatal("the latest published revision was removed")
		}
	})

	t.Run("Concurrent_InsertsAreAllStored", func(t *testing.T) {
		repo := newRepo(t)
		const n = 30
		var wg sync.WaitGroup
		for i := 0; i < n; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				if _, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "p"}}); err != nil {
					t.Errorf("concurrent Insert: %v", err)
				}
			}()
		}
		wg.Wait()
		got, _ := repo.List(ctx, "articles")
		if len(got) != n {
			t.Fatalf("after %d concurrent inserts, List has %d", n, len(got))
		}
	})

	// Slug claims are unique in storage, so two records cannot hold one slug even when the
	// application check is bypassed (ADR 0039).
	t.Run("SetSlugClaims_RefusesAValueHeldByAnotherRecord", func(t *testing.T) {
		repo := newRepo(t)
		a, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		b, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "b"}})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", a.ID, map[string]string{"slug": "shared"}); err != nil {
			t.Fatalf("first claim = %v", err)
		}
		err = repo.SetSlugClaims(ctx, "articles", b.ID, map[string]string{"slug": "shared"})
		if !errors.Is(err, content.ErrSlugClaimed) {
			t.Fatalf("second claim = %v, want ErrSlugClaimed", err)
		}
		var claimed *content.SlugClaimedError
		if !errors.As(err, &claimed) || claimed.Field != "slug" {
			t.Fatalf("refusal = %#v, want the field named", err)
		}
	})

	t.Run("SetSlugClaims_ARecordMayKeepOrChangeItsOwnClaim", func(t *testing.T) {
		repo := newRepo(t)
		a, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", a.ID, map[string]string{"slug": "one"}); err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", a.ID, map[string]string{"slug": "one"}); err != nil {
			t.Fatalf("keeping its own claim = %v", err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", a.ID, map[string]string{"slug": "two"}); err != nil {
			t.Fatalf("changing its claim = %v", err)
		}
		b, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "b"}})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", b.ID, map[string]string{"slug": "one"}); err != nil {
			t.Fatalf("a released value = %v, want it free", err)
		}
	})

	t.Run("SetSlugClaims_AClaimIsScopedByType", func(t *testing.T) {
		repo := newRepo(t)
		a, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		b, err := repo.Insert(ctx, content.Record{Type: "pages", Data: map[string]any{"slug": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", a.ID, map[string]string{"slug": "same"}); err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "pages", b.ID, map[string]string{"slug": "same"}); err != nil {
			t.Fatalf("the same value in another type = %v", err)
		}
	})

	t.Run("Delete_ReleasesTheRecordsClaims", func(t *testing.T) {
		repo := newRepo(t)
		a, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", a.ID, map[string]string{"slug": "gone"}); err != nil {
			t.Fatal(err)
		}
		if err = repo.Delete(ctx, "articles", a.ID); err != nil {
			t.Fatal(err)
		}
		b, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"slug": "b"}})
		if err != nil {
			t.Fatal(err)
		}
		if err = repo.SetSlugClaims(ctx, "articles", b.ID, map[string]string{"slug": "gone"}); err != nil {
			t.Fatalf("a deleted record's value = %v, want it free", err)
		}
	})
}
