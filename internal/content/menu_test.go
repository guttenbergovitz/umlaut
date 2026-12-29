package content_test

import (
	"errors"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

// A page linked from anywhere in a menu must exist, is listed as used and cannot be removed; taking
// it off the public site is allowed (ADR 0077).
func TestMenu_LinkedRecordsAreReferences(t *testing.T) {
	model, err := schema.Load([]byte(`
collections:
  pages: {fields: {title: {type: text}}}
  articles: {fields: {title: {type: text}}}
  main_menu: {singleton: true, fields: {items: {type: menu, to: [pages, articles]}}}
`))
	if err != nil {
		t.Fatal(err)
	}
	s, ctx := content.NewService(model, content.NewMemoryRepository()), t.Context()
	article, err := s.Create(ctx, "articles", map[string]any{"title": "News"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err = s.Publish(ctx, "articles", article.ID); err != nil {
		t.Fatal(err)
	}
	menu := func(typ, id string) map[string]any {
		return map[string]any{"items": []any{map[string]any{"label": "About", "children": []any{
			map[string]any{"record": map[string]any{"type": typ, "id": id}},
		}}}}
	}
	var verr *content.ValidationError
	// The article's ID is not one of a page.
	if _, err = s.Create(ctx, "main_menu", menu("pages", article.ID)); !errors.As(err, &verr) || !strings.Contains(verr.Errors[0].Message, "item 1.1 must name an existing pages record") {
		t.Fatalf("wrong type = %v", err)
	}
	rec, err := s.Create(ctx, "main_menu", menu("articles", article.ID))
	if err != nil {
		t.Fatal(err)
	}
	used, err := s.Usage(ctx, "articles", article.ID)
	if err != nil || len(used) != 1 || used[0] != (content.Reference{Type: "main_menu", ID: rec.ID, Field: "items"}) {
		t.Errorf("usage = %v, %v", used, err)
	}
	var referenced *content.ReferencedError
	if err = s.Delete(ctx, "articles", article.ID); !errors.As(err, &referenced) {
		t.Errorf("delete = %v, want refused", err)
	}
	if _, err = s.Unpublish(ctx, "articles", article.ID); err != nil {
		t.Errorf("unpublish = %v, want allowed", err)
	}
}
