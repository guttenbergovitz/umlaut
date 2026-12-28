package contracttest

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// RunPublicSync checks the durable pending public-copy markers of ADR 0070 on a repository.
func RunPublicSync(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()

	t.Run("PublicSync_StoredWithRecordAndClearedOnlyUpToVersion", func(t *testing.T) {
		ctx := context.Background()
		repo := newRepo(t)
		psr, ok := repo.(content.PublicSyncRepository)
		if !ok {
			t.Fatalf("repository %T does not implement content.PublicSyncRepository", repo)
		}
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}})
		if err != nil {
			t.Fatal(err)
		}
		rec.PublicSync = &content.PublicSyncJob{Type: "articles", ID: rec.ID, Version: 10}
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		stored, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil {
			t.Fatal(err)
		}
		if stored.PublicSync != nil {
			t.Fatalf("stored record leaked transient PublicSync field: %+v", stored.PublicSync)
		}
		jobs, err := psr.PendingPublicSync(ctx, 10)
		if err != nil || len(jobs) != 1 || jobs[0].Version != 10 || jobs[0].Remove {
			t.Fatalf("PendingPublicSync = (%+v, %v)", jobs, err)
		}
		if err = psr.ClearPublicSync(ctx, []content.PublicSyncJob{{Type: "articles", ID: rec.ID, Version: 9}}); err != nil {
			t.Fatal(err)
		}
		if jobs, err = psr.PendingPublicSync(ctx, 10); err != nil || len(jobs) != 1 {
			t.Fatalf("older clear removed newer job: (%+v, %v)", jobs, err)
		}
		// A newer job replaces the pending one for the same record.
		rec.PublicSync = &content.PublicSyncJob{Type: "articles", ID: rec.ID, Version: 20, Remove: true}
		if err = repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		if jobs, err = psr.PendingPublicSync(ctx, 10); err != nil || len(jobs) != 1 || jobs[0].Version != 20 || !jobs[0].Remove {
			t.Fatalf("PendingPublicSync after replace = (%+v, %v)", jobs, err)
		}
		if err = psr.ClearPublicSync(ctx, []content.PublicSyncJob{{Type: "articles", ID: rec.ID, Version: 20}}); err != nil {
			t.Fatal(err)
		}
		if jobs, err = psr.PendingPublicSync(ctx, 10); err != nil || len(jobs) != 0 {
			t.Fatalf("job not cleared at matching version: (%+v, %v)", jobs, err)
		}
	})

	t.Run("PublicSync_TombstoneAndLimit", func(t *testing.T) {
		ctx := context.Background()
		repo := newRepo(t)
		psr, ok := repo.(content.PublicSyncRepository)
		if !ok {
			t.Fatalf("repository %T does not implement content.PublicSyncRepository", repo)
		}
		for _, j := range []content.PublicSyncJob{
			{Type: "pages", ID: "b", Version: 5, Remove: true},
			{Type: "articles", ID: "c", Version: 6},
			{Type: "articles", ID: "a", Version: 7},
		} {
			if err := psr.PutPublicSync(ctx, j); err != nil {
				t.Fatalf("PutPublicSync: %v", err)
			}
		}
		jobs, err := psr.PendingPublicSync(ctx, 2)
		if err != nil || len(jobs) != 2 {
			t.Fatalf("PendingPublicSync limit 2 = (%+v, %v)", jobs, err)
		}
		if jobs[0].Type != "articles" || jobs[0].ID != "a" || jobs[1].ID != "c" {
			t.Fatalf("jobs not ordered by type, id: %+v", jobs)
		}
	})
}
