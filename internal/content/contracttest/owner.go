// Package contracttest holds the tests every content.Repository must pass (ADR 0005).
package contracttest

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// RunOwner checks that a record keeps the user who created it (ADR 0078 of the reference).
func RunOwner(t *testing.T, newRepo func(t *testing.T) content.Repository) {
	t.Helper()
	ctx := context.Background()

	t.Run("Owner_IsStoredAndReturned", func(t *testing.T) {
		repo := newRepo(t)
		rec, err := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}, CreatedBy: "u-1"})
		if err != nil {
			t.Fatal(err)
		}
		got, err := repo.Get(ctx, "articles", rec.ID)
		if err != nil || got.CreatedBy != "u-1" {
			t.Fatalf("Get owner = %q, %v; want u-1", got.CreatedBy, err)
		}
		listed, err := repo.List(ctx, "articles")
		if err != nil || len(listed) != 1 || listed[0].CreatedBy != "u-1" {
			t.Fatalf("List owners = %+v, %v", listed, err)
		}
	})

	t.Run("Owner_SurvivesAnUpdate", func(t *testing.T) {
		repo := newRepo(t)
		rec, _ := repo.Insert(ctx, content.Record{Type: "articles", Data: map[string]any{"title": "a"}, CreatedBy: "u-1"})
		rec.Data = map[string]any{"title": "b"}
		if err := repo.Update(ctx, rec); err != nil {
			t.Fatal(err)
		}
		got, _ := repo.Get(ctx, "articles", rec.ID)
		if got.CreatedBy != "u-1" {
			t.Fatalf("owner after update = %q, want u-1", got.CreatedBy)
		}
	})
}
