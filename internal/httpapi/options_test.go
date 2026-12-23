package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// optionItems returns the items of an options response, in order.
func optionItems(t *testing.T, rec *httptest.ResponseRecorder) []map[string]any {
	t.Helper()
	raw, _ := decode(t, rec)["items"].([]any)
	var out []map[string]any
	for _, it := range raw {
		out = append(out, it.(map[string]any))
	}
	return out
}

func TestOptions_PickOneRecordByID(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-o", "editor")
	var gamma string
	for _, title := range []string{"Alpha", "Beta", "Gamma"} {
		id := decode(t, do(t, h, "POST", "/api/v1/articles", fmt.Sprintf(`{"title":%q}`, title), editor))["id"].(string)
		if title == "Gamma" {
			gamma = id
		}
	}
	rec := do(t, h, "GET", "/api/v1/articles/options?pattern=all&id="+gamma, "", editor)
	if rec.Code != http.StatusOK {
		t.Fatalf("options = %d, want 200", rec.Code)
	}
	items := optionItems(t, rec)
	if len(items) != 1 || items[0]["id"] != gamma || items[0]["label"] != "Gamma" {
		t.Errorf("items = %v, want only Gamma by its ID", items)
	}
}

func TestOptions_NeedsADeclaredPattern(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-p", "editor")
	for _, q := range []string{"", "?pattern=nope", "?pattern=by_status"} {
		if rec := do(t, h, "GET", "/api/v1/articles/options"+q, "", editor); rec.Code != http.StatusBadRequest {
			t.Errorf("options%s = %d, want 400", q, rec.Code)
		}
	}
}

func TestOptions_CapsAtFifty(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-cap", "editor")
	for i := 0; i < 55; i++ {
		do(t, h, "POST", "/api/v1/articles", fmt.Sprintf(`{"title":"Item %02d"}`, i), editor)
	}
	items := optionItems(t, do(t, h, "GET", "/api/v1/articles/options?pattern=all", "", editor))
	if len(items) != 50 {
		t.Errorf("got %d items, want 50", len(items))
	}
}

func TestOptions_HiddenTitleIsNotShownAsLabel(t *testing.T) {
	ctx := context.Background()
	h, ids, admin := newAccessServer(t)
	if _, err := ids.CreateRole(ctx, admin, "blind", "Blind", ""); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetGrant(ctx, admin, "blind", "articles", identity.ActionRead, identity.ScopeAll); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetFieldRule(ctx, admin, "blind", "articles", "title", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	editor, _ := tokenFor(t, ids, admin, "ed-b", "editor")
	blind, _ := tokenFor(t, ids, admin, "bl-b", "blind")
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Secret title"}`, editor))
	id := created["id"].(string)
	items := optionItems(t, do(t, h, "GET", "/api/v1/articles/options?pattern=all", "", blind))
	if len(items) != 1 || items[0]["label"] != id {
		t.Errorf("items = %v, want the ID as label; the hidden title must not show", items)
	}
}

func TestOptions_PublicCallerSeesWhatTheListShows(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-l", "editor")
	draft := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Unpublished"}`, editor))["id"].(string)
	live := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Published"}`, editor))["id"].(string)
	if rec := do(t, h, "POST", "/api/v1/articles/"+live+"/publish", "", editor); rec.Code != http.StatusOK {
		t.Fatalf("publish = %d", rec.Code)
	}
	listed := decode(t, do(t, h, "GET", "/api/v1/articles?pattern=all", "", ""))["items"].([]any)
	opts := optionItems(t, do(t, h, "GET", "/api/v1/articles/options?pattern=all", "", ""))
	if len(opts) != len(listed) {
		t.Fatalf("options returned %d, list returned %d; they must agree for a public caller", len(opts), len(listed))
	}
	for _, it := range opts {
		if it["id"] == draft {
			t.Errorf("public caller sees an unpublished record in options")
		}
	}
}

func TestOptions_NeedsReadAndKnownType(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	if _, err := ids.CreateRole(context.Background(), admin, "none", "None", ""); err != nil {
		t.Fatal(err)
	}
	nobody, _ := tokenFor(t, ids, admin, "no-o", "none")
	if rec := do(t, h, "GET", "/api/v1/articles/options?pattern=all", "", nobody); rec.Code != http.StatusForbidden {
		t.Errorf("no read grant = %d, want 403", rec.Code)
	}
	editor, _ := tokenFor(t, ids, admin, "ed-u", "editor")
	if rec := do(t, h, "GET", "/api/v1/nope/options?pattern=all", "", editor); rec.Code != http.StatusNotFound {
		t.Errorf("unknown type = %d, want 404", rec.Code)
	}
}
