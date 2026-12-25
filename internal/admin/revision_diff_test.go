package admin_test

import (
	"context"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

func TestRevisions_ShowWhatDiffersFromTheCurrentDraft(t *testing.T) {
	e := newEnvModel(t, `locales:
  default: en
  supported: [en, pl]
collections:
  authors:
    label: name
    fields:
      name: {type: text}
  articles:
    label: title
    localisation: {mode: fields}
    fields:
      title: {type: text, label: Title, localized: true}
      body: {type: richtext}
      author: {type: relation, to: authors}
      secret: {type: text}
`)
	ctx := context.Background()
	ada, err := e.svc.Create(ctx, "authors", map[string]any{"name": "Ada Lovelace"})
	if err != nil {
		t.Fatal(err)
	}
	doc := func(text string) map[string]any {
		return map[string]any{"type": "doc", "content": []any{map[string]any{"type": "paragraph",
			"content": []any{map[string]any{"type": "text", "text": text}}}}}
	}
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Before", "body": doc("old <words>"), "secret": "hush1"})
	if err != nil {
		t.Fatal(err)
	}
	page := "/admin/articles/" + rec.ID + "/revisions"
	root := signIn(t, e, "root")
	if body := e.do(t, "GET", page, nil, root).Body.String(); !strings.Contains(body, "Same as the current draft") {
		t.Fatal("the only version should match the draft")
	}
	if _, err = e.svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "After", "body": doc("new words"), "author": ada.ID, "secret": "hush2"}); err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.SetTranslation(ctx, "articles", rec.ID, "pl", map[string]any{"title": "Po zmianie"}); err != nil {
		t.Fatal(err)
	}
	body := e.do(t, "GET", page, nil, root).Body.String()
	for _, want := range []string{"Title, body, author", "Before", "After", "old &lt;words&gt;", "new words", "Ada Lovelace", "(empty)", "Po zmianie", "Title (pl)", "hush1"} {
		if !strings.Contains(body, want) {
			t.Errorf("comparison lacks %q", want)
		}
	}

	if _, err = e.ids.CreateRole(ctx, e.root, "reader", "Reader", ""); err != nil {
		t.Fatal(err)
	}
	if err = e.ids.SetGrant(ctx, e.root, "reader", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err = e.ids.SetFieldRule(ctx, e.root, "reader", "articles", "secret", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	if _, err = e.ids.CreateUser(ctx, e.root, "rd1", password, "reader"); err != nil {
		t.Fatal(err)
	}
	limited := e.do(t, "GET", page, nil, signIn(t, e, "rd1")).Body.String()
	// Neither a hidden field nor the name of a record the viewer may not read is shown.
	for _, leak := range []string{"hush", "Ada Lovelace"} {
		if strings.Contains(limited, leak) {
			t.Errorf("comparison leaks %q", leak)
		}
	}
}
