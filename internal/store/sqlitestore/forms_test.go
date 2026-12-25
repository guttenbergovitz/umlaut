package sqlitestore_test

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/guttenbergovitz/umlaut/internal/forms"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func TestForms_SubmissionsSurviveAReopenAndArePurgedByAge(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "f.db")
	store, err := sqlitestore.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	old := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	for _, s := range []forms.Submission{
		{Form: "contact", CreatedAt: old, Data: map[string]any{"name": "old"}},
		{Form: "contact", CreatedAt: old.AddDate(0, 6, 0), Data: map[string]any{"name": "new"}},
		{Form: "other", CreatedAt: old, Data: map[string]any{"name": "elsewhere"}},
	} {
		if _, addErr := store.Forms().Add(ctx, s); addErr != nil {
			t.Fatal(addErr)
		}
	}
	_ = store.Close()
	if store, err = sqlitestore.Open(path); err != nil {
		t.Fatal(err)
	}
	defer func() { _ = store.Close() }()
	if purgeErr := store.Forms().Purge(ctx, "contact", old.AddDate(0, 1, 0)); purgeErr != nil {
		t.Fatal(purgeErr)
	}
	got, err := store.Forms().List(ctx, "contact")
	if err != nil || len(got) != 1 || got[0].Data["name"] != "new" {
		t.Fatalf("contact = %v %v", got, err)
	}
	if other, _ := store.Forms().List(ctx, "other"); len(other) != 1 {
		t.Fatal("purge reached another form")
	}
}
