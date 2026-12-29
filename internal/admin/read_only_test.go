package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
)

// read_only in the model locks a field in the panel for everyone, the administrator too. The value
// comes from the API or an import, and no way of saving in the panel may change or lose it.
func TestReadOnlyField_IsShownAndKeptInThePanel(t *testing.T) {
	e := newEnvModel(t, `locales: {default: en, supported: [en, pl]}
collections:
  authors:
    label: name
    fields:
      name: {type: text}
  articles:
    label: title
    localisation: {mode: fields}
    fields:
      title: {type: text, localized: true}
      code: {type: text, read_only: true, localized: true}
      state: {type: text, read_only: true, default: new}
      author: {type: relation, to: authors, read_only: true}
      parts: {type: group, repeatable: true, read_only: true, fields: {note: {type: text}}}
`)
	ctx := context.Background()
	ana, err := e.svc.Create(ctx, "authors", map[string]any{"name": "Ana"})
	if err != nil {
		t.Fatal(err)
	}
	imported := map[string]any{
		"title": "One", "code": "ERP-17", "state": "synced", "author": ana.ID, "parts": []any{map[string]any{"note": "kept"}},
	}
	rec, err := e.svc.Create(ctx, "articles", imported)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = e.svc.SetTranslation(ctx, "articles", rec.ID, "pl", map[string]any{"title": "Jeden", "code": "ERP-17-PL"}); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	path := "/admin/articles/" + rec.ID
	page := e.do(t, "GET", path, nil, cookie).Body.String()
	if !strings.Contains(page, `value="ERP-17"`) || !strings.Contains(page, "<li>Ana") || strings.Contains(page, `name="author"`) {
		t.Error("the form should show the values without a way to choose another author")
	}
	csrf := csrfFrom(t, page)
	post := func(path string, form url.Values) string {
		t.Helper()
		form.Set("csrf_token", csrf)
		got := e.do(t, "POST", path, form, cookie)
		if got.Code != http.StatusSeeOther {
			t.Fatalf("POST %s = %d: %s", path, got.Code, got.Body.String())
		}
		return got.Header().Get("Location")
	}
	stored := func(id string) content.Record {
		t.Helper()
		got, gerr := e.svc.Get(ctx, "articles", id, false)
		if gerr != nil {
			t.Fatal(gerr)
		}
		return got
	}
	forged := func(title string) url.Values {
		return url.Values{"title": {title}, "code": {"forged"}, "state": {"forged"}, "author": {""}, "parts.0.note": {"forged"}}
	}

	post(path, forged("Two"))
	want := map[string]any{}
	for k, v := range imported {
		want[k] = v
	}
	want["title"] = "Two"
	if got := stored(rec.ID).Data; !reflect.DeepEqual(got, want) {
		t.Errorf("after a save = %v, want %v", got, want)
	}

	post("/admin/records/"+rec.ID+"/translations/pl", url.Values{"title": {"Dwa"}, "code": {"forged"}})
	if got := stored(rec.ID).Translations["pl"]; got["title"] != "Dwa" || got["code"] != "ERP-17-PL" {
		t.Errorf("after a translation = %v", got)
	}

	// The other system changes the value; going back to an older version must not undo that.
	want["code"] = "ERP-18"
	if _, err = e.svc.Update(ctx, "articles", rec.ID, want); err != nil {
		t.Fatal(err)
	}
	revs, err := e.svc.Revisions(ctx, "articles", rec.ID)
	if err != nil {
		t.Fatal(err)
	}
	oldest := revs[0]
	for _, r := range revs {
		if r.Seq < oldest.Seq {
			oldest = r
		}
	}
	post(path+"/restore", url.Values{"seq": {strconv.Itoa(oldest.Seq)}})
	if got := stored(rec.ID).Data; got["title"] != "One" || got["code"] != "ERP-18" {
		t.Errorf("after a restore = %v, want the old title and the present code", got)
	}

	// A copy is a new record: it does not take the other system's values.
	copied := e.do(t, "GET", "/admin/articles/new?from="+rec.ID, nil, cookie).Body.String()
	if strings.Contains(copied, "ERP-18") || !strings.Contains(copied, `value="new"`) || strings.Contains(copied, "<li>Ana") {
		t.Error("a copy should show the default, not the values of its source")
	}
	loc := post("/admin/articles/new", forged("Copy"))
	made := stored(strings.TrimPrefix(loc, "/admin/articles/")).Data
	if made["state"] != "new" || made["code"] != nil || made["author"] != nil {
		t.Errorf("a new record = %v, want only the default in the read-only fields", made)
	}
}
