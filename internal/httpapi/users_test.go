package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

func TestUsers_StaticTokenManagesAccounts(t *testing.T) {
	h, _, _ := newAccessServer(t)
	rec := do(t, h, "POST", "/api/v1/users", `{"login":"ana","password":"correct horse battery","role":"editor"}`, token)
	if rec.Code != http.StatusCreated {
		t.Fatalf("create user = %d, want 201", rec.Code)
	}
	created := decode(t, rec)
	id := created["id"].(string)
	if strings.Contains(rec.Body.String(), "password") || strings.Contains(rec.Body.String(), "hash") {
		t.Fatalf("response leaks credentials: %s", rec.Body.String())
	}
	if rec := do(t, h, "GET", "/api/v1/users", "", token); rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), `"ana"`) {
		t.Fatalf("list users = %d %s", rec.Code, rec.Body.String())
	}
	if rec := do(t, h, "PUT", "/api/v1/users/"+id+"/role", `{"role":"viewer"}`, token); rec.Code != http.StatusNoContent {
		t.Fatalf("set role = %d, want 204", rec.Code)
	}
	signIn := do(t, h, "POST", "/api/v1/auth/token", `{"login":"ana","password":"correct horse battery"}`, "")
	if signIn.Code != http.StatusCreated {
		t.Fatalf("sign in as the new account = %d, want 201", signIn.Code)
	}
	ana := decode(t, signIn)["token"].(string)
	if rec := do(t, h, "POST", "/api/v1/articles", `{"title":"x"}`, ana); rec.Code != http.StatusForbidden {
		t.Fatalf("viewer create = %d, want 403", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/users/"+id+"/status", `{"status":"disabled"}`, token); rec.Code != http.StatusNoContent {
		t.Fatalf("disable = %d, want 204", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/articles?pattern=all", "", ana); rec.Code != http.StatusUnauthorized {
		t.Fatalf("disabled account's token = %d, want 401", rec.Code)
	}
}

func TestUsers_OnlyUsersWithUsersManageCanChangeThem(t *testing.T) {
	h, ids, admin := newAccessServer(t)
	editor, _ := tokenFor(t, ids, admin, "ed-u", "editor")
	if rec := do(t, h, "POST", "/api/v1/users", `{"login":"x","password":"correct horse battery","role":"viewer"}`, editor); rec.Code != http.StatusForbidden {
		t.Fatalf("editor create user = %d, want 403", rec.Code)
	}
	if rec := do(t, h, "GET", "/api/v1/users", "", ""); rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous list users = %d, want 401", rec.Code)
	}
}

func TestUsers_RefusesBadInput(t *testing.T) {
	h, _, _ := newAccessServer(t)
	cases := []struct {
		name, body string
		want       int
	}{
		{"duplicate login", `{"login":"root","password":"correct horse battery","role":"viewer"}`, http.StatusConflict},
		{"short password", `{"login":"bo","password":"short","role":"viewer"}`, http.StatusBadRequest},
		{"unknown role", `{"login":"bo","password":"correct horse battery","role":"ghost"}`, http.StatusBadRequest},
	}
	for _, c := range cases {
		if rec := do(t, h, "POST", "/api/v1/users", c.body, token); rec.Code != c.want {
			t.Fatalf("%s = %d, want %d", c.name, rec.Code, c.want)
		}
	}
	if rec := do(t, h, "PUT", "/api/v1/users/nobody/status", `{"status":"sleeping"}`, token); rec.Code != http.StatusBadRequest {
		t.Fatalf("unknown status = %d, want 400", rec.Code)
	}
	if rec := do(t, h, "PUT", "/api/v1/users/nobody/role", `{"role":"viewer"}`, token); rec.Code != http.StatusNotFound {
		t.Fatalf("role of unknown user = %d, want 404", rec.Code)
	}
}

func TestUsers_LastActiveAdministratorCannotBeDisabled(t *testing.T) {
	h, _, admin := newAccessServer(t)
	if rec := do(t, h, "PUT", "/api/v1/users/"+admin.ID+"/status", `{"status":"disabled"}`, token); rec.Code != http.StatusConflict {
		t.Fatalf("disable last admin = %d, want 409", rec.Code)
	}
}
