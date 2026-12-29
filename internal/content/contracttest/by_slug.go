package contracttest

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// runBySlug checks that a public lookup follows the published slug of a record through its life (ADR 0038).
func runBySlug(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()
	model, err := schema.Load([]byte("collections:\n  articles:\n    fields:\n      title: {type: text}\n      slug: {type: slug}\n"))
	if err != nil {
		t.Fatal(err)
	}
	start := func(t *testing.T) (*content.Service, content.Repository, string) {
		t.Helper()
		repo := newRepo(t)
		svc := content.NewService(model, repo)
		rec, err := svc.Create(ctx, "articles", map[string]any{"title": "One", "slug": "old"})
		if err != nil {
			t.Fatal(err)
		}
		return svc, repo, rec.ID
	}
	must := func(t *testing.T, _ content.Record, err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	// want checks what a slug finds; an empty title means nothing.
	want := func(t *testing.T, svc *content.Service, slug, title string) {
		t.Helper()
		rec, err := svc.BySlug(ctx, "articles", slug)
		if title == "" {
			if !errors.Is(err, content.ErrNotFound) {
				t.Fatalf("BySlug(%s) = %v, %v; want ErrNotFound", slug, rec.Data, err)
			}
			return
		}
		if err != nil || rec.Data["title"] != title {
			t.Fatalf("BySlug(%s) = %v, %v; want title %s", slug, rec.Data, err, title)
		}
	}

	t.Run("BySlug_OldSlugIsFoundUntilTheRecordIsPublishedAgain", func(t *testing.T) {
		svc, _, id := start(t)
		want(t, svc, "old", "")
		rec, err := svc.Publish(ctx, "articles", id)
		must(t, rec, err)
		want(t, svc, "old", "One")
		rec, err = svc.Update(ctx, "articles", id, map[string]any{"title": "Two", "slug": "new"})
		must(t, rec, err)
		want(t, svc, "old", "One")
		want(t, svc, "new", "")
		// The slug is still public, so another record may not take it.
		var verr *content.ValidationError
		if _, err = svc.Create(ctx, "articles", map[string]any{"slug": "old"}); !errors.As(err, &verr) {
			t.Fatalf("create with a slug that is still public = %v, want a validation error", err)
		}
		rec, err = svc.Publish(ctx, "articles", id)
		must(t, rec, err)
		want(t, svc, "old", "")
		want(t, svc, "new", "Two")
		rec, err = svc.Create(ctx, "articles", map[string]any{"slug": "old"})
		must(t, rec, err)
	})

	t.Run("BySlug_UnpublishedAndTrashedRecordsAreNotFound", func(t *testing.T) {
		svc, _, id := start(t)
		rec, err := svc.Publish(ctx, "articles", id)
		must(t, rec, err)
		rec, err = svc.Unpublish(ctx, "articles", id)
		must(t, rec, err)
		want(t, svc, "old", "")
		rec, err = svc.Publish(ctx, "articles", id)
		must(t, rec, err)
		want(t, svc, "old", "One")
		rec, err = svc.Trash(ctx, "articles", id)
		must(t, rec, err)
		want(t, svc, "old", "")
		rec, err = svc.RestoreFromTrash(ctx, "articles", id)
		must(t, rec, err)
		want(t, svc, "old", "")
	})

	t.Run("BySlug_FollowsScheduledPublicationAndExpiry", func(t *testing.T) {
		svc, repo, id := start(t)
		if _, ok := repo.(content.ScheduleRepository); !ok {
			t.Fatalf("repository %T lacks ScheduleRepository", repo)
		}
		at := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
		until := at.Add(time.Hour)
		rec, err := svc.SetSchedule(ctx, "articles", id, &at, &until, 0)
		must(t, rec, err)
		// The pinned draft is published, not this later one.
		rec, err = svc.Update(ctx, "articles", id, map[string]any{"title": "Later", "slug": "later"})
		must(t, rec, err)
		if n, err := svc.ApplyDueSchedules(ctx, at, 10); n != 1 || err != nil {
			t.Fatalf("publish run = %d, %v", n, err)
		}
		want(t, svc, "old", "One")
		want(t, svc, "later", "")
		if n, err := svc.ApplyDueSchedules(ctx, until, 10); n != 1 || err != nil {
			t.Fatalf("expiry run = %d, %v", n, err)
		}
		want(t, svc, "old", "")
	})

	t.Run("BySlug_ScheduledPublicationIsRefusedWhenTheSlugWasTaken", func(t *testing.T) {
		svc, _, id := start(t)
		at := time.Now().UTC().Add(time.Hour).Truncate(time.Second)
		rec, err := svc.SetSchedule(ctx, "articles", id, &at, nil, 0)
		must(t, rec, err)
		rec, err = svc.Update(ctx, "articles", id, map[string]any{"title": "Later", "slug": "later"})
		must(t, rec, err)
		other, err := svc.Create(ctx, "articles", map[string]any{"title": "Other", "slug": "old"})
		must(t, other, err)
		rec, err = svc.Publish(ctx, "articles", other.ID)
		must(t, rec, err)
		if n, runErr := svc.ApplyDueSchedules(ctx, at, 10); n != 0 || runErr != nil {
			t.Fatalf("run = %d, %v; want nothing published", n, runErr)
		}
		got, err := svc.Get(ctx, "articles", id, false)
		must(t, got, err)
		if got.Published || got.Schedule == nil || got.Schedule.Failure == "" {
			t.Fatalf("record = published %t, schedule %+v; want a failure", got.Published, got.Schedule)
		}
		want(t, svc, "old", "Other")
	})

	t.Run("BySlug_FindsRecordsPublishedBeforeLiveSlugsWereClaimed", func(t *testing.T) {
		svc, repo, id := start(t)
		rec, err := svc.Publish(ctx, "articles", id)
		must(t, rec, err)
		if err := repo.SetSlugClaims(ctx, "articles", id, map[string]string{"slug": "old"}); err != nil {
			t.Fatal(err)
		}
		want(t, svc, "old", "")
		if conflicts, err := svc.ClaimExisting(ctx); err != nil || len(conflicts) != 0 {
			t.Fatalf("ClaimExisting = %v, %v", conflicts, err)
		}
		want(t, svc, "old", "One")
	})

	t.Run("BySlug_RecordsThatAlreadyShareAPublishedSlugStayEditable", func(t *testing.T) {
		svc, repo, id := start(t)
		rec, err := svc.Publish(ctx, "articles", id)
		must(t, rec, err)
		// Before live slugs were claimed, a second record could be published with a value the first had left.
		data := map[string]any{"title": "Second", "slug": "old"}
		second, err := repo.Insert(ctx, content.Record{Type: "articles", Published: true, Data: map[string]any{"slug": "moved"}, Live: data})
		must(t, second, err)
		if conflicts, claimErr := svc.ClaimExisting(ctx); claimErr != nil || len(conflicts) != 1 {
			t.Fatalf("ClaimExisting = %v, %v; want one conflict", conflicts, claimErr)
		}
		// One of the two holds the slug. Both can still be edited and taken off the public site.
		for i, rid := range []string{id, second.ID} {
			slug := []string{"first", "second"}[i]
			rec, err = svc.Update(ctx, "articles", rid, map[string]any{"title": "Edited", "slug": slug})
			must(t, rec, err)
			rec, err = svc.Unpublish(ctx, "articles", rid)
			must(t, rec, err)
		}
		want(t, svc, "old", "")
	})
}
