package httpapi

import (
	"context"
	"net/http"
	"testing"

	"github.com/guttenbergovitz/umlaut/internal/identity"
)

// fieldRoleSetup gives a reviewer read and update on articles, with the summary hidden and
// the title read-only.
func fieldRoleSetup(t *testing.T) (http.Handler, string, string) {
	t.Helper()
	ctx := context.Background()
	h, ids, admin := newAccessServer(t)
	if _, err := ids.CreateRole(ctx, admin, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	for _, g := range []identity.Action{identity.ActionRead, identity.ActionUpdate, identity.ActionCreate} {
		if err := ids.SetGrant(ctx, admin, "reviewer", "articles", g, identity.ScopeAll); err != nil {
			t.Fatal(err)
		}
	}
	if err := ids.SetFieldRule(ctx, admin, "reviewer", "articles", "summary", identity.FieldHidden); err != nil {
		t.Fatal(err)
	}
	if err := ids.SetFieldRule(ctx, admin, "reviewer", "articles", "title", identity.FieldReadOnly); err != nil {
		t.Fatal(err)
	}
	editor, _ := tokenFor(t, ids, admin, "ed-f", "editor")
	reviewer, _ := tokenFor(t, ids, admin, "rv-f", "reviewer")
	created := decode(t, do(t, h, "POST", "/api/v1/articles", `{"title":"Original","summary":"internal note"}`, editor))
	return h, created["id"].(string), reviewer
}

func TestFields_HiddenFieldsAreLeftOutOfReads(t *testing.T) {
	h, id, reviewer := fieldRoleSetup(t)
	rec := do(t, h, "GET", "/api/v1/articles/"+id, "", reviewer)
	if rec.Code != http.StatusOK {
		t.Fatalf("reviewer read = %d", rec.Code)
	}
	data := decode(t, rec)["data"].(map[string]any)
	if _, ok := data["summary"]; ok {
		t.Fatal("a hidden field appears in the response")
	}
	if data["title"] != "Original" {
		t.Fatalf("title = %v, want the read-only value shown", data["title"])
	}
}

func TestFields_ReadOnlyFieldCannotBeChanged(t *testing.T) {
	h, id, reviewer := fieldRoleSetup(t)
	if rec := do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Changed"}`, reviewer); rec.Code != http.StatusForbidden {
		t.Fatalf("change of a read-only field = %d, want 403", rec.Code)
	}
}

func TestFields_OmittedProtectedFieldsKeepTheirStoredValue(t *testing.T) {
	h, id, reviewer := fieldRoleSetup(t)
	// The reviewer may change what they can see; the hidden summary and read-only title survive.
	if rec := do(t, h, "PUT", "/api/v1/articles/"+id, `{"title":"Original"}`, reviewer); rec.Code != http.StatusOK {
		t.Fatalf("same read-only value = %d, want 200", rec.Code)
	}
	// The static administrator sees the stored record in full.
	data := decode(t, do(t, h, "GET", "/api/v1/articles/"+id, "", token))["data"].(map[string]any)
	if data["summary"] != "internal note" {
		t.Fatalf("hidden summary was lost by a reviewer's save: %v", data["summary"])
	}
}

func TestFields_HiddenFieldCannotBeSetOnCreate(t *testing.T) {
	h, _, reviewer := fieldRoleSetup(t)
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"New","summary":"x"}`, reviewer); rec.Code != http.StatusForbidden {
		t.Fatalf("create with a hidden field = %d, want 403", rec.Code)
	}
}

func TestFields_CannotFilterOrSortOnAHiddenField(t *testing.T) {
	h, _, reviewer := fieldRoleSetup(t)
	if rec := do(t, h, "GET", "/api/v1/articles?pattern=all&filter[summary]=x", "", reviewer); rec.Code != http.StatusBadRequest {
		t.Fatalf("filter on hidden field = %d, want 400", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles?pattern=all&sort=summary", "", reviewer); rec.Code != http.StatusBadRequest {
		t.Fatalf("sort on hidden field = %d, want 400", rec.Code)
	}
}
