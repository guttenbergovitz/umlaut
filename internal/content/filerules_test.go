package content_test

import (
	"context"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

func TestFileRules_AreCheckedOnSave(t *testing.T) {
	model, err := schema.Load([]byte("collections:\n  a:\n    fields:\n      docs: {type: file, multiple: true, max_items: 1, accept: [pdf]}\n"))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	ctx := context.Background()
	media := func(mime string) string {
		rec, err := svc.CreateMedia(ctx, "", map[string]any{"title": mime, "filename": "f", "mime": mime, "bytes": float64(1)})
		if err != nil {
			t.Fatal(err)
		}
		return rec.ID
	}
	pdf, other, png := media("application/pdf"), media("application/pdf"), media("image/png")
	if _, err := svc.Create(ctx, "a", map[string]any{"docs": []any{pdf}}); err != nil {
		t.Fatalf("an accepted file: %v", err)
	}
	for want, ids := range map[string][]any{"pdf": {png}, "at most 1": {pdf, other}} {
		if _, err := svc.Create(ctx, "a", map[string]any{"docs": ids}); err == nil || !strings.Contains(err.Error(), want) {
			t.Errorf("%s: error = %v", want, err)
		}
	}
}
