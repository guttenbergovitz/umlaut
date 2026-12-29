package httpapi

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/getkin/kin-openapi/openapi3"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const trashModel = `
collections:
  articles:
    fields:
      title: {type: text}
      slug: {type: slug}
      secret: {type: text}
  settings:
    singleton: true
    fields:
      title: {type: text}
`

type purgeSpy struct{ ids []string }

func (p *purgeSpy) Purge(id string) error { p.ids = append(p.ids, id); return nil }

type trashEnv struct {
	h     http.Handler
	svc   *content.Service
	ids   *identity.Service
	admin identity.User
	media *purgeSpy
	doc   *openapi3.T
}

func newTrashEnv(t *testing.T) trashEnv {
	t.Helper()
	model, err := schema.Load([]byte(trashModel))
	if err != nil {
		t.Fatal(err)
	}
	ids := identitytest.Service(memory.New())
	admin, err := ids.Bootstrap(context.Background(), "root", accessPassword)
	if err != nil {
		t.Fatal(err)
	}
	e := trashEnv{svc: content.NewService(model, content.NewMemoryRepository()), ids: ids, admin: admin, media: &purgeSpy{}, doc: contractDoc(t)}
	e.h = NewHandlerWithIdentity(e.svc, ids, token, Media(e.media))
	return e
}

// call sends a request, checks the status and checks the answer against the contract.
func (e trashEnv) call(t *testing.T, method, path, body, bearer string, want int) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, contractServer+path, bytes.NewBufferString(body))
	req.Header.Set("Content-Type", "application/json")
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	rec := httptest.NewRecorder()
	e.h.ServeHTTP(rec, req)
	if rec.Code != want {
		t.Fatalf("%s %s = %d %s, want %d", method, path, rec.Code, rec.Body.String(), want)
	}
	validateScheduleOp(t, e.doc, method, path, req.Header, rec)
	return rec
}

func (e trashEnv) create(t *testing.T, typ, body string) string {
	t.Helper()
	return decode(t, e.call(t, "POST", "/api/v1/"+typ, body, token, http.StatusCreated))["id"].(string)
}

func (e trashEnv) trashed(t *testing.T, query, bearer string) (ids []string, next any) {
	t.Helper()
	body := decode(t, e.call(t, "GET", "/api/v1/articles/trash"+query, "", bearer, http.StatusOK))
	for _, it := range body["items"].([]any) {
		m := it.(map[string]any)
		if m["deleted_at"] == "" {
			t.Errorf("trashed record %v has no deleted_at", m["id"])
		}
		ids = append(ids, m["id"].(string))
	}
	return ids, body["next_cursor"]
}

func TestTrash_DeleteRestoreAndPurge(t *testing.T) {
	e := newTrashEnv(t)
	id := e.create(t, "articles", `{"title":"Hello","slug":"hello"}`)
	one := "/api/v1/articles/" + id
	e.call(t, "POST", one+"/publish", "", token, http.StatusOK)
	e.call(t, "POST", one+"/purge", "", token, http.StatusConflict)
	e.call(t, "POST", one+"/restore", "", token, http.StatusNotFound)

	e.call(t, "DELETE", one, "", token, http.StatusNoContent)
	if ids, next := e.trashed(t, "", token); len(ids) != 1 || ids[0] != id || next != nil {
		t.Fatalf("trash = %v, next %v", ids, next)
	}
	// No other route finds it, for any caller.
	for _, bearer := range []string{"", token} {
		e.call(t, "GET", one, "", bearer, http.StatusNotFound)
	}
	for _, r := range [][3]string{
		{"DELETE", "", ""},
		{"PUT", "", `{"title":"x"}`},
		{"GET", "/revisions", ""},
		{"POST", "/publish", ""},
		{"POST", "/unpublish", ""},
		{"POST", "/discard", ""},
		{"POST", "/revisions/1/restore", ""},
	} {
		if got := do(t, e.h, r[0], one+r[1], r[2], token); got.Code != http.StatusNotFound {
			t.Errorf("%s %s on a trashed record = %d, want 404", r[0], r[1], got.Code)
		}
	}

	restored := decode(t, e.call(t, "POST", one+"/restore", "", token, http.StatusOK))
	if restored["published"] != false || restored["data"].(map[string]any)["title"] != "Hello" {
		t.Fatalf("restored = %v, want the draft", restored)
	}
	e.call(t, "DELETE", one, "", token, http.StatusNoContent)
	e.call(t, "POST", one+"/purge", "", token, http.StatusNoContent)
	e.call(t, "POST", one+"/purge", "", token, http.StatusNotFound)
	if ids, _ := e.trashed(t, "", token); len(ids) != 0 {
		t.Fatalf("trash after purge = %v", ids)
	}
	if len(e.media.ids) != 0 {
		t.Fatalf("purging an article removed media files of %v", e.media.ids)
	}
}

// A slug another record took keeps the record in the trash, also when only its public version has it.
func TestTrash_RestoreIsRefusedWhileTheSlugIsTaken(t *testing.T) {
	e := newTrashEnv(t)
	id := e.create(t, "articles", `{"slug":"hello"}`)
	e.call(t, "DELETE", "/api/v1/articles/"+id, "", token, http.StatusNoContent)
	other := e.create(t, "articles", `{"slug":"hello"}`)
	e.call(t, "POST", "/api/v1/articles/"+id+"/restore", "", token, http.StatusBadRequest)
	e.call(t, "POST", "/api/v1/articles/"+other+"/publish", "", token, http.StatusOK)
	e.call(t, "PUT", "/api/v1/articles/"+other, `{"slug":"moved"}`, token, http.StatusOK)
	e.call(t, "POST", "/api/v1/articles/"+id+"/restore", "", token, http.StatusBadRequest)
	e.call(t, "POST", "/api/v1/articles/"+other+"/publish", "", token, http.StatusOK)
	e.call(t, "POST", "/api/v1/articles/"+id+"/restore", "", token, http.StatusOK)
}

func TestTrash_ListPages(t *testing.T) {
	e := newTrashEnv(t)
	want := map[string]bool{}
	for range 3 {
		id := e.create(t, "articles", `{"title":"x"}`)
		e.call(t, "DELETE", "/api/v1/articles/"+id, "", token, http.StatusNoContent)
		want[id] = true
	}
	e.create(t, "articles", `{"title":"kept"}`)
	first, next := e.trashed(t, "?limit=2", token)
	if len(first) != 2 || next == nil {
		t.Fatalf("first page = %v, next %v", first, next)
	}
	rest, next := e.trashed(t, "?limit=2&cursor="+next.(string), token)
	if len(rest) != 1 || next != nil {
		t.Fatalf("second page = %v, next %v", rest, next)
	}
	for _, id := range append(first, rest...) {
		delete(want, id)
	}
	if len(want) != 0 {
		t.Fatalf("pages missed %v", want)
	}
	e.call(t, "GET", "/api/v1/articles/trash?limit=0", "", token, http.StatusBadRequest)
	e.call(t, "GET", "/api/v1/nope/trash", "", token, http.StatusNotFound)
}

func TestTrash_RightsOwnScopeAndHiddenFields(t *testing.T) {
	ctx := context.Background()
	e := newTrashEnv(t)
	grant := func(role string, act identity.Action, scope identity.Scope) {
		t.Helper()
		if err := e.ids.SetGrant(ctx, e.admin, role, "articles", act, scope); err != nil {
			t.Fatal(err)
		}
	}
	for _, role := range []string{"writer", "reader", "remover"} {
		if _, err := e.ids.CreateRole(ctx, e.admin, role, role, ""); err != nil {
			t.Fatal(err)
		}
	}
	grant("writer", identity.ActionRead, identity.ScopeAll)
	grant("writer", identity.ActionCreate, identity.ScopeAll)
	grant("writer", identity.ActionDelete, identity.ScopeOwn)
	grant("reader", identity.ActionRead, identity.ScopeAll)
	grant("remover", identity.ActionDelete, identity.ScopeAll)
	if err := e.ids.SetFieldRule(ctx, e.admin, "writer", "articles", "secret", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	writer, wu := tokenFor(t, e.ids, e.admin, "writer-t", "writer")
	reader, _ := tokenFor(t, e.ids, e.admin, "reader-t", "reader")
	remover, _ := tokenFor(t, e.ids, e.admin, "remover-t", "remover")

	theirs := e.create(t, "articles", `{"title":"theirs"}`)
	rec, err := e.svc.CreateOwned(ctx, "articles", map[string]any{"title": "mine", "secret": "s3cret"}, wu.ID)
	if err != nil {
		t.Fatal(err)
	}
	mine := rec.ID
	for _, id := range []string{theirs, mine} {
		e.call(t, "DELETE", "/api/v1/articles/"+id, "", token, http.StatusNoContent)
	}

	e.call(t, "GET", "/api/v1/articles/trash", "", "", http.StatusUnauthorized)
	e.call(t, "GET", "/api/v1/articles/trash", "", reader, http.StatusForbidden)
	e.call(t, "GET", "/api/v1/articles/trash", "", remover, http.StatusForbidden)
	if ids, _ := e.trashed(t, "", writer); len(ids) != 1 || ids[0] != mine {
		t.Fatalf("own trash = %v, want only %s", ids, mine)
	}
	list := e.call(t, "GET", "/api/v1/articles/trash", "", writer, http.StatusOK)
	if bytes.Contains(list.Body.Bytes(), []byte("s3cret")) {
		t.Fatal("the trash shows a hidden field")
	}
	for _, act := range []string{"/restore", "/purge"} {
		e.call(t, "POST", "/api/v1/articles/"+theirs+act, "", "", http.StatusUnauthorized)
		e.call(t, "POST", "/api/v1/articles/"+theirs+act, "", reader, http.StatusForbidden)
		e.call(t, "POST", "/api/v1/articles/"+theirs+act, "", writer, http.StatusForbidden)
	}
	back := e.call(t, "POST", "/api/v1/articles/"+mine+"/restore", "", writer, http.StatusOK)
	if bytes.Contains(back.Body.Bytes(), []byte("s3cret")) {
		t.Fatal("the restored record shows a hidden field")
	}
}

func TestTrash_SingletonIsRemovedForGoodAndMediaLosesItsFiles(t *testing.T) {
	ctx := context.Background()
	e := newTrashEnv(t)
	id := e.create(t, "settings", `{"title":"x"}`)
	e.call(t, "DELETE", "/api/v1/settings/"+id, "", token, http.StatusNoContent)
	e.create(t, "settings", `{"title":"again"}`)

	h, svc := e.h, e.svc
	img, err := svc.CreateMedia(ctx, "", map[string]any{"title": "a", "filename": "a.png", "mime": "image/png", "bytes": float64(1)})
	if err != nil {
		t.Fatal(err)
	}
	if got := do(t, h, "DELETE", "/api/v1/media/"+img.ID, "", token); got.Code != http.StatusNoContent || len(e.media.ids) != 0 {
		t.Fatalf("trash media = %d, purged %v; its files must stay", got.Code, e.media.ids)
	}
	e.call(t, "POST", "/api/v1/media/"+img.ID+"/purge", "", token, http.StatusNoContent)
	if len(e.media.ids) != 1 || e.media.ids[0] != img.ID {
		t.Fatalf("purged files of %v, want %s", e.media.ids, img.ID)
	}
}
