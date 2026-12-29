package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const bySlugModel = `
locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    localisation: {mode: fields, fallback: chain, public_fallback: none}
    fields:
      title: {type: text, localized: true}
      slug: {type: slug}
  notes:
    fields:
      title: {type: text}
`

func bySlugServer(t *testing.T) (http.Handler, *content.Service) {
	t.Helper()
	model, err := schema.Load([]byte(bySlugModel))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	return NewHandler(svc, token), svc
}

func TestBySlug_ReturnsThePublishedVersionToEveryCaller(t *testing.T) {
	ctx := context.Background()
	h, svc := bySlugServer(t)
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Hello", "slug": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	const url = "/api/v1/articles/by-slug/hello"
	for _, bearer := range []string{"", token} {
		if got := do(t, h, "GET", url, "", bearer); got.Code != http.StatusNotFound {
			t.Fatalf("draft by slug = %d, want 404", got.Code)
		}
	}
	if _, err := svc.SetTranslation(ctx, "articles", rec.ID, "pl", map[string]any{"title": "Cześć"}); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(ctx, "articles", rec.ID, map[string]any{"title": "Draft", "slug": "next"}); err != nil {
		t.Fatal(err)
	}
	for _, bearer := range []string{"", token} {
		got := do(t, h, "GET", url, "", bearer)
		if got.Code != http.StatusOK || got.Header().Get("ETag") != "" {
			t.Fatalf("by slug = %d, ETag %q; want 200 and none", got.Code, got.Header().Get("ETag"))
		}
		body := decode(t, got)
		if body["id"] != rec.ID || body["data"].(map[string]any)["title"] != "Hello" {
			t.Fatalf("by slug = %v, want the published version", body)
		}
	}
	pl := do(t, h, "GET", url+"?locale=pl", "", "")
	if pl.Code != http.StatusOK || pl.Header().Get("Content-Language") != "pl" ||
		decode(t, pl)["data"].(map[string]any)["title"] != "Cześć" {
		t.Fatalf("by slug in pl = %d %s", pl.Code, pl.Body.String())
	}
	for _, path := range []string{url + "?locale=de", "/api/v1/articles/by-slug/next", "/api/v1/notes/by-slug/hello", "/api/v1/nope/by-slug/hello"} {
		if got := do(t, h, "GET", path, "", ""); got.Code != http.StatusNotFound {
			t.Errorf("GET %s = %d, want 404", path, got.Code)
		}
	}
}

// A slug may be the last word of an ID route, and those routes still answer for real IDs (ADR 0038).
func TestBySlug_AndTheIDRoutesDoNotShadowEachOther(t *testing.T) {
	ctx := context.Background()
	h, svc := bySlugServer(t)
	for _, slug := range []string{"preview", "revisions", "schedule", "tokens"} {
		rec, err := svc.Create(ctx, "articles", map[string]any{"title": slug, "slug": slug})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
			t.Fatal(err)
		}
		got := do(t, h, "GET", "/api/v1/articles/by-slug/"+slug, "", "")
		if got.Code != http.StatusOK || decode(t, got)["id"] != rec.ID {
			t.Errorf("by slug %s = %d %s", slug, got.Code, got.Body.String())
		}
		if got := do(t, h, "GET", "/api/v1/articles/"+rec.ID+"/revisions", "", token); got.Code != http.StatusOK {
			t.Errorf("revisions by ID = %d, want 200", got.Code)
		}
	}
	if got := do(t, h, "GET", "/api/v1/articles/by-slug/preview", "", "wrong"); got.Code != http.StatusUnauthorized {
		t.Errorf("by slug with a bad token = %d, want 401", got.Code)
	}
}

func TestBySlug_HiddenSlugAndOwnScope(t *testing.T) {
	ctx := context.Background()
	_, ids, admin := newAccessServer(t)
	_, svc := bySlugServer(t)
	server := NewHandlerWithIdentity(svc, ids, token)
	editor, _ := tokenFor(t, ids, admin, "ed-s", "editor")
	rec, err := svc.Create(ctx, "articles", map[string]any{"title": "Hello", "slug": "hello"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Publish(ctx, "articles", rec.ID); err != nil {
		t.Fatal(err)
	}
	for role, scope := range map[string]identity.Scope{"blind": identity.ScopeAll, "owner": identity.ScopeOwn} {
		if _, err := ids.CreateRole(ctx, admin, role, role, ""); err != nil {
			t.Fatal(err)
		}
		if err := ids.SetGrant(ctx, admin, role, "articles", identity.ActionRead, scope); err != nil {
			t.Fatal(err)
		}
	}
	if err := ids.SetFieldRule(ctx, admin, "blind", "articles", "slug", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	blind, _ := tokenFor(t, ids, admin, "bl-s", "blind")
	own, _ := tokenFor(t, ids, admin, "ow-s", "owner")
	for bearer, want := range map[string]int{editor: http.StatusOK, blind: http.StatusBadRequest, own: http.StatusNotFound} {
		if got := do(t, server, "GET", "/api/v1/articles/by-slug/hello", "", bearer); got.Code != want {
			t.Errorf("by slug = %d %s, want %d", got.Code, got.Body.String(), want)
		}
	}
}
