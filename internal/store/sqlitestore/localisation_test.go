package sqlitestore_test

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/store/sqlitestore"
)

func TestSQLite_PersistsTranslationsAndResolvesLocales(t *testing.T) {
	t.Parallel()
	store, err := sqlitestore.Open(filepath.Join(t.TempDir(), "umlaut.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = store.Close() })

	model, err := schema.Load([]byte(`
locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    localisation:
      mode: fields
    fields:
      title: {type: text, localized: true}
      author: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}

	ctx := context.Background()
	inserted, err := store.Insert(ctx, content.Record{
		Type: "articles",
		Data: map[string]any{"title": "Hello", "author": "Ada"},
		Translations: map[string]map[string]any{
			"pl": {"title": "Cześć"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	got, err := store.Get(ctx, "articles", inserted.ID)
	if err != nil {
		t.Fatal(err)
	}
	resolved, served, ok := content.ResolveLocale(model, "articles", got, "pl", false)
	if !ok || served != "pl" || resolved.Data["title"] != "Cześć" || resolved.Data["author"] != "Ada" {
		t.Fatalf("ResolveLocale(pl) = (%v, %q, %v)", resolved.Data, served, ok)
	}
}
