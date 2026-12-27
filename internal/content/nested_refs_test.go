package content_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const nestedModel = `
collections:
  authors:
    fields:
      name: {type: text, required: true}
      active: {type: boolean}
  pages:
    fields:
      title: {type: text}
      body: {type: richtext}
      sections:
        type: blocks
        repeatable: true
        blocks:
          hero:
            fields:
              picture: {type: image}
              people: {type: relation, to: authors, multiple: true, filter: {active: true}}
              lead: {type: richtext}
      credits:
        type: group
        repeatable: true
        fields:
          who: {type: relation, to: authors}
`

func TestNestedReferences(t *testing.T) {
	ctx := context.Background()
	model, err := schema.Load([]byte(nestedModel))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	media := func(mime string) string {
		rec, createErr := svc.CreateMedia(ctx, "root", map[string]any{
			"title": "m", "filename": "m", "mime": mime, "bytes": float64(1), "width": float64(1), "height": float64(1),
		})
		if createErr != nil {
			t.Fatal(createErr)
		}
		return rec.ID
	}
	photo, paper := media("image/png"), media("application/pdf")
	ann, err := svc.Create(ctx, "authors", map[string]any{"name": "Ann", "active": true})
	if err != nil {
		t.Fatal(err)
	}
	bob, err := svc.Create(ctx, "authors", map[string]any{"name": "Bob"})
	if err != nil {
		t.Fatal(err)
	}
	hero := func(values map[string]any) map[string]any {
		values["type"] = "hero"
		return map[string]any{"sections": []any{values}}
	}
	doc := func(id string) map[string]any {
		return map[string]any{"type": "doc", "content": []any{
			map[string]any{"type": "image", "attrs": map[string]any{"media": id, "alt": "x"}},
		}}
	}

	for name, c := range map[string]struct {
		data map[string]any
		want string
	}{
		"missing picture":        {hero(map[string]any{"picture": "nobody"}), "item 1 field picture must name an existing media record"},
		"file as picture":        {hero(map[string]any{"picture": paper}), "item 1 field picture must name an image media record"},
		"filtered out":           {hero(map[string]any{"people": []any{ann.ID, bob.ID}}), "item 1 field people must name a authors record that matches the filter"},
		"group relation":         {map[string]any{"credits": []any{map[string]any{"who": "nobody"}}}, "item 1 field who must name an existing authors record"},
		"rich text image":        {map[string]any{"body": doc("nobody")}, "must name an existing media record"},
		"rich text in a section": {hero(map[string]any{"lead": doc(paper)}), "item 1 field lead must name an image media record"},
	} {
		var verr *content.ValidationError
		if _, got := svc.Create(ctx, "pages", c.data); !errors.As(got, &verr) || !strings.Contains(verr.Error(), c.want) {
			t.Errorf("%s: %v, want %q", name, got, c.want)
		}
	}

	page, err := svc.Create(ctx, "pages", hero(map[string]any{"picture": photo, "people": []any{ann.ID}}))
	if err != nil {
		t.Fatal(err)
	}
	// The public copy keeps the use after the draft drops it.
	if _, err = svc.Publish(ctx, "pages", page.ID); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Update(ctx, "pages", page.ID, map[string]any{"title": "empty"}); err != nil {
		t.Fatal(err)
	}
	for typ, id := range map[string]string{schema.MediaType: photo, "authors": ann.ID} {
		var used *content.ReferencedError
		if err = svc.Delete(ctx, typ, id); !errors.As(err, &used) || used.Field != "sections" {
			t.Errorf("delete %s = %v, want a use in sections", typ, err)
		}
	}

	// A revision that names a deleted record cannot be restored.
	if _, err = svc.Publish(ctx, "pages", page.ID); err != nil {
		t.Fatal(err)
	}
	if err = svc.Delete(ctx, "authors", ann.ID); err != nil {
		t.Fatal(err)
	}
	var verr *content.ValidationError
	if _, err = svc.Restore(ctx, "pages", page.ID, 1); !errors.As(err, &verr) {
		t.Errorf("restore = %v, want a validation error", err)
	}
}
