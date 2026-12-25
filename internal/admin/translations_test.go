package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

const translatedModel = `locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    label: title
    localisation: {mode: fields}
    fields:
      title: {type: text, localized: true}
      body: {type: richtext, localized: true}
      author: {type: text}
`

func TestTranslations_EditorSavesAndPublishes(t *testing.T) {
	e := newEnvModel(t, translatedModel)
	cookie := signIn(t, e, "root")
	ctx := context.Background()
	rec, err := e.svc.Create(ctx, "articles", map[string]any{"title": "Hello", "author": "Ada"})
	if err != nil {
		t.Fatal(err)
	}
	record := "/admin/articles/" + rec.ID
	page := "/admin/records/" + rec.ID + "/translations/pl"
	if _, err = e.svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}

	editor := e.do(t, "GET", record, nil, cookie).Body.String()
	if !strings.Contains(editor, `href="`+page+`"`) || !strings.Contains(editor, "data-publish hidden") {
		t.Fatalf("editor must link to the translation and have nothing to publish:\n%s", editor)
	}

	form := e.do(t, "GET", page, nil, cookie)
	body := form.Body.String()
	if form.Code != http.StatusOK || !strings.Contains(body, "Hello") || !strings.Contains(body, `name="title"`) || strings.Contains(body, `name="author"`) {
		t.Fatalf("translation form = %d:\n%s", form.Code, body)
	}

	post := url.Values{"csrf_token": {csrfFrom(t, body)}, "title": {"Cześć"}, "body": {`{"type":"doc","content":[{"type":"paragraph"}]}`}}
	if got := e.do(t, "POST", page, post, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("save = %d: %s", got.Code, got.Body.String())
	}
	saved, err := e.svc.Get(ctx, "articles", rec.ID, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, stored := saved.Translations["pl"]["body"]; stored || saved.Translations["pl"]["title"] != "Cześć" {
		t.Fatalf("translation = %v, want the title and no empty body", saved.Translations)
	}
	if !strings.Contains(e.do(t, "GET", record, nil, cookie).Body.String(), "Publish changes") {
		t.Fatal("a published record with a new translation offers no way to publish it")
	}

	if got := e.do(t, "POST", page, url.Values{"title": {"x"}}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("post without CSRF token = %d, want 403", got.Code)
	}
	if got := e.do(t, "GET", "/admin/records/"+rec.ID+"/translations/de", nil, cookie); got.Code != http.StatusNotFound {
		t.Fatalf("unknown locale = %d, want 404", got.Code)
	}
}
