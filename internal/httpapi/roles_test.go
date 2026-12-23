package httpapi

import (
	"context"
	"net/http"
	"testing"
)

func TestRoles_StaticTokenManagesARoleEndToEnd(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"reviewer","name":"Reviewer"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("create role = %d, want 201", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/roles/reviewer/types/articles/grants/read", `{"scope":"all"}`, token); rec.Code != http.StatusNoContent {
		t.Fatalf("set grant = %d, want 204", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/roles/reviewer/types/articles/fields/summary", `{"rule":"hidden"}`, token); rec.Code != http.StatusNoContent {
		t.Fatalf("set field rule = %d, want 204", rec.Code)
	}
	rec := do(t, h, "GET", "/api/v1/roles/reviewer/types/articles", "", token)
	if rec.Code != http.StatusOK {
		t.Fatalf("read role type = %d, want 200", rec.Code)
	}
	body := decode(t, rec)
	if body["grants"].(map[string]any)["read"] != "all" || body["fields"].(map[string]any)["summary"] != "hidden" {
		t.Fatalf("role type = %v; want read all and summary hidden", body)
	}
	if rec := do(t, h, "GET", "/api/v1/roles", "", token); rec.Code != http.StatusOK {
		t.Fatalf("list roles = %d, want 200", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/v1/roles/reviewer", "", token); rec.Code != http.StatusNoContent {
		t.Fatalf("delete role = %d, want 204", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/roles/reviewer/types/articles", "", token); rec.Code != http.StatusNotFound {
		t.Fatalf("deleted role = %d, want 404", rec.Code)
	}
}

func TestRoles_OnlyUsersWithUsersManageCanChangeThem(t *testing.T) {
	ctx := context.Background()
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-r", "editor")
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"x","name":"X"}`, editor); rec.Code != http.StatusForbidden {
		t.Fatalf("editor create role = %d, want 403", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"x","name":"X"}`, ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous create role = %d, want 401", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"x","name":"X"}`, "bogus"); rec.Code != http.StatusUnauthorized {
		t.Fatalf("bad bearer = %d, want 401", rec.Code)
	}
	if _, err := ids.CreateRole(ctx, admin, "reviewer", "Reviewer", ""); err != nil {
		t.Fatal(err)
	}
	if rec := do(t, h, "PUT", "/api/v1/roles/reviewer/types/articles/grants/read", `{"scope":"all"}`, editor); rec.Code != http.StatusForbidden {
		t.Fatalf("editor set grant = %d, want 403", rec.Code)
	}
}

func TestRoles_RefusesBadInputAndFixedRoles(t *testing.T) {
	h, _, _ := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"Bad Slug","name":"x"}`, token); rec.Code != http.StatusBadRequest {
		t.Fatalf("invalid slug = %d, want 400", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"editor","name":"x"}`, token); rec.Code != http.StatusConflict {
		t.Fatalf("existing built-in slug = %d, want 409", rec.Code)
	}
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"reviewer","name":"Reviewer"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	for _, c := range []struct{ path, body string }{
		{"/api/v1/roles/reviewer/types/articles/grants/read", `{"scope":"sometimes"}`},
		{"/api/v1/roles/reviewer/types/articles/grants/fly", `{"scope":"all"}`},
		{"/api/v1/roles/reviewer/types/articles/fields/summary", `{"rule":"secret"}`},
	} {
		if rec := do(t, h, "PUT", c.path, c.body, token); rec.Code != http.StatusBadRequest {
			t.Fatalf("PUT %s %s = %d, want 400", c.path, c.body, rec.Code)
		}
	}
	if rec := do(t, h, "PUT", "/api/v1/roles/admin/types/articles/grants/read", `{"scope":"none"}`, token); rec.Code != http.StatusForbidden {
		t.Fatalf("grant on admin = %d, want 403", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/roles/ghost/types/articles/grants/read", `{"scope":"all"}`, token); rec.Code != http.StatusNotFound {
		t.Fatalf("grant on unknown role = %d, want 404", rec.Code)
	}
	if rec := do(t, h, "DELETE", "/api/v1/roles/editor", "", token); rec.Code != http.StatusForbidden {
		t.Fatalf("delete built-in = %d, want 403", rec.Code)
	}
}

func TestRoles_DeleteRefusedWhileUsersHoldTheRole(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"reviewer","name":"Reviewer"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	tokenFor(t, ids, admin, "rv-held", "reviewer")
	if rec := do(t, h, "DELETE", "/api/v1/roles/reviewer", "", token); rec.Code != http.StatusConflict {
		t.Fatalf("delete role in use = %d, want 409", rec.Code)
	}
}

func TestRoles_GrantFromTheEndpointAppliesToItsUsers(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	if rec := do(t, h, "POST", "/api/v1/roles", `{"slug":"reviewer","name":"Reviewer"}`, token); rec.Code != http.StatusCreated {
		t.Fatalf("create = %d", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/roles/reviewer/types/articles/grants/read", `{"scope":"all"}`, token); rec.Code != http.StatusNoContent {
		t.Fatalf("grant = %d", rec.Code)
	}
	rv, _ := tokenFor(t, ids, admin, "rv-end", "reviewer")
	if rec := do(t, h, "GET", "/api/v1/articles?pattern=all", "", rv); rec.Code != http.StatusOK {
		t.Fatalf("reviewer list after grant = %d, want 200", rec.Code)
	}
}
