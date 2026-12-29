package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const menuModel = `
locales: {default: en, supported: [en, pl]}
collections:
  pages:
    label: title
    fields: {title: {type: text}}
  main_menu:
    singleton: true
    fields:
      items: {type: menu, to: [pages], max_depth: 2}
`

func TestMenuEditor_BuildsSavesAndRefuses(t *testing.T) {
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(menuModel))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	e := env{h: admin.New(ids, svc, nil), ids: ids, svc: svc, root: root}
	page, err := svc.Create(t.Context(), "pages", map[string]any{"title": "Our offer"})
	if err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/main_menu/new", nil, cookie).Body.String())
	form := url.Values{
		"csrf_token":    {csrf},
		"items.0.level": {"0"}, "items.0.label.en": {"Offer"}, "items.0.label.pl": {"Oferta"}, "items.0.link": {"type:pages"}, "items.0.record.pages": {page.ID},
		"items.1.level": {"0"}, "items.1.label.en": {"Contact"}, "items.1.link": {"url"}, "items.1.url": {"/contact"},
	}

	// A button changes the form only: the second item goes below the first, nothing is stored.
	form.Set("op", "in:items:1")
	got := e.do(t, "POST", "/admin/main_menu/new/edit", form, cookie)
	body := got.Body.String()
	if got.Code != http.StatusOK {
		t.Fatalf("in = %d: %s", got.Code, body)
	}
	for _, want := range []string{`name="items.1.level" value="1"`, "1.1 Contact → /contact", "1 Offer → Our offer", "Not public", `"` + page.ID + `":"Our offer"`} {
		if !strings.Contains(body, want) {
			t.Errorf("the form after a move lacks %q", want)
		}
	}
	if _, missing := svc.Singleton(t.Context(), "main_menu"); missing == nil {
		t.Fatal("moving an item stored the menu")
	}

	form.Del("op")
	form.Set("items.1.level", "1")
	if got = e.do(t, "POST", "/admin/main_menu/new", form, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("save = %d: %s", got.Code, got.Body.String())
	}
	rec, err := svc.Singleton(t.Context(), "main_menu")
	if err != nil {
		t.Fatal(err)
	}
	want := []any{map[string]any{
		"label": map[string]any{"en": "Offer", "pl": "Oferta"}, "record": map[string]any{"type": "pages", "id": page.ID},
		"children": []any{map[string]any{"label": "Contact", "url": "/contact"}},
	}}
	if !reflect.DeepEqual(rec.Data["items"], want) {
		t.Errorf("stored = %v\nwant   %v", rec.Data["items"], want)
	}

	// A refused item is named, open, and keeps what was typed.
	form.Set("items.1.url", "javascript:alert(1)")
	got = e.do(t, "POST", "/admin/main_menu/"+rec.ID, form, cookie)
	body = got.Body.String()
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(body, "item 1.1 needs an address") || !strings.Contains(body, `value="javascript:alert(1)"`) {
		t.Errorf("bad address = %d, want 422 naming item 1.1 with the typed text", got.Code)
	}

	// Removing the last items clears the field.
	if got = e.do(t, "POST", "/admin/main_menu/"+rec.ID, url.Values{"csrf_token": {csrf}}, cookie); got.Code != http.StatusSeeOther {
		t.Fatalf("clear = %d", got.Code)
	}
	if rec, _ = svc.Singleton(t.Context(), "main_menu"); rec.Data["items"] != nil {
		t.Errorf("items = %v, want none", rec.Data["items"])
	}
}
