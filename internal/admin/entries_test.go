package admin_test

import (
	"context"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/admin"
	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const entriesModel = `collections:
  articles:
    label: title
    fields:
      title: {type: text}
      links:
        type: group
        repeatable: true
        max_items: 2
        fields:
          label: {type: text}
          url: {type: text}
      content:
        type: blocks
        repeatable: true
        blocks:
          text:
            fields:
              body: {type: text}
          image:
            fields:
              src: {type: text}
              alt: {type: text}
`

// newEntriesEnv builds an admin over the articles model with a group and a blocks field.
func newEntriesEnv(t *testing.T) env {
	t.Helper()
	ids := identitytest.Service(memory.New())
	root, err := ids.Bootstrap(context.Background(), "root", password)
	if err != nil {
		t.Fatal(err)
	}
	model, err := schema.Load([]byte(entriesModel))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return env{h: admin.New(ids, svc, nil), ids: ids, svc: svc, root: root}
}

var entryName = regexp.MustCompile(`name="(links|content)\.(\d+)\.(\w+)"`)

// openEntry matches a section that is shown open.
var openEntry = regexp.MustCompile(`<details class="entry" open`)

// linkEntries is the number of links entries shown on a page.
func linkEntries(body string) int {
	seen := map[string]bool{}
	for _, m := range entryName.FindAllStringSubmatch(body, -1) {
		if m[1] == "links" {
			seen[m[2]] = true
		}
	}
	return len(seen)
}

func TestEntries_CreateStoresGroupAndBlocks(t *testing.T) {
	e := newEntriesEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String())
	form := url.Values{
		"csrf_token":          {csrf},
		"title":               {"Hello"},
		"links.0.__present":   {"1"},
		"links.0.label":       {"Docs"},
		"links.0.url":         {"https://example.com"},
		"content.0.__present": {"1"},
		"content.0.type":      {"text"},
		"content.0.body":      {"Hi"},
		"content.1.__present": {"1"},
		"content.1.type":      {"image"},
		"content.1.src":       {"/a.png"},
		"content.1.body":      {"must be ignored"},
	}
	got := e.do(t, "POST", "/admin/articles/new", form, cookie)
	if got.Code != http.StatusSeeOther {
		t.Fatalf("create = %d, want 303: %s", got.Code, got.Body.String())
	}
	id := strings.TrimPrefix(got.Header().Get("Location"), "/admin/articles/")
	rec, err := e.svc.Get(context.Background(), "articles", id, false)
	if err != nil {
		t.Fatal(err)
	}
	links, _ := rec.Data["links"].([]any)
	if len(links) != 1 || links[0].(map[string]any)["label"] != "Docs" {
		t.Errorf("links = %v, want one entry labelled Docs", rec.Data["links"])
	}
	blocks, _ := rec.Data["content"].([]any)
	if len(blocks) != 2 {
		t.Fatalf("content = %v, want two blocks", rec.Data["content"])
	}
	img := blocks[1].(map[string]any)
	if _, has := img["body"]; has || img["type"] != "image" || img["src"] != "/a.png" {
		t.Errorf("image block = %v; its fields must follow its type", img)
	}
}

func TestEntries_AddRemoveReorderOnTheForm(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	rec, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "T", "links": []any{
		map[string]any{"label": "First"},
		map[string]any{"label": "Second"},
	}})
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String())
	base := "/admin/articles/" + rec.ID + "/edit"
	if got := e.do(t, "POST", base, url.Values{"csrf_token": {csrf}, "op": {"remove:links:0"}, "links.0.__present": {"1"}, "links.0.label": {"First"}, "links.1.__present": {"1"}, "links.1.label": {"Second"}}, cookie); linkEntries(got.Body.String()) != 1 {
		t.Errorf("remove left %d entries, want 1", linkEntries(got.Body.String()))
	}
	got := e.do(t, "POST", base, url.Values{"csrf_token": {csrf}, "op": {"down:links:0"}, "links.0.__present": {"1"}, "links.0.label": {"First"}, "links.1.__present": {"1"}, "links.1.label": {"Second"}}, cookie)
	body := got.Body.String()
	if strings.Index(body, `value="Second"`) > strings.Index(body, `value="First"`) {
		t.Error("down did not move the first entry after the second")
	}
	added := e.do(t, "POST", base, url.Values{"csrf_token": {csrf}, "op": {"add:links"}, "links.0.__present": {"1"}, "links.0.label": {"First"}}, cookie)
	if linkEntries(added.Body.String()) != 2 {
		t.Errorf("add gave %d entries, want 2", linkEntries(added.Body.String()))
	}
}

