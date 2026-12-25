package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/content"
	"github.com/guttenbergovitz/umlaut/internal/identity"
	"github.com/guttenbergovitz/umlaut/internal/identity/identitytest"
	"github.com/guttenbergovitz/umlaut/internal/identity/memory"
	"github.com/guttenbergovitz/umlaut/internal/schema"
)

const translatedModel = `
locales:
  default: en
  supported: [en, pl]
collections:
  articles:
    localisation: {mode: fields}
    fields:
      title: {type: text, required: true, localized: true, max_length: 20}
      summary: {type: text, localized: true}
      slug: {type: slug, from: title, localized: true}
      author: {type: text}
  pages:
    fields:
      title: {type: text}
`

func translationServer(t *testing.T) (http.Handler, *identity.Service, identity.User, string) {
	t.Helper()
	model, err := schema.Load([]byte(translatedModel))
	if err != nil {
		t.Fatal(err)
	}
	ids := identitytest.Service(memory.New())
	admin, err := ids.Bootstrap(context.Background(), "root", accessPassword)
	if err != nil {
		t.Fatal(err)
	}
	h := NewHandlerWithIdentity(content.NewService(model, content.NewMemoryRepository()), ids, token)
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Hello","author":"Ada"}`, token))
	return h, ids, admin, "/api/v1/articles/" + created["id"].(string)
}

func TestTranslations_WriteReadAndPublish(t *testing.T) {
	h, _, _, rec := translationServer(t)
	put := do(t, h, "PUT", rec+"/translations/pl", `{"title":"Cześć"}`, token)
	if put.Code != http.StatusOK || put.Header().Get("ETag") == "" {
		t.Fatalf("PUT = %d %s", put.Code, put.Body.String())
	}
	got := decode(t, do(t, h, "GET", rec+"/translations/pl", "", token))
	if got["locale"] != "pl" || got["data"].(map[string]any)["title"] != "Cześć" {
		t.Fatalf("GET = %v", got)
	}
	if pub := do(t, h, "POST", rec+"/publish", "", token); pub.Code != http.StatusOK {
		t.Fatalf("publish = %d", pub.Code)
	}
	read := decode(t, do(t, h, "GET", rec+"?locale=pl", "", ""))["data"].(map[string]any)
	if read["title"] != "Cześć" || read["author"] != "Ada" {
		t.Fatalf("public read = %v", read)
	}
	if del := do(t, h, "PUT", rec+"/translations/pl", `{}`, token); len(decode(t, del)["data"].(map[string]any)) != 0 {
		t.Fatalf("empty PUT did not remove the translation: %s", del.Body.String())
	}
}

func TestTranslations_Refusals(t *testing.T) {
	h, _, _, rec := translationServer(t)
	for name, tc := range map[string]struct {
		method, path, body, bearer string
		want                       int
	}{
		"field not localised": {"PUT", rec + "/translations/pl", `{"author":"x"}`, token, 400},
		"slug":                {"PUT", rec + "/translations/pl", `{"slug":"czesc"}`, token, 400},
		"too long":            {"PUT", rec + "/translations/pl", `{"title":"` + "aaaaaaaaaaaaaaaaaaaaaaaaa" + `"}`, token, 400},
		"default locale":      {"PUT", rec + "/translations/en", `{}`, token, 404},
		"unknown locale":      {"GET", rec + "/translations/de", "", token, 404},
		"type not localised":  {"GET", "/api/v1/pages/x/translations/pl", "", token, 404},
		"anonymous":           {"GET", rec + "/translations/pl", "", "", 401},
		"not an object":       {"PUT", rec + "/translations/pl", `null`, token, 400},
	} {
		if got := do(t, h, tc.method, tc.path, tc.body, tc.bearer); got.Code != tc.want {
			t.Errorf("%s: %d %s, want %d", name, got.Code, got.Body.String(), tc.want)
		}
	}
}

func TestTranslations_FieldRulesApply(t *testing.T) {
	h, ids, admin, rec := translationServer(t)
	ctx := context.Background()
	do(t, h, "PUT", rec+"/translations/pl", `{"title":"Cześć","summary":"tajne"}`, token)
	if _, err := ids.CreateRole(ctx, admin, "translator", "Translator", ""); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetGrant(ctx, admin, "translator", "articles", identity.ActionUpdate, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetFieldRule(ctx, admin, "translator", "articles", "summary", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	tr, _ := tokenFor(t, ids, admin, "tr", "translator")
	if got := do(t, h, "PUT", rec+"/translations/pl", `{"summary":"x"}`, tr); got.Code != http.StatusForbidden {
		t.Fatalf("write of a hidden field = %d, want 403", got.Code)
	}
	saved := decode(t, do(t, h, "PUT", rec+"/translations/pl", `{"title":"Hej"}`, tr))["data"].(map[string]any)
	if _, shown := saved["summary"]; shown {
		t.Fatalf("hidden field shown: %v", saved)
	}
	all := decode(t, do(t, h, "GET", rec+"/translations/pl", "", token))["data"].(map[string]any)
	if all["summary"] != "tajne" || all["title"] != "Hej" {
		t.Fatalf("hidden translation was lost: %v", all)
	}
}

func TestPreview_ResolvesTheDraftTranslation(t *testing.T) {
	model, err := schema.Load([]byte(translatedModel))
	if err != nil {
		t.Fatal(err)
	}
	svc := content.NewService(model, content.NewMemoryRepository())
	h := NewHandlerWithIdentity(svc, identitytest.Service(memory.New()), token, PreviewSecret([]byte("0123456789abcdef0123456789abcdef")))
	rec := "/api/v1/articles/" + decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Hello"}`, token))["id"].(string)
	do(t, h, "PUT", rec+"/translations/pl", `{"title":"Szkic"}`, token)
	tok := decode(t, do(t, h, "POST", rec+"/preview-token", "", token))["token"].(string)
	got := do(t, h, "GET", rec+"/preview?locale=pl&token="+tok, "", "")
	if got.Code != http.StatusOK || decode(t, got)["data"].(map[string]any)["title"] != "Szkic" {
		t.Fatalf("preview = %d %s", got.Code, got.Body.String())
	}
}
