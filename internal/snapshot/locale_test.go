package snapshot_test

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
	"github.com/guttenbergovitz/umlaut/internal/snapshot"
)

func TestSnapshot_EmitsLocalisedFilesWhenModelConfigured(t *testing.T) {
	model, err := schema.Load([]byte(`
locales:
  default: en
  supported: [en, pl, de]
collections:
  articles:
    localisation:
      mode: fields
      public_fallback: none
    fields:
      title: {type: text, required: true, localized: true}
      author: {type: text}
`))
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	pub := snapshot.New(snapshot.DirSink{Dir: dir}, snapshot.WithModel(model))
	rec := content.Record{
		ID:        "a1",
		Type:      "articles",
		Published: true,
		Data:      map[string]any{"title": "Hello", "author": "Ada"},
		Translations: map[string]map[string]any{
			"pl": {"title": "Cześć"},
		},
	}

	if err = pub.Sync(context.Background(), "articles", []content.Record{rec}); err != nil {
		t.Fatalf("Sync error = %v", err)
	}

	plJSON, err := os.ReadFile(filepath.Join(dir, "articles", "pl", "a1.json"))
	if err != nil {
		t.Fatalf("read pl json: %v", err)
	}
	if !strings.Contains(string(plJSON), `"Cześć"`) || !strings.Contains(string(plJSON), `"Ada"`) {
		t.Fatalf("pl json = %s", string(plJSON))
	}
	if _, err := os.Stat(filepath.Join(dir, "articles", "pl", "a1.md")); err != nil {
		t.Fatalf("expected pl markdown file: %v", err)
	}
	// Missing German translation with public_fallback: none must not be written.
	if _, err := os.Stat(filepath.Join(dir, "articles", "de", "a1.json")); !os.IsNotExist(err) {
		t.Fatalf("unexpected German snapshot file: %v", err)
	}
}