func TestEntries_AddRefusedAtTheMaximum(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	rec, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "T", "links": []any{
		map[string]any{"label": "A"}, map[string]any{"label": "B"},
	}})
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String())
	got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/edit", url.Values{"csrf_token": {csrf}, "op": {"add:links"}, "links.0.__present": {"1"}, "links.0.label": {"A"}, "links.1.__present": {"1"}, "links.1.label": {"B"}}, cookie)
	if got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "maximum") {
		t.Fatalf("add at maximum = %d, want 422 with the limit", got.Code)
	}
}

func TestEntries_SaveRefusesMoreThanTheMaximum(t *testing.T) {
	e := newEntriesEnv(t)
	cookie := signIn(t, e, "root")
	csrf := csrfFrom(t, e.do(t, "GET", "/admin/articles/new", nil, cookie).Body.String())
	form := url.Values{"csrf_token": {csrf}, "title": {"T"}}
	for i, label := range []string{"A", "B", "C"} {
		idx := string(rune('0' + i))
		form.Set("links."+idx+".__present", "1")
		form.Set("links."+idx+".label", label)
	}
	got := e.do(t, "POST", "/admin/articles/new", form, cookie)
	if got.Code != http.StatusUnprocessableEntity {
		t.Fatalf("three of max two = %d, want 422", got.Code)
	}
}

func TestEntries_AddByTypeDuplicateAndCollapse(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	rec, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "T", "content": []any{
		map[string]any{"type": "text", "body": "Opening words"},
		map[string]any{"type": "image", "src": "/a.png"},
	}})
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String()
	// A long page starts closed, each section named by its type and first words.
	for _, want := range []string{"1. text: Opening words", "2. image: /a.png", `value="add.image:content"`} {
		if !strings.Contains(page, want) {
			t.Errorf("page lacks %q", want)
		}
	}
	if openEntry.MatchString(page) {
		t.Error("two saved sections start open")
	}

	post := func(op string) string {
		return e.do(t, "POST", "/admin/articles/"+rec.ID+"/edit", url.Values{
			"csrf_token": {csrfFrom(t, page)}, "op": {op},
			"content.0.__present": {"1"}, "content.0.type": {"text"}, "content.0.body": {"Opening words"},
		}, cookie).Body.String()
	}
	added := post("add.image:content")
	if !strings.Contains(added, `name="content.1.src"`) || len(openEntry.FindAllString(added, -1)) != 1 {
		t.Error("adding an image section must show its fields, and only it open")
	}
	copied := post("copy:content:0")
	if strings.Count(copied, `value="Opening words"`) != 2 {
		t.Error("duplicate did not copy the values")
	}
	if got := post("add.nonsense:content"); strings.Contains(got, `name="content.1.`) {
		t.Error("an unknown block type was added")
	}
}

func TestEntries_OperationsNeedCSRF(t *testing.T) {
	e := newEntriesEnv(t)
	rec, _ := e.svc.Create(context.Background(), "articles", map[string]any{"title": "T"})
	cookie := signIn(t, e, "root")
	if got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/edit", url.Values{"op": {"add:links"}}, cookie); got.Code != http.StatusForbidden {
		t.Fatalf("edit op without csrf = %d, want 403", got.Code)
	}
}

// The publish script enables Save only for a changed form. A form shown again after a section
// operation or a refused save differs from what is stored, and has to say so (data-editor-invalid).
func TestEntries_UnsavedFormSaysSo(t *testing.T) {
	e := newEntriesEnv(t)
	ctx := context.Background()
	rec, _ := e.svc.Create(ctx, "articles", map[string]any{"title": "T", "links": []any{map[string]any{"label": "A"}, map[string]any{"label": "B"}}})
	if _, err := e.svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	cookie := signIn(t, e, "root")
	page := e.do(t, "GET", "/admin/articles/"+rec.ID, nil, cookie).Body.String()
	if strings.Contains(page, "data-editor-invalid") {
		t.Error("the stored record is shown as unsaved")
	}
	form := url.Values{"csrf_token": {csrfFrom(t, page)}, "title": {"T"},
		"links.0.__present": {"1"}, "links.0.label": {"A"}, "links.1.__present": {"1"}, "links.1.label": {"B"}, "links.2.__present": {"1"}}
	moved := url.Values{"op": {"down:links:0"}}
	for k, v := range form {
		moved[k] = v
	}
	if got := e.do(t, "POST", "/admin/articles/"+rec.ID+"/edit", moved, cookie).Body.String(); !strings.Contains(got, "data-editor-invalid") {
		t.Error("after moving a section the form looks saved")
	}
	// Three links are more than max_items allows.
	if got := e.do(t, "POST", "/admin/articles/"+rec.ID, form, cookie); got.Code != http.StatusUnprocessableEntity || !strings.Contains(got.Body.String(), "data-editor-invalid") {
		t.Errorf("refused save = %d; the form must look unsaved", got.Code)
	}
}
