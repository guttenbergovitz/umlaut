package content_test

import (
	"context"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestTranslationsFollowDraftPublishAndRevisions(t *testing.T) {
	model, err := schema.Load([]byte(`
locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    localisation: {mode: fields}
    fields:
      title: {type: text, localized: true}
`))
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	repo := content.NewMemoryRepository()
	svc := content.NewService(model, repo)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Hello"})
	if err != nil {
		t.Fatal(err)
	}
	// There is no write path for translations yet (ADR 0056), so the test writes to the repository.
	translate := func(title string) {
		t.Helper()
		cur, gerr := repo.Get(ctx, "articles", rec.ID)
		if gerr != nil {
			t.Fatal(gerr)
		}
		cur.Translations = map[string]map[string]any{"pl": {"title": title}}
		if uerr := repo.Update(ctx, cur); uerr != nil {
			t.Fatal(uerr)
		}
	}
	public := func() any {
		t.Helper()
		got, gerr := svc.Get(ctx, "articles", rec.ID, true)
		if gerr != nil {
			t.Fatal(gerr)
		}
		return got.Translations["pl"]["title"]
	}
	draft := func(got content.Record, err error) any {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
		return got.Translations["pl"]["title"]
	}

	translate("first")
	if _, err = svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	translate("second")
	if got := public(); got != "first" {
		t.Fatalf("public translation = %v before publishing, want first", got)
	}
	if got := draft(svc.Discard(ctx, "articles", rec.ID)); got != "first" {
		t.Fatalf("translation after discard = %v, want first", got)
	}
	translate("third")
	revs, err := svc.Revisions(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	// Revision 2 was written by translate("first").
	if got := draft(svc.Restore(ctx, "articles", rec.ID, revs[1].Seq)); got != "first" {
		t.Fatalf("translation after restore = %v, want first", got)
	}
}
