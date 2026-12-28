package snapshot

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

func TestContract_ApplyDeltaOutputValidatesAgainstSchemas(t *testing.T) {
	schs := contractSchemas(t)
	dir := t.TempDir()
	pub := New(DirSink{Dir: dir})
	rec := content.Record{
		ID:        "p1",
		Type:      "pages",
		Published: true,
		Data:      map[string]any{"title": "Delta"},
	}
	if err := pub.ApplyDelta(t.Context(), "pages", []content.DeltaChange{{ID: rec.ID, Record: &rec, Version: 10}}); err != nil {
		t.Fatal(err)
	}
	files := map[string]string{
		"manifest.json":    "manifest.schema.json",
		"pages/index.json": "index.schema.json",
		"pages/p1.json":    "record.schema.json",
	}
	for rel, schName := range files {
		raw, err := os.ReadFile(filepath.Join(dir, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		if err := schs[schName].Validate(decodeAny(t, raw)); err != nil {
			t.Fatalf("ApplyDelta output %s fails %s: %v", rel, schName, err)
		}
	}
}
